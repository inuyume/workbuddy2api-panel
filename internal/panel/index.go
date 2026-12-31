// index.go 面板静态资源与安全响应头。
//
// 前端由 Vite 构建（internal/panel/web），产物经 go:embed 打进二进制：
//   - web/dist/index.html  入口页面
//   - web/dist/assets/*    带内容哈希的 JS / CSS / 字体
//
// 构建流程：npm --prefix internal/panel/web ci && npm --prefix internal/panel/web run build
// 之后 go build 才能嵌入产物（CI / Dockerfile 中均已加入该步骤）。
// 发布版仍为单文件二进制，运行时不依赖 Node.js。
package panel

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed web/dist
var webFS embed.FS

func webAssets() (fs.FS, error) { return fs.Sub(webFS, "web/dist") }

// csp 内容安全策略（严格版，无需 unsafe-inline 脚本）：
//   - default-src 'none'        默认全禁，逐个开口
//   - script-src 'self'         只跑同源构建产物（Vite 的 module script）
//   - style-src 'self' 'unsafe-inline'
//     Tailwind 产物来自同源；内联样式仅用于进度条宽度等展示数据。
//   - connect-src 'self'        前端 fetch 只能打本服务
//   - font-src 'self' data:     本地字体（Geist / Geist Mono）
//   - img-src 'self' data:      图标与内联图
//   - form-action 'none'        页面无表单提交目标（配置页是 JS 提交）
//   - frame-ancestors 'none'    禁止被任何站点 iframe 嵌套（点击劫持）
//   - base-uri 'none'          禁止注入 <base> 改写相对路径
const csp = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"connect-src 'self'; font-src 'self' data:; img-src 'self' data:; form-action 'none'; " +
	"frame-ancestors 'none'; base-uri 'none'"

// setSecurityHeaders 写入面板统一安全响应头（页面、静态资源与 API 都带）。
func setSecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Security-Policy", csp)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
}

func (p *Panel) index(w http.ResponseWriter, r *http.Request) {
	setSecurityHeaders(w)
	assets, err := webAssets()
	if err != nil {
		http.Error(w, "panel assets not built", http.StatusInternalServerError)
		return
	}
	raw, err := fs.ReadFile(assets, "index.html")
	if err != nil {
		http.Error(w, "panel assets not built", http.StatusInternalServerError)
		return
	}
	// index.html 不内嵌内容哈希（文件名恒定 index.html），必须每次回源校验，
	// 否则升级二进制/重新构建后浏览器仍用缓存的旧 HTML 去加载已不存在的旧 hash JS，
	// 表现为「更新后白屏/看不出界面变化」。带哈希的 /panel/assets/* 仍走 immutable 长缓存。
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(raw)
}

// asset 输出带内容哈希的静态资源。文件名含哈希时可长缓存；
// 所有路径先经 path.Clean 并强制相对，避免 ../ 穿越。
func (p *Panel) asset(w http.ResponseWriter, r *http.Request) {
	setSecurityHeaders(w)
	name := "assets/" + strings.TrimPrefix(path.Clean("/"+r.PathValue("path")), "/")
	if name == "assets/" || strings.HasPrefix(name, "assets/../") || strings.Contains(name, "..") {
		http.NotFound(w, r)
		return
	}
	assets, err := webAssets()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	data, err := fs.ReadFile(assets, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if strings.HasPrefix(name, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	switch path.Ext(name) {
	case ".js":
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	case ".css":
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case ".svg":
		w.Header().Set("Content-Type", "image/svg+xml")
	case ".woff2":
		w.Header().Set("Content-Type", "font/woff2")
	}
	_, _ = w.Write(data)
}
