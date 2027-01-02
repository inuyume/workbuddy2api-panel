package server

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/linguo2625469/workbuddy2api-panel/internal/auth"
	"github.com/linguo2625469/workbuddy2api-panel/internal/storage"
)

func TestImageAndToolEndpoints(t *testing.T) {
	cfg := compatPoolConfig()
	cfg.ModelsHidden = []string{"hidden"}
	cfg.Upstream = newSearchUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer at-owner" {
			t.Error("missing upstream authorization")
		}
		switch r.URL.Path {
		case "/v3/config":
			io.WriteString(w, `{"code":0,"data":{"models":[{"id":"chat"},{"id":"hidden","tags":["text-to-image"]},{"id":"pic","tags":["text-to-image"]},{"id":"mov","tags":["image-to-video"]},{"id":"off","disabled":true,"tags":["text-to-video"]}]}}`)
		case "/v2/images/edits":
			b, _ := readObject(r.Body)
			if i := items(b["image"]); len(i) != 1 || !strings.HasPrefix(str(i[0]), "data:image/png;base64,") || b["model"] != "pic" {
				t.Errorf("bad edit: %v", b)
			}
			io.WriteString(w, `{"code":0,"data":{"created":1234,"data":[{"url":"https://example.org/result.png"}],"usage":{"credit":3.5}}}`)
		case "/v2/images/generations":
			io.WriteString(w, `{"data":[{"url":"data:image/png;base64,iVBORw0KGgo="}],"usage":{"credit":2}}`)
		case "/agenttool/v1/webfetch":
			io.WriteString(w, `{"code":0,"data":{"markdown":"page"}}`)
		case "/agenttool/v1/search":
			io.WriteString(w, searchOKBody)
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	})
	h := NewHandler(cfg)
	models := items(gatewayJSON(t, gatewayRequest(h, "GET", "/v1/generation/models", ""), 200)["data"])
	if len(models) != 2 || obj(models[0])["id"] != "cn:mov" || obj(models[1])["kind"] != "image" {
		t.Fatal(models)
	}
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	form.WriteField("prompt", "fix")
	form.WriteField("model", "cn:pic")
	f, err := form.CreateFormFile("image[]", "photo.png")
	if err != nil {
		t.Fatal(err)
	}
	f.Write([]byte("\x89PNG\r\n\x1a\n"))
	form.Close()
	edit := gatewayJSON(t, gatewayRequest(h, "POST", "/v1/images/edits", buf.String(), "Content-Type", form.FormDataContentType()), 200)
	if number(edit["created"]) != 1234 || !strings.Contains(jsonText(edit), "result.png") {
		t.Fatal(edit)
	}
	img := gatewayJSON(t, gatewayRequest(h, "POST", "/v1/images/generations", `{"prompt":"draw","response_format":"b64_json"}`), 200)
	if obj(items(img["data"])[0])["b64_json"] != "iVBORw0KGgo=" {
		t.Fatal(img)
	}
	if s := cfg.Usage.Snapshot(0, nil); s.Totals.Credits != 5.5 || s.Totals.Requests != 2 {
		t.Fatal(s)
	}
	if st, _ := cfg.Pool.Status("owner"); st.InFlight != 0 || st.Credits != 994 || len(st.ModelCosts) != 0 {
		t.Fatalf("%+v", st)
	}
	if got := gatewayJSON(t, gatewayRequest(h, "POST", "/v1/search", `{"query":"golang"}`), 200); len(items(got["results"])) != 1 {
		t.Fatal(got)
	}
	if got := gatewayJSON(t, gatewayRequest(h, "POST", "/v1/fetch", `{"url":"https://go.dev/"}`), 200); got["markdown"] != "page" {
		t.Fatal(got)
	}
}

