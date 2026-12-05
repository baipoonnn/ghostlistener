package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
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

	status, location := http.StatusFound, ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead {
			t.Errorf("method = %s, want HEAD", r.Method)
		}
		if location != "" {
			w.Header().Set("Location", location)
		}
		w.WriteHeader(status)
	}))
	defer srv.Close()
	u := newUpdates()
	u.url = srv.URL

	check := func(loc string) *Update {
		t.Helper()
		location = loc
		if err := u.check(context.Background()); err != nil {
			t.Fatal(err)
		}
		return u.Latest()
	}

	if got := check("https://github.com/baipoonnn/ghostlistener/releases/tag/v1.1.0"); got == nil ||
		got.Version != "v1.1.0" || got.URL != "https://github.com/baipoonnn/ghostlistener/releases/tag/v1.1.0" {
		t.Fatalf("Latest() = %+v, want v1.1.0", got)
	}
	// The running release caught up, so the note goes away.
	if got := check("https://github.com/baipoonnn/ghostlistener/releases/tag/v1.0.0"); got != nil {
		t.Fatalf("Latest() = %+v, want nil", got)
	}
	// A link that isn't GitHub is never shown.
	if got := check("https://example.com/releases/tag/v9.0.0"); got != nil {
		t.Fatalf("Latest() = %+v, want nil for a non-GitHub link", got)
	}
	// No release yet: GitHub sends the releases list instead of a tag.
	if got := check("https://github.com/baipoonnn/ghostlistener/releases"); got != nil {
		t.Fatalf("Latest() = %+v, want nil without a release", got)
	}
	// An error page is an error, not "no update".
	status, location = http.StatusNotFound, ""
	if err := u.check(context.Background()); err == nil {
		t.Fatal("check() on a 404 returned no error")
	}

	if (*updates)(nil).Latest() != nil {
		t.Fatal("nil updates should report no update")
	}
}

func TestReleaseURL(t *testing.T) {
	if got := releaseURL("v1.2.3"); got != "https://github.com/baipoonnn/ghostlistener/releases/tag/v1.2.3" {
		t.Errorf("releaseURL(v1.2.3) = %q", got)
	}
	if got := releaseURL("dev"); got != "" {
		t.Errorf("releaseURL(dev) = %q, want empty", got)
	}
}

func TestUpdatesRefresh(t *testing.T) {
	old := version
	version = "v1.0.0"
	defer func() { version = old }()

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Location", "https://github.com/baipoonnn/ghostlistener/releases/tag/v1.1.0")
		w.WriteHeader(http.StatusFound)
	}))
	defer srv.Close()
	u := newUpdates()
	u.url = srv.URL

	// The first status request checks at once, without waiting for it.
	u.Refresh()
	deadline := time.Now().Add(5 * time.Second)
	for u.Latest() == nil && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := u.Latest(); got == nil || got.Version != "v1.1.0" {
		t.Fatalf("Latest() = %+v after Refresh, want v1.1.0", got)
	}
	// The dashboard polls every few seconds; those don't check again.
	for range 5 {
		u.Refresh()
	}
	time.Sleep(50 * time.Millisecond)
	if n := hits.Load(); n != 1 {
		t.Fatalf("GitHub was asked %d times, want 1", n)
	}

	// Checking switched off: no updates value at all.
	(*updates)(nil).Refresh()
}
