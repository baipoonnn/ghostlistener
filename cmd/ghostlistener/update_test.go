package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewerVersion(t *testing.T) {
	for _, c := range []struct {
		tag, cur string
		want     bool
	}{
		{"v1.2.4", "v1.2.3", true},
		{"v1.10.0", "v1.9.9", true},
		{"v2.0.0", "1.9.0", true},
		{"v1.2.3", "v1.2.3", false},
		{"v1.2.2", "v1.2.3", false},
		{"v1.3.0", "dev", false},
		{"nightly", "v1.0.0", false},
		{"v1.3.0-rc1", "v1.2.0", true},
	} {
		if got := newerVersion(c.tag, c.cur); got != c.want {
			t.Errorf("newerVersion(%q, %q) = %v, want %v", c.tag, c.cur, got, c.want)
		}
	}
}

func TestUpdatesCheck(t *testing.T) {
	old := version
	version = "v1.0.0"
	defer func() { version = old }()

	body := `{"tag_name":"v1.1.0","html_url":"https://github.com/baipoonnn/ghostlistener/releases/tag/v1.1.0"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) }))
	defer srv.Close()
	u := &updates{url: srv.URL, http: srv.Client()}

	if err := u.check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := u.Latest(); got == nil || got.Version != "v1.1.0" {
		t.Fatalf("Latest() = %+v, want v1.1.0", got)
	}

	// The running release caught up, so the note goes away.
	body = `{"tag_name":"v1.0.0","html_url":"https://github.com/baipoonnn/ghostlistener/releases/tag/v1.0.0"}`
	if err := u.check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := u.Latest(); got != nil {
		t.Fatalf("Latest() = %+v, want nil", got)
	}

	// A link that isn't GitHub is never shown.
	body = `{"tag_name":"v9.0.0","html_url":"https://example.com/x"}`
	u.check(context.Background())
	if got := u.Latest(); got != nil {
		t.Fatalf("Latest() = %+v, want nil for a non-GitHub link", got)
	}

	if (*updates)(nil).Latest() != nil {
		t.Fatal("nil updates should report no update")
	}
}
