// 前端托管 —— web/ 三件套打进 exe。
//
// 用 embed 而不是从磁盘读 web 目录，是为了交付只有一个文件：目标机器上不用带目录、
// 不会因为谁把 web 挪走了就打不开页面。代价是改一行 CSS 也要重新编译——开发期就这样，
// 反正构建一条命令的事，比"部署机器上少了个文件夹"这种现场问题好排太多。
package main

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed all:web
var 前端资源 embed.FS

// 新建前端路由 把 web/ 挂到根路径，并保证刷新不 404。
func 新建前端路由() http.Handler {
	子树, 错误 := fs.Sub(前端资源, "web")
	if 错误 != nil {
		panic("前端资源打包异常：" + 错误.Error()) // embed 编译期就验过，真到这步说明打包坏了
	}
	静态 := http.FileServer(http.FS(子树))

	return http.HandlerFunc(func(响应 http.ResponseWriter, 请求 *http.Request) {
		路径 := strings.TrimPrefix(请求.URL.Path, "/")
		if 路径 == "" {
			路径 = "index.html"
			请求.URL.Path = "/"
		}

		// 三件套一律 no-cache：每次带 ETag/Last-Modified 回源验证，未变则 304。
		// 这条必须在"空路径→index.html"改写**之后**判：先判后缀的话，访问 "/" 时路径是空串、
		// 不含 .html → 首页永远没 no-cache，浏览器按启发式强缓存旧页，表现就是"服务端更新了、
		// 页面还是旧的"。
		if strings.HasSuffix(路径, ".html") || strings.HasSuffix(路径, ".css") || strings.HasSuffix(路径, ".js") {
			// ★no-store，不写 no-cache：前端是 go:embed 进 exe 的（embed.FS 里文件 ModTime 是零值），
			//   http.FileServer 因此**发不出 ETag/Last-Modified**，no-cache 没有验证器可用，浏览器就直接拿旧副本
			//   渲染——改完前端、后端也重启了，页面上还是上一版文案，只能手动强刷（2026-12-07 左栏 等候时间
			//   就这么被卡住过：服务端 /app.js 已是新版，老板屏幕上仍是旧形状）。局域网重下 100KB 不算代价。
			响应.Header().Set("Cache-Control", "no-store")
		}

		// 找不到就呰实 404，**不做 SPA 回退**。
		// SPA 回退（任何未知路径都返 index.html）适合前端有 history 路由的单页应用；本前端只有一页，
		// 开了只会把「接口路径写错了」伪装成一个 200 的 HTML——排查时看到满屏 HTML 而不是 404，方向就拐跑了。
		if _, 错误 := fs.Stat(子树, 路径); 错误 != nil {
			响应.Header().Set("Content-Type", "text/plain; charset=utf-8")
			响应.WriteHeader(http.StatusNotFound)
			响应.Write([]byte("404 没有这个路径：" + 路径 + "\n"))
			return
		}
		静态.ServeHTTP(响应, 请求)
	})
}
