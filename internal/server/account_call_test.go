package server

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/linguo2625469/workbuddy2api-panel/internal/auth"
	"github.com/linguo2625469/workbuddy2api-panel/internal/livecfg"
	"github.com/linguo2625469/workbuddy2api-panel/internal/storage"
)

const expiredReply = `{"error":{"code":"access_token_expired","message":"token expired"}}`
const refreshedReply = `{"code":0,"data":{"accessToken":"fresh","refreshToken":"rotated","expiresIn":3600}}`

func recoveryConfig(t *testing.T) Config {
	t.Helper()
	cfg := compatPoolConfig()
	cfg.MaxRotate = 3
	cfg.Pool = testPoolWith(&auth.Auth{UID: "first", AccessToken: "old", RefreshToken: "original", ExpiresAt: 9999999999}, &auth.Auth{UID: "second", AccessToken: "old", RefreshToken: "original", ExpiresAt: 9999999999})
	cfg.Pool.SetMaxInFlight(1)
	cfg.Live = livecfg.New(livecfg.Snapshot{InboundChatLimit: livecfg.ChatLimit{PerMin: 1, MaxConcurrent: 1}})
	db, err := storage.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	cfg.MediaDB = db
	t.Cleanup(func() { db.Close(); cfg.Pool.Close() })
	return cfg
}

func TestAccountRejectionsStopEveryProtocol(t *testing.T) {
	inputs := map[string]string{
		"/v1/search": `{"query":"golang"}`, "/v1/search/messages": messagesBody("golang", true),
		"/v1/fetch": `{"url":"https://go.dev"}`, "/v1/images/generations": `{"prompt":"PRIVATE"}`, "/v1/videos": `{"prompt":"PRIVATE"}`,
		"/mcp": `{"id":4,"jsonrpc":"2.0","method":"tools/call","params":{"name":"generate_image","arguments":{"prompt":"PRIVATE"}}}`,
	}
	for path, body := range chatInputs {
		inputs[path] = body
	}
	for _, tc := range []struct {
		status, want int
		kind, body   string
	}{
		{403, 403, "account_restricted", `{"error":{"data":{"code":"11140","pad":"` + strings.Repeat("x", 400) + `","message":"request illegal"}}}`},
		{200, 403, "account_restricted", `{"code":11140,"msg":"request illegal"}`},
		{401, 502, "upstream_auth", `<html>401 PRIVATE</html>`},
		{401, 502, "upstream_auth", `{"requestId":"12153","msg":"invalid_token","prompt":"token expired"}`},
		{401, 502, "upstream_auth", `{"msg":"access token expired","usage":{"credit":1}}`},
		{401, 503, "session_revoked", `{"error":"session_revoked"}`},
		{429, 429, "soft_rate", `{"code":11140,"prompt":"request illegal","msg":"The model provider is rate-limiting requests."}`},
	} {
		for path, body := range inputs {
			t.Run(fmt.Sprint(tc.status, tc.kind, path), func(t *testing.T) {
				cfg := recoveryConfig(t)
				var hits atomic.Int32
				cfg.Upstream = newSearchUpstream(t, func(w http.ResponseWriter, r *http.Request) {
					hits.Add(1)
					w.Header().Set("Content-Type", "application/json")
					if tc.status == 429 {
						w.Header().Set("Retry-After", "37")
					}
					w.WriteHeader(tc.status)
					io.WriteString(w, tc.body)
				})
				w := gatewayRequest(NewHandler(cfg), "POST", path, body)
				want := tc.want
				if path == "/mcp" {
					want = 200
					if !strings.Contains(w.Body.String(), `"isError":true`) {
						t.Fatal(w.Body)
					}
				}
				out := gatewayJSON(t, w, want)
				e := cfg.RequestLog.Snapshot().Recent[0]
				if hits.Load() != 1 || e.OK || e.FailureKind != tc.kind || e.FailureReason == "" || strings.Contains(jsonText(e), "PRIVATE") || strings.Contains(jsonText(out), "<html>") {
					t.Fatalf("hits=%d log=%+v out=%v", hits.Load(), e, out)
				}
				st, ok := cfg.Pool.Status(e.Account)
				if !ok || st.InFlight != 0 || st.Disabled != (tc.kind == "account_restricted" || tc.kind == "session_revoked") || st.NeedsLogin != (tc.kind == "session_revoked") {
					t.Fatalf("unexpected account: %+v", st)
				}
				if tc.status == 429 && (w.Header().Get("Retry-After") != "37" || !st.Cooling || time.Until(st.Until) < 35*time.Second || time.Until(st.Until) > 38*time.Second) {
					t.Fatal(w.Header(), st)
				}
			})
		}
	}
}

