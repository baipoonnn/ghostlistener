package main

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// The dashboard is built by `npm --prefix web run build` before `go build`.
//
//go:embed all:web/build
var webBuild embed.FS

// uiHandler serves the built dashboard. Unknown paths get index.html so the
// client-side router can handle them.
func uiHandler() http.Handler {
	files, err := fs.Sub(webBuild, "web/build")
	if err != nil {
		panic(err) // only if the embed path above is wrong
	}
	fileServer := http.FileServerFS(files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy", "frame-ancestors 'none'")

		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" || name == "." {
			name = "index.html"
		}
		if _, err := fs.Stat(files, name); err != nil {
			h.Set("Cache-Control", "no-cache")
			http.ServeFileFS(w, r, files, "index.html")
			return
		}
		// Vite puts content-hashed files under _app/immutable/.
		if strings.HasPrefix(name, "_app/immutable/") {
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			h.Set("Cache-Control", "no-cache")
		}
		fileServer.ServeHTTP(w, r)
	})
}
