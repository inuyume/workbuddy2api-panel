package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/linguo2625469/workbuddy2api-panel/internal/auth"
	"github.com/linguo2625469/workbuddy2api-panel/internal/livecfg"
	"github.com/linguo2625469/workbuddy2api-panel/internal/pool"
	"github.com/linguo2625469/workbuddy2api-panel/internal/prompt"
	"github.com/linguo2625469/workbuddy2api-panel/internal/upstream"
)

func newLiveCaptureUpstream(fn func(body string) (int, string)) (*upstream.Client, *[]string) {
	sentPtr := &[]string{}
	up := &upstream.Client{
		HTTP: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			raw, _ := io.ReadAll(r.Body)
			*sentPtr = append(*sentPtr, string(raw))
			status, body := fn(string(raw))
			ct := "text/event-stream"
			if status >= 400 {
				ct = "application/json"
			}
			return &http.Response{
				StatusCode: status,
				Header:     http.Header{"Content-Type": []string{ct}},
				Body:       io.NopCloser(strings.NewReader(body)),
			}, nil
		})},
		ChatBaseCN: "https://fake.example",
	}
	return up, sentPtr
}

// TestLiveConfigPromptAndGlobalHotApply 通过 live.Store 在线替换快照后，出站请求立即按新
// prompt.mode/prompt.text 改写，global.enabled=false 时 /v1/models 不再返回 global: 模型。
func TestLiveConfigPromptAndGlobalHotApply(t *testing.T) {
	oldAuth := auth.GlobalEnabled()
	auth.SetGlobalEnabled(true)
	t.Cleanup(func() { auth.SetGlobalEnabled(oldAuth) })

	up, sent := newLiveCaptureUpstream(func(string) (int, string) { return 200, sseOK })
	p := testPoolWith(&auth.Auth{UID: "u1", AccessToken: "at1", ExpiresAt: 9999999999})
	g := true
	live := livecfg.New(livecfg.Snapshot{PromptMode: "passthrough", GlobalEnabled: &g})
	h := NewHandler(Config{Pool: p, Upstream: up, PromptMode: "passthrough", GlobalEnabled: true, Live: live})

	// 初始 passthrough：原始 system 保留。
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/v1/chat/completions",
		strings.NewReader(`{"model":"glm-5.2","stream":true,"messages":[{"role":"system","content":"ORIG_SYS"},{"role":"user","content":"hi"}]}`)))
	if rec.Code != 200 {
		t.Fatalf("initial chat code=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains((*sent)[len(*sent)-1], "ORIG_SYS") {
		t.Fatalf("passthrough should keep original system: %s", (*sent)[len(*sent)-1])
	}

	// 热切换为 custom + 新正文：下一次请求出站 system 立即替换。
	g2 := false
	live.Store(livecfg.Snapshot{PromptMode: "custom", PromptText: "HOT_SYS_PROMPT", GlobalEnabled: &g2, ModelAliases: map[string]string{"external": "global:glm-5.2", "local": "cn:glm-5.2", "wild-*": "cn:glm-5.2"}})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/v1/chat/completions",
		strings.NewReader(`{"model":"glm-5.2","stream":true,"messages":[{"role":"system","content":"ORIG_SYS"},{"role":"user","content":"hi"}]}`)))
	if rec.Code != 200 {
		t.Fatalf("hot chat code=%d body=%s", rec.Code, rec.Body.String())
	}
	last := (*sent)[len(*sent)-1]
	if !strings.Contains(last, "HOT_SYS_PROMPT") || strings.Contains(last, "ORIG_SYS") {
		t.Fatalf("hot prompt.text not applied to outbound body: %s", last)
	}

	// global.enabled 热关闭后 modelList 不再返回 global: 模型（mock 动态模型目录避免外网拉取）。
	dynamicModelsCache.Lock()
	dynamicModelsCache.ids = []upstream.ModelInfo{{ID: "glm-5.2"}}
	dynamicModelsCache.fetched = time.Now()
	dynamicModelsCache.Unlock()
	t.Cleanup(func() {
		dynamicModelsCache.Lock()
		dynamicModelsCache.ids = nil
		dynamicModelsCache.fetched = time.Time{}
		dynamicModelsCache.Unlock()
	})

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/models", nil))
	if rec.Code != 200 {
		t.Fatalf("/v1/models code=%d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "global:") {
		t.Fatalf("global.enabled=false should hide global: models, got %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"id":"local"`) || strings.Contains(rec.Body.String(), `"id":"external"`) || strings.Contains(rec.Body.String(), "wild-*") {
		t.Fatal(rec.Body)
	}
	gatewayJSON(t, gatewayRequest(h, "POST", "/v1/responses", `{"model":"external","input":"hi"}`), 400)
}

// TestDegradeIsolatedBySystemFingerprint 端到端回归：客户端 A 的 system 触发内容误报后，
// 只有 A 的后续请求直达 Degraded；客户端 B 的不同 system 不被替换、正常透传。
func TestDegradeIsolatedBySystemFingerprint(t *testing.T) {
	up, sent := newLiveCaptureUpstream(func(body string) (int, string) {
		if strings.Contains(body, "SYSTEM_A_FLAG") && !strings.Contains(body, prompt.Degraded) {
			return 400, `{"code":"11-128","msg":"blocked by security policy"}`
		}
		return 200, sseOK
	})
	p := pool.New("")
	p.Add(&auth.Auth{UID: "u1", AccessToken: "at1", ExpiresAt: 9999999999})
	h := NewHandler(Config{Pool: p, Upstream: up, PromptMode: "passthrough"})

	// A 第一次请求：触发审核 400 → 降级重试 → 200。
	recA1 := httptest.NewRecorder()
	h.ServeHTTP(recA1, httptest.NewRequest("POST", "/v1/chat/completions",
		strings.NewReader(`{"model":"glm-5.2","stream":true,"messages":[{"role":"system","content":"SYSTEM_A_FLAG"},{"role":"user","content":"hi"}]}`)))
	if recA1.Code != 200 {
		t.Fatalf("A first req code=%d body=%s", recA1.Code, recA1.Body.String())
	}

	// B 的请求：system 为 SYSTEM_B_FLAG，绝不能被替换成 Degraded，也绝不能撞 400。
	recB := httptest.NewRecorder()
	h.ServeHTTP(recB, httptest.NewRequest("POST", "/v1/chat/completions",
		strings.NewReader(`{"model":"glm-5.2","stream":true,"messages":[{"role":"system","content":"SYSTEM_B_FLAG"},{"role":"user","content":"hi"}]}`)))
	if recB.Code != 200 {
		t.Fatalf("B req code=%d body=%s", recB.Code, recB.Body.String())
	}
	foundB := 0
	for _, b := range *sent {
		if strings.Contains(b, "SYSTEM_B_FLAG") {
			foundB++
			if strings.Contains(b, prompt.Degraded) {
				t.Fatalf("B system was contaminated by A degrade: %s", b)
			}
		}
	}
	if foundB != 1 {
		t.Fatalf("want exactly 1 upstream call carrying B system, got %d (all sent: %v)", foundB, *sent)
	}

	// A 第二次请求：直达 Degraded（不会再把 SYSTEM_A_FLAG 发给上游撞 400）。
	beforeA2 := len(*sent)
	recA2 := httptest.NewRecorder()
	h.ServeHTTP(recA2, httptest.NewRequest("POST", "/v1/chat/completions",
		strings.NewReader(`{"model":"glm-5.2","stream":true,"messages":[{"role":"system","content":"SYSTEM_A_FLAG"},{"role":"user","content":"hi again"}]}`)))
	if recA2.Code != 200 {
		t.Fatalf("A second req code=%d", recA2.Code)
	}
	if len(*sent)-beforeA2 != 1 {
		t.Fatalf("A second request should go straight to Degraded in 1 call, got %d", len(*sent)-beforeA2)
	}
	for _, b := range (*sent)[beforeA2:] {
		if strings.Contains(b, "SYSTEM_A_FLAG") {
			t.Fatalf("A second request should not contain original SYSTEM_A_FLAG: %s", b)
		}
	}
}

// TestChannelRefusedDoesNotTriggerGlobalDegrade 端到端回归：unapproved channel（渠道授权失败）
// 不会触发 system 降级，且仍走换号重试而不罚号。
func TestChannelRefusedDoesNotTriggerGlobalDegrade(t *testing.T) {
	up, sent := newLiveCaptureUpstream(func(string) (int, string) {
		return 400, `Illegal API invocation from an unapproved channel`
	})
	p := pool.New("")
	p.Add(&auth.Auth{UID: "u1", AccessToken: "at1", ExpiresAt: 9999999999})
	p.Add(&auth.Auth{UID: "u2", AccessToken: "at2", ExpiresAt: 9999999999})
	h := NewHandler(Config{Pool: p, Upstream: up, PromptMode: "passthrough", MaxRotate: 2})

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/v1/chat/completions",
		strings.NewReader(`{"model":"glm-5.2","stream":true,"messages":[{"role":"system","content":"KEEP_ME_SYS"},{"role":"user","content":"hi"}]}`)))
	if h.degrade.Active() {
		t.Fatal("unapproved channel must NOT trigger system prompt degrade")
	}
	for _, b := range *sent {
		if strings.Contains(b, prompt.Degraded) || !strings.Contains(b, "KEEP_ME_SYS") {
			t.Fatalf("channel refused must not rewrite system: %s", b)
		}
	}
	// 账号不应被禁用或硬冷却（ErrChannelRefused 不罚号）。
	for _, uid := range []string{"u1", "u2"} {
		if st, ok := p.Status(uid); ok && (st.Disabled || st.Cooling) {
			t.Fatalf("account %s should not be penalized on channel refused: %+v", uid, st)
		}
	}
}
