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
