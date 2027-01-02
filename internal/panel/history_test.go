package panel

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/linguo2625469/workbuddy2api-panel/internal/reqlog"
	"github.com/linguo2625469/workbuddy2api-panel/internal/storage"
)

func TestHistoryFiltersAndExport(t *testing.T) {
	db, err := storage.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := storage.NewReqLogStore(db, storage.ReqLogOptions{Enabled: true})
	rec := reqlog.New(reqlog.Config{Backend: s})
	base := time.Now().Add(-time.Hour).Truncate(time.Second)
	for i := 0; i < 6; i++ {
		at := base.Add(time.Duration(i) * time.Minute)
		account, kind, status, outcome := "Alice(uidcode)", "activity", "failed", "http_error"
		switch i {
		case 2:
			account = "Bob"
		case 3:
			kind = "balance"
			outcome = "stream_error"
		case 4:
			status = "skipped"
			outcome = "interrupted"
		}
		if err = db.RecordTaskRun(storage.TaskRun{StartedAt: at, UID: "uidcode12345", Account: account, TaskType: kind, Status: status, Detail: "upstream_auth"}); err != nil {
			t.Fatal(err)
		}
		rec.Record(reqlog.Event{Time: at, RequestID: fmt.Sprintf("req-%d", i), Path: "/v1/responses", Account: account, ClientIP: "198.51.100.9", UserAgent: "Client/18", Model: "glm", Status: 502, Outcome: outcome, FailureKind: "upstream_auth", FailureReason: "PRIVATE"})
	}
	rec.Close()
	p := New(Config{APIKey: "secret", StorageDB: db, RequestLog: rec})
	get := func(path string, key bool, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest("GET", "/panel/api/"+path, nil)
		if key {
			req.Header.Set("Authorization", "Bearer secret")
		}
		w := httptest.NewRecorder()
		p.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
		return w
	}
	window := fmt.Sprintf("&from=%d&to=%d", base.Add(time.Minute).Unix(), base.Add(4*time.Minute).Unix())
	for _, tc := range []struct{ source, kind, filter string }{
		{"request_logs", "requests", "q=glm+alice+auth&outcome=http_error"},
		{"task_runs", "tasks", "task_type=activity&account=ALICE&status=failed"},
	} {
		get(tc.source, false, 401)
		get("history/export?kind="+tc.kind, false, 401)
		get(tc.source+"?from=bad-date", true, 400)
		get("history/export?kind="+tc.kind+"&from=123&to=1", true, 400)
		w := get(tc.source+"?"+tc.filter+window, true, 200)
		var list struct {
			Entries []json.RawMessage `json:"entries"`
		}
		if json.Unmarshal(w.Body.Bytes(), &list) != nil || len(list.Entries) != 1 || !strings.Contains(w.Body.String(), "Alice") || !strings.Contains(w.Body.String(), "上游拒绝鉴权") {
			t.Fatal(w.Body)
		}
		w = get("history/export?kind="+tc.kind+"&"+tc.filter+window, true, 200)
		if !json.Valid(w.Body.Bytes()) || !strings.Contains(w.Body.String(), "acct-") || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Header().Get("Content-Disposition"), ".ndjson") {
			t.Fatal(w.Header(), w.Body)
		}
		for _, unsafe := range []string{"198.51.100.9", "Client/18", "PRIVATE", "secret", "Alice", "uidcode", "Bob"} {
			if strings.Contains(w.Body.String(), unsafe) {
				t.Fatalf("export leaked %q", unsafe)
			}
		}
		w = get("history/export?kind="+tc.kind+"&limit=1"+window, true, 200)
		if strings.Count(w.Body.String(), "\n") != 4 {
			t.Fatalf("export truncated to preview: %s", w.Body)
		}
	}
	get("history/export?kind=logs", true, 400)
}
