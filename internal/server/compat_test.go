package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/linguo2625469/workbuddy2api-panel/internal/auth"
	"github.com/linguo2625469/workbuddy2api-panel/internal/livecfg"
	"github.com/linguo2625469/workbuddy2api-panel/internal/reqlog"
	"github.com/linguo2625469/workbuddy2api-panel/internal/usage"
)

func gatewayRequest(h http.Handler, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func gatewayJSON(t *testing.T, w *httptest.ResponseRecorder, code int) object {
	t.Helper()
	var out object
	if w.Code != code || json.Unmarshal(w.Body.Bytes(), &out) != nil || out == nil {
		t.Fatalf("HTTP %d %s, want %d and JSON", w.Code, w.Body, code)
	}
	return out
}

func gatewayEvents(t *testing.T, w *httptest.ResponseRecorder) []object {
	t.Helper()
	if w.Code != 200 || !w.Flushed || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/event-stream") {
		t.Fatalf("expected SSE: %d %v %s", w.Code, w.Header(), w.Body)
	}
	var events []object
	for i, block := range strings.Split(strings.TrimSpace(w.Body.String()), "\n\n") {
		kind, raw, ok := strings.Cut(block, "\ndata: ")
		var event object
		if !ok || json.Unmarshal([]byte(raw), &event) != nil || kind != "event: "+str(event["type"]) {
			t.Fatalf("malformed event %q", block)
		}
		if strings.HasPrefix(kind, "event: response.") && event["sequence_number"] != float64(i) {
			t.Fatalf("sequence %d: %v", i, event)
		}
		events = append(events, event)
	}
	return events
}

func compatPoolConfig() Config {
	p := testPoolWith(&auth.Auth{UID: "owner", AccessToken: "at-owner", ExpiresAt: 9999999999})
	p.SetMaxInFlight(1)
	return Config{Pool: p, MaxRotate: 1, Usage: usage.New(""), RequestLog: reqlog.New(reqlog.Config{})}
}

const callsStream = `data: {"choices":[{"index":0,"delta":{"reasoning_content":"计划"}}]}

data: {"choices":[{"delta":{"content":"调用"}}]}

data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"a","function":{"name":"alpha","arguments":"{\"x\":"}},{"index":1,"id":"b","function":{"name":"beta","arguments":"{\"y\":"}}]}}]}

data: {"choices":[{"delta":{"tool_calls":[{"index":1,"function":{"arguments":"2}"}},{"index":0,"function":{"arguments":"1}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":12,"completion_tokens":4,"prompt_tokens_details":{"cached_tokens":2},"total_tokens":16,"credit":4}}

data: [DONE]

`

