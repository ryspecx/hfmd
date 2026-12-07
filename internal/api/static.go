package api

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// NewStaticHandler 创建前端静态资源处理器，未命中的路径回退到 index.html。
func NewStaticHandler(dist fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(dist))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if p == "" || p == "." {
			p = "index.html"
		}
		if strings.HasPrefix(p, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		if _, err := fs.Stat(dist, p); err != nil {
			cloned := r.Clone(r.Context())
			cloned.URL.Path = "/"
			fileServer.ServeHTTP(w, cloned)
			return
		}
		fileServer.ServeHTTP(w, r)
	})
}