func TestAccountRefreshBoundedAndPersists(t *testing.T) {
	for _, tc := range []struct {
		name                           string
		refreshStatus, want, wantCalls int
	}{
		{"recover", 200, 200, 2}, {"still expired", 200, 502, 2}, {"refresh revoked", 401, 503, 1}, {"refresh failed", 503, 503, 1}, {"preflight", 200, 502, 1},
	} {
		for path, body := range chatInputs {
			t.Run(tc.name+path, func(t *testing.T) {
				cfg := recoveryConfig(t)
				cfg.Pool.Disable("second", "test")
				a := cfg.Pool.AuthByUID("first")
				a.FilePath = filepath.Join(t.TempDir(), "account.json")
				if tc.name == "preflight" {
					a.ExpiresAt = 1
				}
				if err := a.SaveAtomic(); err != nil {
					t.Fatal(err)
				}
				var calls, refreshes atomic.Int32
				cfg.Upstream = newSearchUpstream(t, func(w http.ResponseWriter, r *http.Request) {
					if strings.HasSuffix(r.URL.Path, "/refresh") {
						refreshes.Add(1)
						w.WriteHeader(tc.refreshStatus)
						if tc.refreshStatus == 401 {
							io.WriteString(w, `{"msg":"Session has been revoked"}`)
						} else if tc.refreshStatus == 200 {
							io.WriteString(w, refreshedReply)
						}
						return
					}
					if calls.Add(1) == 2 && tc.name == "recover" {
						if r.Header.Get("Authorization") != "Bearer fresh" || r.Header.Get("X-User-Id") != "first" {
							t.Error("did not reuse refreshed owner")
						}
						data, _ := os.ReadFile(a.FilePath)
						if !strings.Contains(string(data), "rotated") {
							t.Error("retry before persist")
						}
						io.WriteString(w, sseOK)
						return
					}
					w.WriteHeader(401)
					io.WriteString(w, expiredReply)
				})
				gatewayJSON(t, gatewayRequest(NewHandler(cfg), "POST", path, body), tc.want)
				st, _ := cfg.Pool.Status("first")
				e := cfg.RequestLog.Snapshot().Recent[0]
				if int(calls.Load()) != tc.wantCalls || refreshes.Load() != 1 || st.NeedsLogin != (tc.refreshStatus == 401) || st.InFlight != 0 || e.Attempts != tc.wantCalls || (e.FailureKind == "") != (tc.want == 200) {
					t.Fatal(calls.Load(), refreshes.Load(), st, e)
				}
			})
		}
	}
}

