package main

import (
	"crypto/sha256"
	"encoding/base64"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ghostlistener/web"
)

func TestBuildUICSP(t *testing.T) {
	html := []byte(`<!doctype html><html><body>
		<script src="/app.js"></script>
		<script>console.log("hi");</script>
		<script></script>
	</body></html>`)
	sum := sha256.Sum256([]byte(`console.log("hi");`))
	wantHash := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"

	csp := buildUICSP(html)
	for _, part := range []string{
		"default-src 'self'",
		"script-src 'self' " + wantHash,
		"style-src 'self' 'unsafe-inline'",
		"img-src 'self' https: data:",
		"object-src 'none'",
		"base-uri 'self'",
		"form-action 'self'",
		"frame-ancestors 'none'",
	} {
		if !strings.Contains(csp, part) {
			t.Errorf("CSP %q missing %q", csp, part)
		}
	}
	if strings.Contains(csp, "script-src 'self' 'unsafe-inline'") {
		t.Errorf("script-src must not allow unsafe-inline: %q", csp)
	}
}

func TestUIHandlerCSPIncludesBootstrapHash(t *testing.T) {
	files, err := fs.Sub(web.Build, "build")
	if err != nil {
		t.Fatal(err)
	}
	indexHTML, err := fs.ReadFile(files, "index.html")
	if err != nil {
		t.Fatal(err)
	}
	hashes := inlineScriptHashes(indexHTML)
	if len(hashes) == 0 {
		t.Fatal("expected at least one inline script hash from SvelteKit index.html")
	}

	rec := httptest.NewRecorder()
	uiHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	csp := rec.Header().Get("Content-Security-Policy")
	for _, h := range hashes {
		if !strings.Contains(csp, h) {
			t.Errorf("UI CSP %q missing inline script hash %q", csp, h)
		}
	}
	if strings.Contains(csp, "script-src 'self' 'unsafe-inline'") {
		t.Errorf("UI CSP should not use script unsafe-inline: %q", csp)
	}
}

func TestUIHandlerDirectoriesFallBackToIndex(t *testing.T) {
	h := uiHandler()
	for _, p := range []string{"/_app/", "/_app", "/_app/immutable/", "/_app/immutable/chunks/"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s: got status %d, want 200", p, rec.Code)
		}
		body := strings.ToLower(rec.Body.String())
		if !strings.Contains(body, "<!doctype html>") {
			t.Errorf("GET %s: expected index.html fallback, got %q", p, body[:min(80, len(body))])
		}
		if strings.Contains(body, "<pre>") {
			t.Errorf("GET %s: returned HTML directory listing instead of index.html", p)
		}
	}
}
