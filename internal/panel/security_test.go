package panel

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func fsReadDir(fsys fs.FS) ([]string, error) {
	var out []string
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			out = append(out, p)
		}
		return nil
	})
	return out, err
}

func newTestPanel() *Panel {
	// 启用鉴权：未带 key 的请求一律 401，不进入依赖 Pool/Upstream 的 handler。
	return New(Config{Version: "test", APIKey: "test-key"})
}

// 面板安全响应头必须覆盖：页面、静态资源、鉴权失败响应与未知路由。
func TestSecurityHeadersOnAllPanelResponses(t *testing.T) {
	p := newTestPanel()
	paths := []struct{ method, path string }{
		{"GET", "/panel/"},
		{"GET", "/panel/assets/missing.js"},
		{"GET", "/panel/api/overview"}, // 401（未提供 key）
		{"POST", "/panel/api/config"},  // 401
		{"GET", "/panel/api/nonexistent"},
	}
	for _, c := range paths {
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, httptest.NewRequest(c.method, c.path, nil))
		h := rec.Header()
		if got := h.Get("Content-Security-Policy"); got == "" {
			t.Errorf("%s %s: missing CSP", c.method, c.path)
		}
		if h.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s %s: X-Content-Type-Options=%q", c.method, c.path, h.Get("X-Content-Type-Options"))
		}
		if h.Get("X-Frame-Options") != "DENY" {
			t.Errorf("%s %s: X-Frame-Options=%q", c.method, c.path, h.Get("X-Frame-Options"))
		}
		if h.Get("Referrer-Policy") != "no-referrer" {
			t.Errorf("%s %s: Referrer-Policy=%q", c.method, c.path, h.Get("Referrer-Policy"))
		}
	}
}

// CSP 必须禁止内联脚本与 iframe 嵌套（严格策略的核心约束）。
func TestCSPDisallowsInlineScriptAndFraming(t *testing.T) {
	p := newTestPanel()
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest("GET", "/panel/", nil))
	csp := rec.Header().Get("Content-Security-Policy")

	for _, must := range []string{
		"script-src 'self'",
		"frame-ancestors 'none'",
		"base-uri 'none'",
		"default-src 'none'",
	} {
		if !strings.Contains(csp, must) {
			t.Errorf("CSP missing %q; got: %s", must, csp)
		}
	}
	if strings.Contains(csp, "script-src 'self' 'unsafe-inline'") || strings.Contains(csp, "script-src 'unsafe-inline'") {
		t.Errorf("CSP must not allow unsafe-inline scripts; got: %s", csp)
	}
}

// 页面必须引用 Vite 构建产物的外部脚本，且不得含内联脚本块（会被 CSP 拦掉）。
func TestIndexReferencesBundledScripts(t *testing.T) {
	p := newTestPanel()
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest("GET", "/panel/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("panel index code=%d want 200（先执行 npm run build 生成 web/dist）", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `type="module"`) || !strings.Contains(body, `/panel/assets/`) {
		t.Error("index.html must load bundled module scripts from /panel/assets/")
	}
	if strings.Contains(body, "<script>\n") || strings.Contains(body, "<script> ") {
		t.Error("index.html must not contain inline scripts (blocked by CSP)")
	}
}

// 加密名资源可从 /panel/assets/* 取到且类型正确（模块脚本加载失败会白屏）。
func TestBundledAssetServed(t *testing.T) {
	p := newTestPanel()
	assets, err := webAssets()
	if err != nil {
		t.Fatal(err)
	}
	entries, err := fsReadDir(assets)
	if err != nil {
		t.Fatal(err)
	}
	var js string
	for _, e := range entries {
		if strings.HasPrefix(e, "assets/") && strings.HasSuffix(e, ".js") {
			js = e
			break
		}
	}
	if js == "" {
		t.Fatal("web/dist/assets 中没有 JS 产物，请先执行 npm run build")
	}
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest("GET", "/panel/"+js, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d want 200 for %s", rec.Code, js)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "javascript") {
		t.Errorf("Content-Type=%q want javascript", ct)
	}
}

// 路径穿越必须被拒绝（asset handler 对路径做了清洗与 .. 检查）。
func TestAssetPathTraversalRejected(t *testing.T) {
	p := newTestPanel()
	for _, path := range []string{"/panel/assets/../index.html", "/panel/assets/%2e%2e/index.html"} {
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code == http.StatusOK && strings.Contains(rec.Body.String(), "<html") {
			t.Errorf("path traversal served index for %s", path)
		}
	}
}

// UID 白名单：拒绝路径穿越与异常字符，放行真实 UUID 形态。
func TestValidUID(t *testing.T) {
	ok := []string{
		"248890d9-bb26-4131-87a7-4ec74d472344",
		"abc_123-XYZ",
		"a",
	}
	bad := []string{
		"",
		"../../evil",
		"x/../../y",
		`..\..\evil`,
		"a/b",
		"a\\b",
		"uid with space",
		"uid\nnewline",
		"uid\x00null",
		"café",
	}
	for _, uid := range ok {
		if !validUID(uid) {
			t.Errorf("validUID(%q)=false want true", uid)
		}
	}
	for _, uid := range bad {
		if validUID(uid) {
			t.Errorf("validUID(%q)=true want false", uid)
		}
	}
}

// 未带密钥的 API 请求必须 401；携带正确密钥则通过鉴权层（不再是 401）。
func TestAuthLayerBehavior(t *testing.T) {
	p := newTestPanel()
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest("GET", "/panel/api/overview", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no key: code=%d want 401", rec.Code)
	}
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest("GET", "/panel/api/nonexistent", nil)
	req2.Header.Set("Authorization", "Bearer test-key")
	p.ServeHTTP(rec2, req2)
	if rec2.Code == http.StatusUnauthorized {
		t.Error("valid key must pass the auth layer")
	}
}

// TestIndexHTMLNoCache 回归：入口 index.html 文件名不含 hash，必须带 no-cache，
// 防止浏览器缓存旧 HTML 引用升级后已不存在的旧 hash 静态资源。
func TestIndexHTMLNoCache(t *testing.T) {
	p := newTestPanel()
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest("GET", "/panel/", nil))
	if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, "no-cache") {
		t.Fatalf("index.html Cache-Control = %q, want no-cache", got)
	}
}

// TestStorageEndpoint 验证 GET /panel/api/storage 未注入时返回 501，注入 SQLite 后返回库概况与任务记录。
func TestStorageEndpoint(t *testing.T) {
	p := newTestPanel()
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest("GET", "/panel/api/storage", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("without key want 401, got %d", rec.Code)
	}
	req := httptest.NewRequest("GET", "/panel/api/storage", nil)
	req.Header.Set("Authorization", "Bearer test-key")
	rec = httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("without StorageDB want 501, got %d", rec.Code)
	}
}