func TestExpiredReadOnlyToolsAndPaidSubmissions(t *testing.T) {
	for _, tc := range []struct {
		op, path, body, result string
		paid                   bool
	}{
		{"search", "/v1/search", `{"query":"hello"}`, searchOKBody, false},
		{"fetch", "/v1/fetch", `{"url":"https://go.dev"}`, `{"markdown":"ok"}`, false},
		{"status", "/v1/videos/tasks", `{"task_id":"job"}`, `{"status":"pending"}`, false},
		{"image", "/v1/images/generations", `{"prompt":"draw"}`, "", true},
		{"edit", "/v1/images/edits", `{"prompt":"edit","image":"data:image/png;base64,iVBORw0KGgo="}`, "", true},
		{"video", "/v1/videos", `{"prompt":"movie"}`, "", true},
		{"mcp", "/mcp", `{"id":1,"jsonrpc":"2.0","method":"tools/call","params":{"name":"generate_video","arguments":{"prompt":"draw"}}}`, "", true},
	} {
		t.Run(tc.op, func(t *testing.T) {
			cfg := recoveryConfig(t)
			if err := cfg.MediaDB.CreateVideo(context.Background(), storage.VideoTask{ID: "job", UID: "first", Model: "cn:test", Status: "queued", Result: []byte(`{}`)}); err != nil {
				t.Fatal(err)
			}
			var calls, refreshes atomic.Int32
			cfg.Upstream = newSearchUpstream(t, func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/refresh") {
					refreshes.Add(1)
					io.WriteString(w, refreshedReply)
					return
				}
				if calls.Add(1) == 1 {
					w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token", error_description="The access token expired"`)
					w.WriteHeader(401)
					return
				}
				if r.Header.Get("Authorization") != "Bearer fresh" {
					t.Error("wrong account")
				}
				io.WriteString(w, tc.result)
			})
			w := gatewayRequest(NewHandler(cfg), "POST", tc.path, tc.body)
			if tc.paid {
				if calls.Load() != 1 || refreshes.Load() != 0 || tc.op != "mcp" && w.Code != 502 || tc.op == "mcp" && !strings.Contains(w.Body.String(), `"isError":true`) {
					t.Fatal(w.Code, w.Body, calls.Load(), refreshes.Load())
				}
			} else if calls.Load() != 2 || refreshes.Load() != 1 || w.Code != 200 {
				t.Fatal(w.Code, w.Body, calls.Load(), refreshes.Load())
			}
		})
	}
}

func TestRetryAfterExcludesFallback(t *testing.T) {
	cfg := compatPoolConfig()
	var hits atomic.Int32
	cfg.Upstream = newSearchUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Retry-After", time.Now().Add(time.Minute).UTC().Format(http.TimeFormat))
		w.WriteHeader(429)
	})
	h := NewHandler(cfg)
	w := gatewayRequest(h, "POST", "/v1/search", `{"query":"test"}`)
	if w.Code != 429 || w.Header().Get("Retry-After") == "" {
		t.Fatal(w.Code, w.Header())
	}
	gatewayRequest(h, "POST", "/v1/chat/completions", chatInputs["/v1/chat/completions"])
	if hits.Load() != 1 {
		t.Fatal("fallback ignored Retry-After")
	}
}

// Two requests went out with the same access token, but the second rejection
// arrives after the first refresh flight is gone. Do not spend the new RT.
func TestLateExpiryReusesPublishedRefresh(t *testing.T) {
	cfg := compatPoolConfig()
	cfg.Pool.SetMaxInFlight(2)
	cfg.Pool.Add(&auth.Auth{UID: "owner", AccessToken: "old", RefreshToken: "original", ExpiresAt: 9999999999})
	var sent, refreshes, success atomic.Int32
	both, firstDone := make(chan struct{}), make(chan struct{})
	cfg.Upstream = newSearchUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/refresh") {
			refreshes.Add(1)
			io.WriteString(w, refreshedReply)
			return
		}
		if r.Header.Get("Authorization") == "Bearer fresh" {
			success.Add(1)
			io.WriteString(w, sseOK)
			return
		}
		var wait <-chan struct{}
		if sent.Add(1) == 1 {
			wait = both
		} else {
			close(both)
			wait = firstDone
		}
		select {
		case <-wait:
		case <-time.After(3 * time.Second):
			t.Error("requests did not overlap")
		}
		w.WriteHeader(401)
		io.WriteString(w, expiredReply)
	})
	h := NewHandler(cfg)
	results := make(chan *httptest.ResponseRecorder, 2)
	for i := 0; i < 2; i++ {
		go func() { results <- gatewayRequest(h, "POST", "/v1/responses", chatInputs["/v1/responses"]) }()
	}
	first := <-results
	close(firstDone)
	gatewayJSON(t, first, 200)
	gatewayJSON(t, <-results, 200)
	if sent.Load() != 2 || refreshes.Load() != 1 || success.Load() != 2 {
		t.Fatal(sent.Load(), refreshes.Load(), success.Load())
	}
}