func TestInvalidToolInputsNeverReachProvider(t *testing.T) {
	cfg := compatPoolConfig()
	cfg.Upstream = newFakeUpstream(t, func(string) (int, string, bool) { t.Fatal("unexpected upstream call"); return 500, "", false })
	h := NewHandler(cfg)
	for _, url := range []string{"http://localhost/", "http://127.0.0.1", "https://[::ffff:127.0.0.1]/", "https://192.168.0.10", "http://169.254.169.254/", "http://127.1/", "file:///tmp/img", "http://user:pw@example.com/", "https://example.com:8080/"} {
		gatewayJSON(t, gatewayRequest(h, "POST", "/v1/images/edits", jsonText(object{"prompt": "test", "image": url})), 400)
		gatewayJSON(t, gatewayRequest(h, "POST", "/v1/fetch", jsonText(object{"url": url})), 400)
	}
	for _, b := range []string{`{}`, `{"prompt":"test","mask":"x"}`, `{"prompt":"test","n":2}`} {
		gatewayJSON(t, gatewayRequest(h, "POST", "/v1/images/generations", b), 400)
	}
}

func TestVideoRestartOwnershipAndChargeOnce(t *testing.T) {
	cfg := compatPoolConfig()
	path := filepath.Join(t.TempDir(), "gateway.db")
	open := func() *storage.DB {
		db, err := storage.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		return db
	}
	cfg.MediaDB = open()
	var polls atomic.Int32
	both := make(chan struct{})
	cfg.Upstream = newSearchUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer at-owner" {
			t.Error("wrong task owner")
		}
		body, _ := readObject(r.Body)
		switch r.URL.Path {
		case "/v2/videos/generations":
			if body["watermark"] != true || number(body["seconds"]) != 5 || obj(body["extra_parameters"])["resolution"] != "720p" {
				t.Error(body)
			}
			io.WriteString(w, `{"code":0,"data":{"task_id":"job","status":"pending","prompt":"private","usage":{"credit":7,"input_tokens":6,"prompt":"private"}}}`)
		case "/v2/videos/tasks":
			if body["task_id"] != "job" {
				t.Error(body)
			}
			if polls.Add(1) == 2 {
				close(both)
			}
			select {
			case <-both:
			case <-time.After(3 * time.Second):
				t.Error("polls should overlap")
			}
			io.WriteString(w, `{"code":0,"data":{"status":"succeeded","video_url":"https://example.org/output.mp4","usage":{"output_video_tokens":14}}}`)
		default:
			t.Error(r.URL.Path)
		}
	})
	h := NewHandler(cfg)
	q := gatewayJSON(t, gatewayRequest(h, "POST", "/v1/videos", `{"prompt":"private","seconds":"5","resolution":"720p"}`), 200)
	if q["status"] != "queued" || q["id"] != "job" {
		t.Fatal(q)
	}
	task, err := cfg.MediaDB.Video(context.Background(), "job")
	if err != nil || task.UID != "owner" || bytes.Contains(task.Result, []byte("private")) {
		t.Fatalf("bad task: %s %v", task.Result, err)
	}
	cfg.MediaDB.Close()
	cfg.MediaDB = open()
	defer cfg.MediaDB.Close()
	cfg.Pool.Add(&auth.Auth{UID: "other", AccessToken: "other-key", ExpiresAt: 9999999999})
	cfg.Pool.SetCredits("other", 9999, 0)
	cfg.Pool.SetMaxInFlight(2)
	h = NewHandler(cfg)
	gatewayJSON(t, gatewayRequest(h, "GET", "/v1/videos/unknown", ""), 404)
	cfg.Pool.Disable("owner", "manual")
	gatewayJSON(t, gatewayRequest(h, "GET", "/v1/videos/job", ""), 409)
	cfg.Pool.Revive("owner")
	results := make(chan *httptest.ResponseRecorder, 2)
	go func() { results <- gatewayRequest(h, "GET", "/v1/videos/job", "") }()
	go func() { results <- gatewayRequest(h, "POST", "/v1/videos/tasks", `{"task_id":"job"}`) }()
	for i := 0; i < 2; i++ {
		res := gatewayJSON(t, <-results, 200)
		if res["status"] != "completed" || !strings.Contains(jsonText(res), "output.mp4") {
			t.Fatal(res)
		}
	}
	cached := gatewayJSON(t, gatewayRequest(h, "GET", "/v1/videos/job", ""), 200)
	if polls.Load() != 2 || cached["status"] != "completed" {
		t.Fatal(cached)
	}
	if s := cfg.Usage.Snapshot(0, nil); s.Totals.Requests != 1 || s.Totals.Credits != 7 || s.Totals.TotalTokens != 20 {
		t.Fatalf("duplicated or missing task usage: %+v", s)
	}
	if st, _ := cfg.Pool.Status("owner"); st.Credits != 993 || st.InFlight != 0 {
		t.Fatal(st)
	}
}

