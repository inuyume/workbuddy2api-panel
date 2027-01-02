package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/linguo2625469/workbuddy2api-panel/internal/auth"
	"github.com/linguo2625469/workbuddy2api-panel/internal/livecfg"
	"github.com/linguo2625469/workbuddy2api-panel/internal/pool"
	"github.com/linguo2625469/workbuddy2api-panel/internal/scheduler"
	"github.com/linguo2625469/workbuddy2api-panel/internal/upstream"
)

func TestChatIngressHotConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	p := pool.New("")
	defer p.Close()
	up := upstream.New()
	live := livecfg.New(livecfg.Snapshot{})
	sch := scheduler.New(scheduler.Config{})
	restart, err := saveConfig([]byte(`{"inbound_chat_limit":{"per_min":12,"burst":2,"max_concurrent":4},"server":{"max_payload_bytes":12345}}`), path, live, p, up, sch)
	if err != nil || len(restart) != 0 {
		t.Fatal(restart, err)
	}
	for _, bad := range []string{`{"inbound_chat_limit":{"burst":-1}}`, `{"server":{"max_payload_bytes":-1}}`} {
		if _, err := saveConfig([]byte(bad), path, live, p, up, sch); err == nil {
			t.Fatal("bad update accepted")
		}
	}
	if snap := live.Load(); snap.InboundChatLimit != (livecfg.ChatLimit{PerMin: 12, Burst: 2, MaxConcurrent: 4}) || snap.MaxPayloadBytes != 12345 {
		t.Fatal(snap)
	}
}

func TestAliasRoutingReplacementAndValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"api_key":"key","models":{"hidden":["hidden"],"aliases":{"stale":"old"}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	p := pool.New("")
	live := livecfg.New(livecfg.Snapshot{})
	up := upstream.New()
	sch := scheduler.New(scheduler.Config{})
	save := func(aliases string) error {
		_, err := saveConfig([]byte(`{"models":{"aliases":`+aliases+`}}`), path, live, p, up, sch)
		return err
	}
	if err := save(`{"a*":"fallback","abc*":"longest","abcd":"exact","exact":"not-recursive"}`); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"stale": "stale", "a1": "fallback", "abce": "longest", "abcd": "exact", "cn:abcd": "cn:abcd", "global:abcd": "global:abcd"} {
		if got := live.Load().ResolveAlias(name); got != want {
			t.Fatalf("%s resolved to %s, want %s", name, got, want)
		}
	}
	if err := save(`{"a*b":"bad"}`); err == nil || live.Load().ResolveAlias("abcd") != "exact" {
		t.Fatal("invalid config applied")
	}
	if err := save(`{}`); err != nil {
		t.Fatal(err)
	}
	disk, err := Load(path)
	if err != nil || disk.APIKey != "key" || len(disk.Models.Hidden) != 1 || len(disk.Models.Aliases) != 0 || live.Load().ResolveAlias("abcd") != "abcd" {
		t.Fatalf("alias deletion failed: %v", err)
	}
}

