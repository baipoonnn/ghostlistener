package main

import (
	"crypto/sha256"
	"encoding/base64"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strings"

	"ghostlistener/web"
)

var (
	scriptTagRe = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script>`)
	scriptSrcRe = regexp.MustCompile(`(?i)(?:^|\s)src\s*=`)
)

// inlineScriptHashes returns CSP 'sha256-...' tokens for every non-empty inline
// <script> block in html. Line endings are normalized to LF per the HTML spec.
func inlineScriptHashes(html []byte) []string {
	matches := scriptTagRe.FindAllSubmatch(html, -1)
	seen := make(map[string]struct{}, len(matches))
	var hashes []string
	for _, m := range matches {
		attrs, body := m[1], m[2]
		if scriptSrcRe.Match(attrs) || len(body) == 0 {
			continue
		}
		norm := strings.ReplaceAll(string(body), "\r\n", "\n")
		norm = strings.ReplaceAll(norm, "\r", "\n")
		sum := sha256.Sum256([]byte(norm))
		tok := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
		if _, dup := seen[tok]; dup {
			continue
		}
		seen[tok] = struct{}{}
		hashes = append(hashes, tok)
	}
	return hashes
}

func buildUICSP(indexHTML []byte) string {
	scriptSrc := "'self'"
	if hashes := inlineScriptHashes(indexHTML); len(hashes) > 0 {
		scriptSrc += " " + strings.Join(hashes, " ")
	}
	return strings.Join([]string{
		"default-src 'self'",
		"script-src " + scriptSrc,
		"style-src 'self' 'unsafe-inline'",
		"img-src 'self' https: data:",
		"object-src 'none'",
		"base-uri 'self'",
		"form-action 'self'",
		"frame-ancestors 'none'",
	}, "; ")
}

// uiHandler serves the built dashboard. Unknown paths get index.html so the
// client-side router can handle them.
func uiHandler() http.Handler {
	files, err := fs.Sub(web.Build, "build")
	if err != nil {
		panic(err) // only if the embed path in package web is wrong
	}
	indexHTML, _ := fs.ReadFile(files, "index.html")
	csp := buildUICSP(indexHTML)
	fileServer := http.FileServerFS(files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy", csp)

		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" || name == "." {
			name = "index.html"
		}
		if info, err := fs.Stat(files, name); err != nil || info.IsDir() {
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
