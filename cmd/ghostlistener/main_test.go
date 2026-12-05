package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRoutes(t *testing.T) {
	cfg := Config{ClientID: "x", BaseURL: "http://127.0.0.1:8080", AllowedUsers: []string{"me"}}
	store, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	api := newAPI(cfg, store)
	h := routes(&Auth{cfg: cfg, store: store, api: api}, &apiHandlers{store: store, api: api})

	cases := []struct {
		method, path, site string
		code               int
		body               string
	}{
		{"GET", "/", "", 200, "<!doctype html>"},
		{"GET", "/stats", "", 200, "<!doctype html>"}, // client route falls back to the app
		{"GET", "/api/nope", "", 404, `"error"`},
		{"GET", "/api/status", "", 401, "sign in"},
		{"GET", "/api/search?q=x", "", 401, "sign in"},
		{"GET", "/api/artists/x", "", 401, "sign in"},
		{"GET", "/api/albums/x", "", 401, "sign in"},
		{"PUT", "/api/settings", "", 401, "sign in"},
		{"PUT", "/api/settings", "cross-site", 403, ""}, // CSRF refused before auth
		{"POST", "/logout", "", 401, "sign in"},
		{"POST", "/logout", "cross-site", 403, ""},
		{"GET", "/healthz", "", 200, "ok"},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, c.path, strings.NewReader("{}"))
		if c.site != "" {
			req.Header.Set("Sec-Fetch-Site", c.site)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.code || !strings.Contains(strings.ToLower(rec.Body.String()), c.body) {
			t.Errorf("%s %s: got %d %q, want %d containing %q", c.method, c.path, rec.Code, rec.Body.String()[:min(80, rec.Body.Len())], c.code, c.body)
		}
	}
}

func TestHTTPServerTimeouts(t *testing.T) {
	srv := newHTTPServer("127.0.0.1:0", nil)
	if srv.ReadHeaderTimeout <= 0 || srv.ReadTimeout <= 0 || srv.WriteTimeout <= 0 || srv.IdleTimeout <= 0 {
		t.Fatalf("expected all server timeouts to be positive: %+v", srv)
	}
}