func TestCompatTurnsAndParallelTools(t *testing.T) {
	for _, anthropic := range []bool{true, false} {
		for _, stream := range []bool{true, false} {
			t.Run(fmt.Sprintf("messages=%v/stream=%v", anthropic, stream), func(t *testing.T) {
				cfg := compatPoolConfig()
				cfg.Live = livecfg.New(livecfg.Snapshot{APIKey: "test-key", ModelAliases: map[string]string{"front-*": "cn:actual"}})
				sent := make(chan object, 1)
				cfg.Upstream = newSearchUpstream(t, func(w http.ResponseWriter, r *http.Request) {
					b, _ := readObject(r.Body)
					sent <- b
					w.Header().Set("Content-Type", "text/event-stream")
					io.WriteString(w, callsStream)
				})
				path, body := "/v1/responses", `{"model":"front-test","instructions":"test","input":[{"type":"function_call","name":"prior","call_id":"old","arguments":"{}"},{"type":"function_call_output","call_id":"old","output":"value"},{"role":"user","content":[{"type":"input_image","image_url":"https://example.org/img"}]}],"tools":[{"type":"function","name":"alpha"},{"type":"function","name":"beta"}],"stream":%v}`
				if anthropic {
					path, body = "/v1/messages", `{"model":"front-test","system":[{"type":"text","text":"test"}],"max_tokens":64,"messages":[{"role":"assistant","content":[{"type":"tool_use","name":"prior","id":"old","input":{}}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"old","content":"value"},{"type":"image","source":{"type":"url","url":"https://example.org/img"}}]}],"tools":[{"name":"alpha"},{"name":"beta"}],"stream":%v}`
				}
				w := gatewayRequest(NewHandler(cfg), "POST", path, fmt.Sprintf(body, stream), "X-Api-Key", "test-key")
				if w.Code != 200 || len(sent) != 1 {
					t.Fatalf("status=%d: %s", w.Code, w.Body)
				}
				b := <-sent
				msgs := items(b["messages"])
				if b["model"] != "actual" || len(msgs) != 4 || obj(msgs[2])["tool_call_id"] != "old" || !strings.Contains(jsonText(msgs[3]), "image_url") || len(items(b["tools"])) != 2 {
					t.Fatalf("upstream request: %v", b)
				}
				var out object
				if stream {
					events := gatewayEvents(t, w)
					end := events[len(events)-1]
					if anthropic {
						if events[0]["type"] != "message_start" || end["type"] != "message_stop" || events[len(events)-2]["type"] != "message_delta" {
							t.Fatal(w.Body)
						}
						if strings.Count(w.Body.String(), "event: content_block_stop") != 4 || strings.Count(w.Body.String(), "input_json_delta") != 4 || !strings.Contains(w.Body.String(), `"stop_reason":"tool_use"`) {
							t.Fatal(w.Body)
						}
					} else {
						if events[0]["type"] != "response.created" || end["type"] != "response.completed" || strings.Count(w.Body.String(), "event: response.function_call_arguments.delta") != 4 {
							t.Fatal(w.Body)
						}
						out = obj(end["response"])
					}
				} else {
					out = gatewayJSON(t, w, 200)
				}
				if out != nil {
					if out["model"] != "front-test" || number(obj(out["usage"])["output_tokens"]) != 4 {
						t.Fatal(out)
					}
					if anthropic {
						c := items(out["content"])
						if len(c) != 4 || obj(c[0])["thinking"] != "计划" || out["stop_reason"] != "tool_use" || obj(obj(c[2])["input"])["x"] != float64(1) || obj(c[3])["id"] != "b" {
							t.Fatal(out)
						}
					} else {
						o := items(out["output"])
						if len(o) != 4 || obj(o[0])["type"] != "reasoning" || obj(o[2])["arguments"] != `{"x":1}` || obj(o[3])["arguments"] != `{"y":2}` {
							t.Fatal(out)
						}
					}
				}
				if st, _ := cfg.Pool.Status("owner"); st.Credits != 996 || st.InFlight != 0 || st.TokenUsage.RequestCount != 1 {
					t.Fatalf("accounting: %+v", st)
				}
			})
		}
	}
}

func TestCompatCountAuthAndHiddenAlias(t *testing.T) {
	cfg := compatPoolConfig()
	cfg.Live = livecfg.New(livecfg.Snapshot{APIKey: "secret", ModelAliases: map[string]string{"public": "cn:private"}, HiddenModels: livecfg.NormalizeHiddenModels([]string{"private"})})
	cfg.Upstream = newFakeUpstream(t, func(string) (int, string, bool) { t.Fatal("local request contacted upstream"); return 500, "", false })
	h := NewHandler(cfg)
	const countPath = "/v1/messages/count_tokens"
	const body = `{"model":"public","messages":[{"role":"user","content":"你好"}]}`
	w := gatewayRequest(h, "POST", countPath, body, "X-Api-Key", "secret")
	if number(gatewayJSON(t, w, 200)["input_tokens"]) < 1 || w.Header().Get("X-Token-Count-Estimated") != "true" {
		t.Fatal(w.Body)
	}
	for _, path := range []string{countPath, "/v1/messages", "/v1/responses", "/mcp"} {
		gatewayJSON(t, gatewayRequest(h, "POST", path, body, "X-Api-Key", "secret", "Authorization", "Bearer wrong"), 401)
	}
	gatewayJSON(t, gatewayRequest(h, "GET", "/status", "", "X-Api-Key", "secret"), 401)
	for _, path := range []string{"/v1/messages", "/v1/chat/completions"} {
		gatewayJSON(t, gatewayRequest(h, "POST", path, body, "Authorization", "Bearer secret"), 400)
	}
	gatewayJSON(t, gatewayRequest(h, "POST", "/v1/responses", `{"model":"m","input":"hello","previous_response_id":"resp_x"}`, "X-Api-Key", "secret"), 400)
}

