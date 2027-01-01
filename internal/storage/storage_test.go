package storage

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/linguo2625469/workbuddy2api-panel/internal/auth"
	"github.com/linguo2625469/workbuddy2api-panel/internal/pool"
	"github.com/linguo2625469/workbuddy2api-panel/internal/reqlog"
)

func TestUpgradeV1KeepsExistingDataAndSeparateLogBudget(t *testing.T) {
	path := filepath.Join(t.TempDir(), "workbuddy.db")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = d.SetMeta("legacy_files_migrated_v1", "yes"); err != nil {
		t.Fatal(err)
	}
	if _, err = d.sql.Exec(`DROP TABLE media_tasks; PRAGMA user_version=1`); err != nil {
		t.Fatal(err)
	}
	d.Close()
	d, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var version int
	if err = d.sql.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != SchemaVersion {
		t.Fatalf("user_version=%v: %v", version, err)
	}
	if v, ok, err := d.GetMeta("legacy_files_migrated_v1"); err != nil || !ok || v != "yes" {
		t.Fatalf("lost migration flag %q %v", v, err)
	}
	task := VideoTask{ID: "job", UID: "one", Model: "cn:video", Status: "queued", Result: json.RawMessage(`{"data":"` + strings.Repeat("x", 8192) + `"}`)}
	if err = d.CreateVideo(context.Background(), task); err != nil {
		t.Fatal(err)
	}
	archive := NewReqLogStore(d, ReqLogOptions{Enabled: true, MaxBytes: 2048})
	archive.Enqueue(reqlog.Event{Time: time.Now(), RequestID: "current"})
	archive.Enqueue(reqlog.Event{Time: time.Now().Add(-8 * 24 * time.Hour), RequestID: "obsolete"})
	archive.Close()
	archive.prune()
	if s := archive.Stats(); s.LastError != "" {
		t.Fatal(s.LastError)
	}
	if got, err := archive.Read(10, reqlog.Filter{}); err != nil || len(got) != 1 || got[0].RequestID != "current" {
		t.Fatalf("unrelated data consumed log budget: %+v %v", got, err)
	}
	if d.Summary().MediaTasks != 1 {
		t.Fatal("lost media task")
	}
}