func TestSignedVideoURLsNeverPersistOrRecharge(t *testing.T) {
	cfg := recoveryConfig(t)
	var submits, polls atomic.Int32
	cfg.Upstream = newSearchUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v2/videos/generations" {
			submits.Add(1)
		} else if r.URL.Path == "/v2/videos/tasks" {
			polls.Add(1)
		} else {
			t.Error(r.URL.Path)
		}
		io.WriteString(w, `{"id":"paid","status":"completed","video_url":"https://cdn.example.org/file?signature=PRIVATE","usage":{"credit":2},"prompt":"PRIVATE"}`)
	})
	h := NewHandler(cfg)
	for _, w := range []*httptest.ResponseRecorder{gatewayRequest(h, "POST", "/v1/videos", `{"prompt":"PRIVATE"}`), gatewayRequest(h, "GET", "/v1/videos/paid", "")} {
		if w.Code != 200 || !strings.Contains(w.Body.String(), "signature=") {
			t.Fatal(w.Code, w.Body)
		}
	}
	task, err := cfg.MediaDB.Video(context.Background(), "paid")
	if err != nil || strings.Contains(string(task.Result), "PRIVATE") || strings.Contains(jsonText(cfg.RequestLog.Snapshot()), "PRIVATE") || submits.Load() != 1 || polls.Load() != 1 || cfg.Usage.Snapshot(0, nil).Totals.Credits != 2 {
		t.Fatal(task, err, submits.Load(), polls.Load())
	}
}

func TestMCPStatelessHTTP(t *testing.T) {
	cfg := compatPoolConfig()
	cfg.APIKey = "key"
	cfg.Version = "test"
	var calls atomic.Int32
	cfg.Upstream = newFakeUpstream(t, func(string) (int, string, bool) { calls.Add(1); return 200, searchOKBody, false })
	h := NewHandler(cfg)
	post := func(body string) *httptest.ResponseRecorder {
		return gatewayRequest(h, "POST", "/mcp", body, "Authorization", "Bearer key")
	}
	if w := gatewayRequest(h, "POST", "/mcp", `{}`, "X-Api-Key", "key", "Origin", "https://other.example"); w.Code != 403 {
		t.Fatal(w.Code)
	}
	init := gatewayJSON(t, post(`{"jsonrpc":"2.0","id":"a","method":"initialize","params":{"protocolVersion":"2025-11-25"}}`), 200)
	if init["id"] != "a" || obj(init["result"])["protocolVersion"] != "2025-11-25" {
		t.Fatal(init)
	}
	if w := post(`{"jsonrpc":"2.0","method":"notifications/initialized"}`); w.Code != 202 || w.Body.Len() != 0 {
		t.Fatal(w)
	}
	res := gatewayJSON(t, post(`{"jsonrpc":"2.0","id":4,"method":"tools/list"}`), 200)
	if len(items(obj(res["result"])["tools"])) != 7 {
		t.Fatal(res)
	}
	for _, raw := range []string{`[]`, `{`, `{} {}`, `{"jsonrpc":"2.0","id":true,"method":"tools/list"}`, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"web_search","arguments":{"query":"hello","max_results":1.5}}}`} {
		if out := gatewayJSON(t, post(raw), 200); out["error"] == nil {
			t.Fatal(out)
		}
	}
	before := cfg.RequestLog.Snapshot().Completed
	result := obj(gatewayJSON(t, post(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"web_search","arguments":{"query":"golang","max_results":2}}}`), 200)["result"])
	if result["isError"] != false || !strings.Contains(jsonText(result["structuredContent"]), "go.dev") || calls.Load() != 1 || cfg.RequestLog.Snapshot().Completed != before+1 {
		t.Fatal(result)
	}
	result = obj(gatewayJSON(t, post(`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"web_fetch","arguments":{"url":"http://localhost"}}}`), 200)["result"])
	if result["isError"] != true || calls.Load() != 1 || cfg.RequestLog.Snapshot().Recent[0].OK {
		t.Fatal(result)
	}
}