func TestCompatStreamFailures(t *testing.T) {
	for _, tail := range []string{"", `data: {"error":{"message":"bad input"}}` + "\n\n" + sseOK, "data: malformed\n\n"} {
		cfg := compatPoolConfig()
		cfg.Upstream = newFakeUpstream(t, func(string) (int, string, bool) {
			return 200, "data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n" + tail, true
		})
		h := NewHandler(cfg)
		w := gatewayRequest(h, "POST", "/v1/responses", `{"model":"m","input":"hello","stream":true}`)
		events := gatewayEvents(t, w)
		if events[len(events)-1]["type"] != "response.failed" || strings.Contains(w.Body.String(), "response.completed") || strings.Contains(w.Body.String(), "你好") {
			t.Fatal(w.Body)
		}
		if snap := cfg.RequestLog.Snapshot(); snap.Failed != 1 || snap.Recent[0].Outcome != reqlog.OutcomeStreamError {
			t.Fatal(snap)
		}
		gatewayJSON(t, gatewayRequest(h, "POST", "/v1/messages", `{"model":"m","messages":[{"role":"user","content":"hello"}]}`), 502)
	}
}

func serverCallSSE(name, args string) string {
	return `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"t1","function":{"name":` + quoteJSON(name) + `,"arguments":` + quoteJSON(args) + `}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":2,"completion_tokens":3,"total_tokens":5,"credit":1}}` + "\n\ndata: [DONE]\n\n"
}

func TestHostedToolsAndAccounting(t *testing.T) {
	for _, name := range []string{"web_search", "image_generation"} {
		t.Run(name, func(t *testing.T) {
			cfg := compatPoolConfig()
			cfg.Live = livecfg.New(livecfg.Snapshot{InboundChatLimit: livecfg.ChatLimit{PerMin: 1, MaxConcurrent: 1}})
			cfg.Upstream = newSearchUpstream(t, func(w http.ResponseWriter, r *http.Request) {
				b, _ := readObject(r.Body)
				switch r.URL.Path {
				case "/v2/chat/completions":
					msgs := items(b["messages"])
					if len(msgs) == 1 {
						io.WriteString(w, serverCallSSE(name, `{"query":"golang","prompt":"garden"}`))
						return
					}
					if len(msgs) != 3 || obj(msgs[2])["tool_call_id"] != "t1" || b["tool_choice"] != nil || b["tools"] != nil {
						t.Errorf("unpaired follow-up: %v", b)
					}
					io.WriteString(w, sseOK)
				case "/agenttool/v1/search":
					io.WriteString(w, searchOKBody)
				case "/v2/images/generations":
					io.WriteString(w, `{"code":0,"data":{"data":[{"b64_json":"aW1n"}],"usage":{"credit":5}}}`)
				default:
					t.Errorf("unexpected call %s", r.URL.Path)
				}
			})
			h := NewHandler(cfg)
			if name == "web_search" {
				body := strings.Replace(messagesBody("search", true), `"max_uses":5`, `"max_uses":1`, 1)
				out := gatewayJSON(t, gatewayRequest(h, "POST", "/v1/messages", body), 200)
				c := items(out["content"])
				if len(c) != 3 || obj(c[0])["id"] != obj(c[1])["tool_use_id"] || !strings.Contains(jsonText(c[1]), "go.dev") || obj(c[2])["text"] != "你好" || number(obj(out["usage"])["input_tokens"]) != 3 {
					t.Fatal(out)
				}
			} else {
				w := gatewayRequest(h, "POST", "/v1/responses", `{"model":"m","input":"garden","tools":[{"type":"image_generation"}],"tool_choice":{"type":"image_generation"},"stream":true}`)
				events := gatewayEvents(t, w)
				if events[len(events)-1]["type"] != "response.completed" || !strings.Contains(w.Body.String(), `"result":"aW1n"`) {
					t.Fatal(w.Body)
				}
			}
			s := cfg.RequestLog.Snapshot()
			if s.Completed != 1 || s.Succeeded != 1 || s.Recent[0].TotalTokens != 7 || s.Recent[0].Credit != cfg.Usage.Snapshot(0, nil).Totals.Credits {
				t.Fatalf("aggregated trace: %+v", s)
			}
		})
	}
}

