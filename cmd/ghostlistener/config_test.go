package main

import "testing"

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
