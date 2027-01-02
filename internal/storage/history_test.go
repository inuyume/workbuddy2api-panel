package storage

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/linguo2625469/workbuddy2api-panel/internal/reqlog"
)

func TestHistoryUpgradeV2AndSafety(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v2.db")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	// Recreate the exact v2 shape and seed the old free-form error column.
	when := time.Now().Add(-time.Hour).Truncate(time.Millisecond)
	for _, sql := range []string{
		`ALTER TABLE request_logs DROP COLUMN failure_kind`,
		`ALTER TABLE request_logs DROP COLUMN failure_reason`,
		`PRAGMA user_version=2`,
	} {
		if _, err = d.sql.Exec(sql); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = d.sql.Exec(`INSERT INTO request_logs(time_ms,request_id,account,model,status,outcome) VALUES(?,?,?,?,?,?)`, when.UnixMilli(), "legacy-1", "old", "glm", 503, "http_error"); err != nil {
		t.Fatal(err)
	}
	if _, err = d.sql.Exec(`INSERT INTO task_runs(started_at_ms,task_type,status,account,uid,detail) VALUES(?,?,?,?,?,?)`, when.UnixMilli(), "checkin", "failed", "old", "u1", `{"msg":"prompt PRIVATE","url":"https://cdn.invalid/?signature=SECRET"}`); err != nil {
		t.Fatal(err)
	}
	if err = d.Close(); err != nil {
		t.Fatal(err)
	}
	d, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	archive := NewReqLogStore(d, ReqLogOptions{Enabled: true})
	archive.Enqueue(reqlog.Event{Time: when.Add(time.Minute), RequestID: "new-1", Model: "glm", Account: "bot-a", Status: 502, Outcome: "http_error", FailureKind: "upstream_auth", FailureReason: "PRIVATE", UserAgent: "Bearer SECRET", ClientIP: "https://cdn.invalid/?signature=SECRET"})
	archive.Close()
	rows, err := archive.Read(10, reqlog.Filter{Model: "glm"})
	if err != nil || len(rows) != 2 || rows[1].RequestID != "legacy-1" || rows[1].FailureKind != "" || rows[1].FailureReason != "" || rows[0].FailureReason == "" {
		t.Fatalf("%+v %v", rows, err)
	}
	if err = d.RecordTaskRun(TaskRun{StartedAt: when.Add(time.Minute), TaskType: "checkin", Status: "failed", Detail: "Authorization: Bearer SECRET"}); err != nil {
		t.Fatal(err)
	}
	runs, err := d.TaskRuns(context.Background(), 10, TaskFilter{From: when, To: when, Type: "checkin", Account: "OL", Status: "failed"})
	if err != nil || len(runs) != 1 || runs[0].Detail != "" || runs[0].UID != "u1" {
		t.Fatal(runs, err)
	}
	var stored string
	if err = d.sql.QueryRow(`SELECT failure_reason||user_agent||client_ip||(SELECT detail FROM task_runs ORDER BY id DESC LIMIT 1) FROM request_logs WHERE request_id='new-1'`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal([]any{rows, runs, stored})
	for _, marker := range []string{"PRIVATE", "SECRET", "https://"} {
		if strings.Contains(string(raw), marker) {
			t.Fatalf("sensitive value %s leaked", marker)
		}
	}
}