func TestCompatFlushesBeforeUpstreamFinishes(t *testing.T) {
	for _, tc := range []struct{ name, first, match string }{
		{"text", `{"choices":[{"delta":{"content":"hello"}}]}`, `"delta":"hello"`},
		{"function", `{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"t1","function":{"name":"web_search","arguments":"{\"query\":"}}]}}]}`, `"delta":"{\"query\":"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := compatPoolConfig()
			finish := make(chan struct{})
			cfg.Upstream = newSearchUpstream(t, func(w http.ResponseWriter, r *http.Request) {
				io.WriteString(w, "data: "+tc.first+"\n\n")
				w.(http.Flusher).Flush()
				select {
				case <-finish:
				case <-r.Context().Done():
					return
				}
				io.WriteString(w, "data: [DONE]\n\n")
			})
			s := httptest.NewServer(NewHandler(cfg))
			defer s.Close()
			defer close(finish)
			client := s.Client()
			client.Timeout = 3 * time.Second
			res, err := client.Post(s.URL+"/v1/responses", "application/json", strings.NewReader(`{"model":"m","input":"q","stream":true,"tools":[{"type":"function","name":"web_search"}]}`))
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			buf := make([]byte, 128)
			var content strings.Builder
			for !strings.Contains(content.String(), tc.match) {
				n, e := res.Body.Read(buf)
				content.Write(buf[:n])
				if e != nil {
					t.Fatalf("no live delta: %v %s", e, content.String())
				}
			}
		})
	}
}

func TestHostedChoiceAndFailureAreTerminal(t *testing.T) {
	for _, choice := range []string{"none", "image_generation"} {
		cfg := compatPoolConfig()
		cfg.Upstream = newSearchUpstream(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/v2/chat/completions" {
				io.WriteString(w, serverCallSSE("image_generation", `{"prompt":"test"}`))
				return
			}
			if choice == "none" {
				t.Errorf("tool_choice:none executed a server tool")
			}
			http.Error(w, "unavailable", 503)
		})
		w := gatewayRequest(NewHandler(cfg), "POST", "/v1/responses", `{"model":"m","input":"hi","stream":true,"tools":[{"type":"image_generation"}],"tool_choice":"`+choice+`"}`)
		events := gatewayEvents(t, w)
		if choice == "none" {
			if strings.Contains(w.Body.String(), "response.image_generation_call") || strings.Contains(w.Body.String(), "response.function_call_arguments") || events[len(events)-1]["type"] != "response.failed" {
				t.Fatal(w.Body)
			}
		} else if events[len(events)-1]["type"] != "response.failed" || cfg.RequestLog.Snapshot().Failed != 1 || strings.Contains(w.Body.String(), "response.completed") {
			t.Fatal(w.Body)
		}
	}
}

func TestRevocationDoesNotRetryOnAnotherAccount(t *testing.T) {
	for _, expiry := range []int64{1, 9999999999} {
		cfg := compatPoolConfig()
		cfg.MaxRotate = 3
		cfg.Pool.Add(&auth.Auth{UID: "second", AccessToken: "second", ExpiresAt: 9999999999})
		cfg.Pool.Add(&auth.Auth{UID: "owner", AccessToken: "old", RefreshToken: "rt", ExpiresAt: expiry})
		calls := 0
		cfg.Upstream = newFakeUpstream(t, func(string) (int, string, bool) { calls++; return 401, `{"msg":"Session has been revoked"}`, false })
		w := gatewayRequest(NewHandler(cfg), "POST", "/v1/chat/completions", `{"model":"m","messages":[{"role":"user","content":"q"}]}`)
		gatewayJSON(t, w, 503)
		if st, _ := cfg.Pool.Status("owner"); calls != 1 || !st.NeedsLogin || st.InFlight != 0 {
			t.Fatalf("revocation: %+v calls=%d", st, calls)
		}
	}
}