func TestStreamRejectionNoRecoveryOrRawLog(t *testing.T) {
	for _, tc := range []struct {
		kind, frame string
		disabled    bool
	}{
		{"account_restricted", `{"error":{"code":11140,"message":"request illegal","requestId":"PRIVATE"}}`, true},
		{"session_revoked", `{"error":{"code":"session_revoked","message":"PRIVATE"}}`, true},
		{"access_expired", `{"error":{"code":"access_token_expired","message":"PRIVATE"}}`, false},
	} {
		for path, body := range chatInputs {
			t.Run(tc.kind+path, func(t *testing.T) {
				cfg := recoveryConfig(t)
				calls := 0
				cfg.Upstream = newFakeUpstream(t, func(string) (int, string, bool) {
					calls++
					return 200, "data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\ndata: " + tc.frame + "\n\n" + sseOK, true
				})
				w := gatewayRequest(NewHandler(cfg), "POST", path, `{"stream":true,`+body[1:])
				e := cfg.RequestLog.Snapshot().Recent[0]
				st, _ := cfg.Pool.Status(e.Account)
				if w.Code != 200 || calls != 1 || e.OK || e.FailureKind != tc.kind || e.Outcome != "stream_error" || st.Disabled != tc.disabled || strings.Contains(jsonText(e), "PRIVATE") || strings.Contains(w.Body.String(), "你好") {
					t.Fatal(w.Code, w.Body, e, st, calls)
				}
			})
		}
	}
}

func TestRotationKeepsOneInboundTokenAndFinalCause(t *testing.T) {
	for _, ok := range []bool{true, false} {
		cfg := recoveryConfig(t)
		calls := 0
		cfg.Upstream = newFakeUpstream(t, func(string) (int, string, bool) {
			calls++
			if calls == 1 {
				return 402, `{"msg":"insufficient credits"}`, false
			}
			if ok {
				return 200, sseOK, true
			}
			return 503, `{"msg":"upstream PRIVATE"}`, false
		})
		h := NewHandler(cfg)
		gatewayRequest(h, "POST", "/v1/responses", chatInputs["/v1/responses"])
		e := cfg.RequestLog.Snapshot().Recent[0]
		if calls != 2 || e.Attempts != 2 || e.OK != ok || !ok && e.FailureKind != "server" || ok && e.FailureKind != "" || strings.Contains(jsonText(e), "PRIVATE") {
			t.Fatal(calls, e)
		}
		gatewayJSON(t, gatewayRequest(h, "POST", "/v1/messages", chatInputs["/v1/messages"]), 429)
	}
}

func TestRefreshReplayNeverFallsThroughToRotation(t *testing.T) {
	cfg := recoveryConfig(t)
	var hits, refreshes atomic.Int32
	cfg.Upstream = newSearchUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/refresh") {
			refreshes.Add(1)
			io.WriteString(w, refreshedReply)
			return
		}
		if hits.Add(1) == 1 {
			w.WriteHeader(401)
			io.WriteString(w, expiredReply)
			return
		}
		w.WriteHeader(503)
		io.WriteString(w, `{"msg":"unavailable"}`)
	})
	gatewayJSON(t, gatewayRequest(NewHandler(cfg), "POST", "/v1/responses", chatInputs["/v1/responses"]), 503)
	if hits.Load() != 2 || refreshes.Load() != 1 {
		t.Fatal(hits.Load(), refreshes.Load())
	}
}
