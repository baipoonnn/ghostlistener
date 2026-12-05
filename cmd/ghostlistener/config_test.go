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
