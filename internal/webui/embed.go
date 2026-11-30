package webui

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed all:static
var files embed.FS

func Handler() http.Handler {
	sub, err := fs.Sub(files, "static")
	if err != nil {
		return http.NotFoundHandler()
	}
	fileServer := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		path := r.URL.Path
		if path == "/" || path == "/index.html" || !strings.Contains(strings.TrimPrefix(path, "/"), ".") {
			data, err := files.ReadFile("static/index.html")
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(data)
			return
		}
		fileServer.ServeHTTP(w, r)
	})
}

func HasIndex() bool {
	_, err := files.ReadFile("static/index.html")
	return err == nil
}