func TestSQLiteKVAndSummary(t *testing.T) {
	d, err := Open(filepath.Join(t.TempDir(), "sub", "test.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer d.Close()

	bs := d.NewBlobStore("unit_test")
	if _, _, ok, err := bs.Load(); err != nil || ok {
		t.Fatalf("expected empty initial blob: ok=%v err=%v", ok, err)
	}
	ts1, err := bs.Save([]byte(`{"v":1}`))
	if err != nil {
		t.Fatal(err)
	}
	data, ts2, ok, err := bs.Load()
	if err != nil || !ok || string(data) != `{"v":1}` || ts2.Before(ts1.Truncate(time.Millisecond)) {
		t.Fatalf("load mismatch: data=%s ok=%v ts1=%v ts2=%v err=%v", data, ok, ts1, ts2, err)
	}
	// UPSERT 覆盖
	if _, err := bs.Save([]byte(`{"v":2}`)); err != nil {
		t.Fatal(err)
	}
	data, _, _, _ = bs.Load()
	if string(data) != `{"v":2}` {
		t.Fatalf("upsert failed: %s", data)
	}

	if err := d.SetMeta("k1", "hello"); err != nil {
		t.Fatal(err)
	}
	if v, ok, _ := d.GetMeta("k1"); !ok || v != "hello" {
		t.Fatalf("GetMeta got %q ok=%v", v, ok)
	}
}

func TestReqLogStoreWriteReadFilterAndClose(t *testing.T) {
	d, err := Open(filepath.Join(t.TempDir(), "req.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	s := NewReqLogStore(d, ReqLogOptions{Enabled: true, RetentionDays: 7, MaxBytes: 100 << 20, QueueSize: 64})
	base := time.Now().Add(-time.Hour).Truncate(time.Second)
	for i := 0; i < 20; i++ {
		s.Enqueue(reqlog.Event{
			Time:       base.Add(time.Duration(i) * time.Second),
			RequestID:  "req-" + strings.Repeat("x", i%3) + string(rune('a'+i)),
			Path:       "/v1/chat/completions",
			Account:    "bot-a(uid01)",
			Model:      "glm-5.3",
			Status:     200,
			OK:         true,
			Outcome:    reqlog.OutcomeSuccess,
			DurationMs: int64(100 + i),
			ClientIP:   "203.0.113.5",
			UserAgent:  "Mozilla/5.0 Chrome/120",
		})
	}
	// 单独插一条不同模型/IP/账号的，供过滤用
	s.Enqueue(reqlog.Event{
		Time: base.Add(30 * time.Second), RequestID: "special-1", Model: "deepseek-v4",
		Account: "bot-b(uid02)", Status: 429, Outcome: reqlog.OutcomeHTTPError,
		ClientIP: "198.51.100.9", UserAgent: "python-requests", Credit: 3.5, HasCredit: true,
	})
	// 关闭后必须排空 channel 内全部事件，不能丢尾部数据
	s.Close()
	s.Close() // 幂等

	rows, err := s.Read(5, reqlog.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	// Enabled 的 Read 在 close 后依然可查（底层 db 仍开着），rows 应为时间倒序
	if len(rows) != 5 || rows[0].RequestID != "special-1" {
		t.Fatalf("expected special-1 newest, got %+v", rows)
	}

	// 账号/模型/结果/IP/UA/时间区间组合过滤
	got, err := s.Read(50, reqlog.Filter{Model: "GLM", Account: "bot-a", ClientIP: "203.0.113", UserAgent: "chrome", Outcome: reqlog.OutcomeSuccess})
	if err != nil || len(got) != 20 {
		t.Fatalf("combined filter got %d (err=%v), want 20", len(got), err)
	}
	// LIKE 通配符必须转义：输入 "%" 只匹配字面上含 "%" 的行（当前无 % 账号，应为 0 条）
	got, err = s.Read(50, reqlog.Filter{Account: "%"})
	if err != nil || len(got) != 0 {
		t.Fatalf("literal %% should not act as wildcard, got %d rows", len(got))
	}
	// 闭区间时间过滤：i=0..19 分布在 base+0s..base+19s，special-1 在 base+30s。
	// base+5s ~ base+8s 包含 i=5,6,7,8 共 4 条；base+5s ~ base+7s 包含 i=5,6,7 共 3 条。
	got, err = s.Read(50, reqlog.Filter{From: base.Add(5 * time.Second), To: base.Add(8 * time.Second)})
	if err != nil || len(got) != 4 {
		t.Fatalf("time range 5s..8s got %d want 4, err=%v", len(got), err)
	}
	got, err = s.Read(50, reqlog.Filter{From: base.Add(5 * time.Second), To: base.Add(7 * time.Second)})
	if err != nil || len(got) != 3 {
		t.Fatalf("narrow range 5s..7s got %d want 3, err=%v", len(got), err)
	}

	st := s.Stats()
	if !st.Enabled || st.Backend != "sqlite" || st.Bytes <= 0 || st.DroppedWrites != 0 {
		t.Fatalf("unexpected stats: %+v", st)
	}

	// 接入 reqlog.Recorder 接口层验证端到端兼容
	rec := reqlog.New(reqlog.Config{Enabled: true, Backend: s})
	// 注意 s 已关闭，此 rec 仅验证 ReadArchive 转发可用
	rows2, err := rec.ReadArchive(1, reqlog.Filter{Outcome: reqlog.OutcomeHTTPError})
	if err != nil || len(rows2) != 1 || rows2[0].RequestID != "special-1" {
		t.Fatalf("recorder backend read mismatch: %+v err=%v", rows2, err)
	}
}

func TestMigrateLegacyFilesOnceAndBackup(t *testing.T) {
	dir := t.TempDir()
	// 准备旧版四类文件
	stateJSON := `{"accounts":{"u1":{"credits":1234,"disabled":false,"cool_kind":1,"soft_streak":2}}}`
	usageJSON := `{"version":4,"saved":"2026-12-01T00:00:00Z","buckets":[{"s":"d:2026-12-01","r":"cn","u":"u1","m":"glm-5.3","q":5,"e":1,"p":1000,"c":200}]}`
	chJSON := `{"version":1,"snapshot":{"u1":1234},"entries":[{"time":"2026-12-01T01:00:00Z","uid":"u1","delta":100,"before":1134,"after":1234}]}`
	if err := os.WriteFile(filepath.Join(dir, "state.json"), []byte(stateJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "usage.json"), []byte(usageJSON), 0o600)
	os.WriteFile(filepath.Join(dir, "credit-history.json"), []byte(chJSON), 0o600)
	os.MkdirAll(filepath.Join(dir, "request-logs"), 0o700)
	now := time.Now().Add(-30 * time.Minute).UTC().Format(time.RFC3339)
	jl := `{"time":"` + now + `","request_id":"legacy-1","model":"glm","status":200,"ok":true,"outcome":"success","duration_ms":50}` + "\n" +
		`{bad-json-line}` + "\n" +
		`{"time":"` + now + `","request_id":"legacy-2","model":"glm","status":429,"ok":false,"outcome":"http_error","duration_ms":20}` + "\n"
	os.WriteFile(filepath.Join(dir, "request-logs", "requests-2026-12-01.jsonl"), []byte(jl), 0o600)
	// 额外放一个损坏的 state.broken 不影响；把 state.json 保持合法测试主流程

	dbPath := filepath.Join(dir, "workbuddy.db")
	d, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}

	res := d.MigrateLegacyFiles(dir)
	if !res.PoolStateMigrated || !res.UsageMigrated || !res.CreditHistMigrated || res.RequestLogsImported != 2 {
		t.Fatalf("unexpected migration result: %+v (warnings=%v)", res, res.Warnings)
	}
	// 原文件已改名为 .migrated-bak
	for _, f := range []string{"state.json.migrated-bak", "usage.json.migrated-bak", "credit-history.json.migrated-bak", "request-logs/requests-2026-12-01.jsonl.migrated-bak"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Fatalf("expected backup file %s: %v", f, err)
		}
	}

	// 通过 Pool 真实加载 SQLite 中的 pool_state
	p := pool.NewWithBackend(d.PoolStateBackend())
	st, ok := p.Status("u1")
	if !ok || st.Credits != 1234 || st.SoftStreak != 2 {
		t.Fatalf("pool restore from migrated sqlite state mismatch: %+v", st)
	}

	// 幂等验证：再次调用 MigrateLegacyFiles 不重复导入 request_logs，也不覆盖已有 SQLite 数据
	p.SetCredits("u1", 8888, 0)
	p.Flush()
	res2 := d.MigrateLegacyFiles(dir)
	if res2.PoolStateMigrated || res2.UsageMigrated || res2.RequestLogsImported != 0 {
		t.Fatalf("second migration must be a no-op: %+v", res2)
	}
	// 模拟重启重新打开同一个 DB 文件，确认 pool 最新值 8888 没被执行旧 state.json 覆盖
	d.Close()
	d2, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer d2.Close()
	d2.MigrateLegacyFiles(dir)
	p2 := pool.NewWithBackend(d2.PoolStateBackend())
	defer p2.Close()
	if st, _ := p2.Status("u1"); st.Credits != 8888 {
		t.Fatalf("restart should read SQLite latest credits=8888, got %d", st.Credits)
	}
}

func TestMigrateLegacySkipsCorruptState(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "state.json"), []byte(`{not-json`), 0o600)
	d, err := Open(filepath.Join(dir, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	res := d.MigrateLegacyFiles(dir)
	if res.PoolStateMigrated || len(res.Warnings) == 0 {
		t.Fatalf("corrupt state.json should be skipped with warning: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(dir, "state.json")); err != nil {
		t.Fatal("corrupt original file must NOT be renamed or deleted")
	}
}

func TestTaskRunsAndPoolRuntimePersist(t *testing.T) {
	d, err := Open(filepath.Join(t.TempDir(), "pool.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	// 记录任务执行历史
	w := NewAsyncTaskRunWriter(d, 16)
	for i := 0; i < 5; i++ {
		w.Enqueue(TaskRun{TaskType: "checkin", UID: "u1", Account: "bot", Status: "success", Detail: "ok", StartedAt: time.Now()})
	}
	w.Close()
	runs, err := d.RecentTaskRuns(10, "checkin", "u1")
	if err != nil || len(runs) != 5 {
		t.Fatalf("task runs got %d err=%v", len(runs), err)
	}

	// Pool 运行态（冷却/熔断/积分）跨实例恢复
	p1 := pool.NewWithBackend(d.PoolStateBackend())
	p1.Add(&auth.Auth{UID: "u1", Nickname: "bot", AccessToken: "at"})
	p1.SetCredits("u1", 500, 1000)
	p1.Cooldown("u1", pool.CoolSoft, 10*time.Minute, "test-cooldown")
	p1.Flush()
	p1.Close()

	p2 := pool.NewWithBackend(d.PoolStateBackend())
	defer p2.Close()
	st, ok := p2.Status("u1")
	if !ok || st.Credits != 500 || !st.Cooling {
		t.Fatalf("pool runtime state not restored from sqlite: %+v", st)
	}
	s := d.Summary()
	if !s.Enabled || s.RequestLogs != 0 || s.TaskRuns != 5 || s.AccountStates != 1 {
		t.Fatalf("unexpected summary: %+v", s)
	}
	b, _ := json.Marshal(s)
	if strings.Contains(string(b), "accessToken") {
		t.Fatal("summary must never contain secrets")
	}
}