// TestSaveConfigPromptHotReload 回归：在线修改 prompt.mode / prompt.text 必须立即写入 livecfg
// 且 restart_required 不包含 prompt.*；从 passthrough 切到 custom 时提示词文本必须非空可用。
func TestSaveConfigPromptHotReload(t *testing.T) {
	fp := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(fp, []byte(`{"prompt":{"mode":"passthrough"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	p := pool.New("")
	live := livecfg.New(livecfg.Snapshot{PromptMode: "passthrough"})
	up := upstream.New()
	sch := scheduler.New(scheduler.Config{})

	// 1. 切到 custom + 内联正文：必须热生效且提示文本非空。
	restart, err := saveConfig([]byte(`{"prompt":{"mode":"custom","text":"HOT_RELOAD_PROMPT"}}`), fp, live, p, up, sch)
	if err != nil {
		t.Fatalf("saveConfig failed: %v", err)
	}
	for _, r := range restart {
		if r == "prompt.mode" || r == "prompt.file" || r == "prompt.text" || r == "listen" {
			t.Fatalf("unexpected restart-required field %q for hot prompt change: %v", r, restart)
		}
	}
	snap := live.Load()
	if snap.PromptMode != "custom" || snap.PromptText != "HOT_RELOAD_PROMPT" {
		t.Fatalf("live snapshot prompt not hot-applied: mode=%q text=%q", snap.PromptMode, snap.PromptText)
	}

	// 2. 切回 passthrough 再切 custom（不重新提交 text）：预加载文本仍保留，不会静默失效。
	if _, err := saveConfig([]byte(`{"prompt":{"mode":"passthrough"}}`), fp, live, p, up, sch); err != nil {
		t.Fatal(err)
	}
	if _, err := saveConfig([]byte(`{"prompt":{"mode":"custom"}}`), fp, live, p, up, sch); err != nil {
		t.Fatal(err)
	}
	if snap := live.Load(); snap.PromptMode != "custom" || snap.PromptText != "HOT_RELOAD_PROMPT" {
		t.Fatalf("toggle passthrough->custom lost text: mode=%q text=%q", snap.PromptMode, snap.PromptText)
	}

	// 3. 非法 file（不存在）必须在保存时报错，且不破坏当前 live 快照与磁盘文件。
	before, _ := os.ReadFile(fp)
	_, err = saveConfig([]byte(`{"prompt":{"mode":"custom","file":"/nonexistent/path/prompt.md","text":""}}`), fp, live, p, up, sch)
	if err == nil {
		t.Fatal("expected error for nonexistent prompt.file when prompt.text is empty")
	}
	after, _ := os.ReadFile(fp)
	if string(before) != string(after) {
		t.Fatal("failed save must not modify config.json")
	}
	if snap := live.Load(); snap.PromptText != "HOT_RELOAD_PROMPT" {
		t.Fatalf("failed save must not mutate live prompt: %q", snap.PromptText)
	}
}

// TestSaveConfigGlobalEnabledHotReload 回归：global.enabled 在线修改后，livecfg / upstream / auth
// 三处开关同步更新，且不列入 restart_required（测试结束恢复原值防污染其他用例）。
func TestSaveConfigGlobalEnabledHotReload(t *testing.T) {
	oldAuth := auth.GlobalEnabled()
	t.Cleanup(func() { auth.SetGlobalEnabled(oldAuth) })

	fp := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(fp, []byte(`{"global":{"enabled":true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	p := pool.New("")
	v := true
	live := livecfg.New(livecfg.Snapshot{GlobalEnabled: &v})
	up := upstream.New()
	up.SetGlobalEnabled(true)
	auth.SetGlobalEnabled(true)
	sch := scheduler.New(scheduler.Config{})

	restart, err := saveConfig([]byte(`{"global":{"enabled":false}}`), fp, live, p, up, sch)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(restart, "global.enabled") {
		t.Fatalf("global.enabled should not require restart, got %v", restart)
	}
	if snap := live.Load(); snap.GlobalEnabled == nil || *snap.GlobalEnabled {
		t.Fatalf("live.GlobalEnabled should be false, got %v", snap.GlobalEnabled)
	}
	if up.GlobalEnabledValue() {
		t.Fatal("up.GlobalEnabledValue() should be false")
	}
	if auth.GlobalEnabled() {
		t.Fatal("auth.GlobalEnabled() should be false")
	}
}

// TestRestartRequiredFieldsDiff 回归：restartRequiredFields 必须按新旧差分计算，而不是无条件全量返回。
func TestRestartRequiredFieldsDiff(t *testing.T) {
	base := Default()
	// 仅改 api_key：不应有任何重启项。
	modified := *base
	modified.APIKey = "new-key"
	if got := restartRequiredFields(base, &modified); len(got) != 0 {
		t.Fatalf("api_key-only change should have empty restart list, got %v", got)
	}

	// 改 listen：仅返回 listen。
	modified2 := *base
	modified2.Listen = "127.0.0.1:9999"
	if got := restartRequiredFields(base, &modified2); !slices.Equal(got, []string{"listen"}) {
		t.Fatalf("listen change restart list = %v, want [listen]", got)
	}

	// 改 prompt.mode：不在重启列表中。
	b, _ := json.Marshal(base)
	_ = b
	pmod := ParsePromptModeForTest(t, base)
	_ = pmod
}

func ParsePromptModeForTest(t *testing.T, base *Config) string {
	t.Helper()
	c, err := ParseConfig([]byte(`{"prompt":{"mode":"custom"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := restartRequiredFields(base, c); slices.Contains(got, "prompt.mode") {
		t.Fatalf("prompt.mode must be hot-reloadable, got %v", got)
	}
	return c.Prompt.Mode
}

// TestPromptTextPriorityAndPassthroughFileTolerance 验证：
//  1. prompt.text 优先级高于 prompt.file 与内置默认；
//  2. passthrough 模式下 prompt.file 不存在时不报错（保留原宽松契约）；
//  3. custom 模式下 prompt.text 非空即使 file 不存在也可用 text（内联优先）。
func TestPromptTextPriorityAndPassthroughFileTolerance(t *testing.T) {
	c, err := ParseConfig([]byte(`{"prompt":{"mode":"passthrough","file":"/nonexistent/prompt.md"}}`))
	if err != nil {
		t.Fatalf("passthrough with missing file should not error: %v", err)
	}
	if c.PromptText != "" {
		t.Fatalf("passthrough PromptText should be empty, got %q", c.PromptText)
	}

	c2, err := ParseConfig([]byte(`{"prompt":{"mode":"custom","text":"INLINE_WINS","file":"/nonexistent/prompt.md"}}`))
	if err != nil {
		t.Fatalf("inline prompt.text should bypass missing prompt.file: %v", err)
	}
	if c2.PromptText != "INLINE_WINS" {
		t.Fatalf("PromptText=%q want INLINE_WINS", c2.PromptText)
	}
}
