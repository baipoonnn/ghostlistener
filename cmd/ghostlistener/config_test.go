package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"strings"
	"testing"
)

func mapGetenv(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadConfigNormalizesBaseURLScheme(t *testing.T) {
	cfg, err := loadConfig(mapGetenv(map[string]string{
		"SPOTIFY_CLIENT_ID":   "cid",
		"GHOST_ALLOWED_USERS": "alice",
		"GHOST_BASE_URL":      "HTTPS://ghost.example.com/",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.BaseURL != "https://ghost.example.com" {
		t.Fatalf("BaseURL = %q, want %q", cfg.BaseURL, "https://ghost.example.com")
	}
}

func TestLoadConfigValidatesSoloistWS(t *testing.T) {
	base := func(ws string) map[string]string {
		return map[string]string{
			"SPOTIFY_CLIENT_ID":   "cid",
			"GHOST_ALLOWED_USERS": "alice",
			"SOLOIST_WS":          ws,
		}
	}
	for _, tc := range []struct {
		in   string
		want string
	}{
		{"ws://127.0.0.1:3679", "ws://127.0.0.1:3679"},
		{"WS://localhost:3679", "ws://localhost:3679"},
		{"wss://soloist.internal:3679/ws", "wss://soloist.internal:3679/ws"},
		{"ws://[::1]:3679", "ws://[::1]:3679"},
	} {
		cfg, err := loadConfig(mapGetenv(base(tc.in)))
		if err != nil {
			t.Errorf("SOLOIST_WS=%q: unexpected error: %v", tc.in, err)
			continue
		}
		if cfg.SoloistWS != tc.want {
			t.Errorf("SOLOIST_WS=%q: got %q, want %q", tc.in, cfg.SoloistWS, tc.want)
		}
	}
	for _, bad := range []string{
		"http://127.0.0.1:3679",
		"https://127.0.0.1:3679",
		"ws://",
		"wss:///nohost",
		"://broken",
		"127.0.0.1:3679",
	} {
		if _, err := loadConfig(mapGetenv(base(bad))); err == nil {
			t.Errorf("SOLOIST_WS=%q: expected validation error, got nil", bad)
		}
	}
}

func TestLoadConfigActionableErrors(t *testing.T) {
	valid := func(overrides map[string]string) map[string]string {
		m := map[string]string{
			"SPOTIFY_CLIENT_ID":   "cid",
			"GHOST_ALLOWED_USERS": "alice",
		}
		for k, v := range overrides {
			m[k] = v
		}
		return m
	}

	// Valid loopback IPv4/IPv6 HTTP and listen addresses still pass.
	for _, tc := range []map[string]string{
		{"GHOST_BASE_URL": "http://127.0.0.1:8080", "GHOST_LISTEN": "127.0.0.1:8080"},
		{"GHOST_BASE_URL": "http://[::1]:8080", "GHOST_LISTEN": "[::1]:8080"},
		{"GHOST_BASE_URL": "https://ghost.example.com", "GHOST_LISTEN": ":8080"},
	} {
		if _, err := loadConfig(mapGetenv(valid(tc))); err != nil {
			t.Errorf("valid config %v returned error: %v", tc, err)
		}
	}

	cases := []struct {
		name      string
		overrides map[string]string
		wantSub   string
	}{
		{"placeholder client id", map[string]string{"SPOTIFY_CLIENT_ID": "your-spotify-app-client-id"}, "placeholder"},
		{"placeholder allowed user", map[string]string{"GHOST_ALLOWED_USERS": "your-spotify-username"}, "placeholder"},
		{"base url with callback", map[string]string{"GHOST_BASE_URL": "https://ghost.example.com/callback"}, "/callback"},
		{"base url localhost http", map[string]string{"GHOST_BASE_URL": "http://localhost:8080"}, "127.0.0.1"},
		{"base url remote http", map[string]string{"GHOST_BASE_URL": "http://ghost.example.com"}, "https://"},
		{"base url query string", map[string]string{"GHOST_BASE_URL": "https://ghost.example.com?a=1"}, "query string"},
		{"listen with scheme", map[string]string{"GHOST_LISTEN": "http://127.0.0.1:8080"}, "without http://"},
		{"listen missing host colon", map[string]string{"GHOST_LISTEN": "8080"}, "host:port"},
		{"listen out of range port", map[string]string{"GHOST_LISTEN": "127.0.0.1:70000"}, "invalid port"},
		{"soloist http scheme", map[string]string{"SOLOIST_WS": "http://127.0.0.1:3679"}, "ws://"},
	}
	for _, tc := range cases {
		_, err := loadConfig(mapGetenv(valid(tc.overrides)))
		if err == nil {
			t.Errorf("%s: expected error, got nil", tc.name)
			continue
		}
		if !strings.Contains(err.Error(), tc.wantSub) {
			t.Errorf("%s: error = %q, want substring %q", tc.name, err.Error(), tc.wantSub)
		}
	}
}

func TestStartupErrorFormatting(t *testing.T) {
	if got := formatStateError("/data", fs.ErrPermission); !strings.Contains(got, "65532") || !strings.Contains(got, "UserNS=keep-id") {
		t.Errorf("permission state error = %q, want UID 65532 and Podman UserNS guidance", got)
	}
	if got := formatStateError("/data", errors.New("mkdir /data: read-only file system")); !strings.Contains(got, ":ro") {
		t.Errorf("read-only state error = %q, want :ro guidance", got)
	}
	var bad map[string]any
	jsonErr := json.Unmarshal([]byte("{bad"), &bad)
	if got := formatStateError("/data", jsonErr); !strings.Contains(got, "state.json") {
		t.Errorf("corrupt json state error = %q, want state.json mentioned", got)
	}
	if got := formatListenError("127.0.0.1:8080", errors.New("listen tcp 127.0.0.1:8080: bind: address already in use")); !strings.Contains(got, "GHOST_PORT") {
		t.Errorf("in-use listen error = %q, want GHOST_PORT guidance", got)
	}
	if got := formatListenError("0.0.0.0:80", fs.ErrPermission); !strings.Contains(got, "1024") {
		t.Errorf("privileged port error = %q, want 1024 guidance", got)
	}
}

func TestGhostPort(t *testing.T) {
	base := map[string]string{"SPOTIFY_CLIENT_ID": "cid", "GHOST_ALLOWED_USERS": "me"}
	load := func(extra map[string]string) (Config, error) {
		env := maps.Clone(base)
		maps.Copy(env, extra)
		return loadConfig(func(k string) string { return env[k] })
	}

	c, err := load(nil)
	if err != nil || c.Listen != "127.0.0.1:4467" || c.BaseURL != "http://127.0.0.1:4467" {
		t.Fatalf("default = %q %q %v, want port 4467", c.Listen, c.BaseURL, err)
	}
	c, err = load(map[string]string{"GHOST_PORT": "9123"})
	if err != nil || c.Listen != "127.0.0.1:9123" || c.RedirectURI() != "http://127.0.0.1:9123/callback" {
		t.Fatalf("GHOST_PORT=9123 gave %q %q %v", c.Listen, c.RedirectURI(), err)
	}
	// An explicit GHOST_LISTEN or GHOST_BASE_URL still wins.
	c, err = load(map[string]string{"GHOST_PORT": "9123", "GHOST_LISTEN": "0.0.0.0:7000", "GHOST_BASE_URL": "https://ghost.example.com"})
	if err != nil || c.Listen != "0.0.0.0:7000" || c.BaseURL != "https://ghost.example.com" {
		t.Fatalf("explicit settings gave %q %q %v", c.Listen, c.BaseURL, err)
	}
	for _, bad := range []string{"0", "70000", "abc"} {
		if _, err := load(map[string]string{"GHOST_PORT": bad}); err == nil || !strings.Contains(err.Error(), "GHOST_PORT") {
			t.Errorf("GHOST_PORT=%q: err = %v, want a GHOST_PORT error", bad, err)
		}
	}
}
