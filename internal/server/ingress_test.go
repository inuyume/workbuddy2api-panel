package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/linguo2625469/workbuddy2api-panel/internal/livecfg"
)

var chatInputs = map[string]string{
	"/v1/chat/completions": `{"model":"m","messages":[{"role":"user","content":"hi"}]}`,
	"/v1/messages":         `{"model":"m","messages":[{"role":"user","content":[{"type":"image","source":{"type":"url","url":"https://example.org/1"}},{"type":"image","source":{"type":"url","url":"https://example.org/2"}}]}]}`,
	"/v1/responses":        `{"model":"m","input":"hi"}`,
}

type unreadBody struct{ t *testing.T }

func (b unreadBody) Read([]byte) (int, error) { b.t.Fatal("rejection read the body"); return 0, io.EOF }

func TestIngressLimitsAcrossProtocols(t *testing.T) {
	cfg := compatPoolConfig()
	var calls int
	cfg.Upstream = newFakeUpstream(t, func(string) (int, string, bool) { calls++; return 200, sseOK, true })
	cfg.Live = livecfg.New(livecfg.Snapshot{})
	h := NewHandler(cfg)
	for path, body := range chatInputs {
		cfg.Live.Store(livecfg.Snapshot{MaxPayloadBytes: int64(len(body))})
		for _, unknown := range []bool{false, true} {
			req := httptest.NewRequest("POST", path, unreadBody{t})
			req.ContentLength = int64(len(body) + 1)
			if unknown {
				req.ContentLength = -1
				req.Body = io.NopCloser(strings.NewReader(body + " "))
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			out := gatewayJSON(t, w, 413)
			if path == "/v1/messages" {
				if out["type"] != "error" || obj(out["error"])["type"] != "request_too_large" {
					t.Fatal(out)
				}
			} else if obj(out["error"])["code"] != "request_too_large" {
				t.Fatal(out)
			}
		}
		if calls != 0 {
			t.Fatal("oversize reached upstream")
		}
	}
	for path, body := range chatInputs {
		cfg.Live.Store(livecfg.Snapshot{MaxPayloadBytes: int64(len(body))})
		req := httptest.NewRequest("POST", path, strings.NewReader(body))
		req.ContentLength = -1
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		gatewayJSON(t, w, 200)
	}
	limit := livecfg.Snapshot{APIKey: "k", InboundChatLimit: livecfg.ChatLimit{PerMin: 1, Burst: 1}}
	cfg.Live.Store(limit)
	gatewayJSON(t, gatewayRequest(h, "POST", "/v1/responses", chatInputs["/v1/responses"]), 401)
	gatewayJSON(t, gatewayRequest(h, "POST", "/v1/responses", chatInputs["/v1/responses"], "X-Api-Key", "k"), 200)
	for path := range chatInputs {
		req := httptest.NewRequest("POST", path, unreadBody{t})
		req.Header.Set("X-Api-Key", "k")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		out := gatewayJSON(t, w, 429)
		if w.Header().Get("Retry-After") == "" || path == "/v1/messages" && obj(out["error"])["type"] != "rate_limit_error" || path != "/v1/messages" && obj(out["error"])["code"] != "rate_limit_exceeded" {
			t.Fatal(w.Header(), out)
		}
		if e := cfg.RequestLog.Snapshot().Recent[0]; e.FailureKind != "inbound_limit" || e.Attempts != 0 {
			t.Fatal(e)
		}
	}
	if calls != 4 {
		t.Fatal(calls)
	}
}

func TestChatGatePartialRefillAndConcurrency(t *testing.T) {
	var g chatGate
	l := livecfg.ChatLimit{PerMin: 3, Burst: 2, MaxConcurrent: 1}
	now := time.Now()
	if g.enter(l, now) != 0 || g.enter(l, now) != 1 {
		t.Fatal("in-flight gate")
	}
	g.leave()
	if g.enter(l, now) != 0 {
		t.Fatal("concurrency rejection spent a token")
	}
	g.leave()
	if g.enter(l, now.Add(10500*time.Millisecond)) != 10 || g.enter(l, now.Add(20*time.Second)) != 0 {
		t.Fatal("fractional refill or retry-after")
	}
	g.leave()
}

func TestIngressDisconnectReleasesSSE(t *testing.T) {
	for path, body := range chatInputs {
		t.Run(path, func(t *testing.T) {
			cfg := compatPoolConfig()
			cfg.Live = livecfg.New(livecfg.Snapshot{InboundChatLimit: livecfg.ChatLimit{MaxConcurrent: 1}})
			var hits atomic.Int32
			closed := make(chan struct{})
			cfg.Upstream = newSearchUpstream(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				if hits.Add(1) == 1 {
					io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\n")
					w.(http.Flusher).Flush()
					select {
					case <-r.Context().Done():
						close(closed)
					case <-time.After(5 * time.Second):
						t.Error("upstream stream was not canceled")
					}
					return
				}
				io.WriteString(w, sseOK)
			})
			h := NewHandler(cfg)
			done := make(chan struct{}, 3)
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h.ServeHTTP(w, r); done <- struct{}{} }))
			defer s.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			req, _ := http.NewRequestWithContext(ctx, "POST", s.URL+path, strings.NewReader(`{"stream":true,`+body[1:]))
			resp, err := s.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != 200 {
				t.Fatal(resp.StatusCode)
			}
			for other, in := range chatInputs {
				gatewayJSON(t, gatewayRequest(h, "POST", other, in), 429)
			}
			resp.Body.Close()
			for _, ch := range []chan struct{}{closed, done} {
				select {
				case <-ch:
				case <-ctx.Done():
					t.Fatal("stream did not exit")
				}
			}
			gatewayJSON(t, gatewayRequest(h, "POST", path, body), 200)
			if hits.Load() != 2 {
				t.Fatal(hits.Load())
			}
		})
	}
}
