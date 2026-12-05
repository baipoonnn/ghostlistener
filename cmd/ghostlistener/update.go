package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// version is set when a release is built (-ldflags "-X main.version=v1.2.3").
// Builds from source say "dev" and never look for updates.
var version = "dev"

const latestReleaseURL = "https://api.github.com/repos/baipoonnn/ghostlistener/releases/latest"

// Update is a newer release than the one running, shown on the dashboard.
type Update struct {
	Version string `json:"version"`
	URL     string `json:"url"` // the release notes on GitHub
}

// updates asks GitHub once a day for the latest release. It only reads; the
// owner installs the update with `docker compose pull`.
type updates struct {
	url    string
	http   *http.Client
	latest atomic.Pointer[Update]
}

func newUpdates() *updates {
	return &updates{url: latestReleaseURL, http: &http.Client{Timeout: 15 * time.Second}}
}

// Latest is the newer release, or nil. Safe on a nil *updates.
func (u *updates) Latest() *Update {
	if u == nil {
		return nil
	}
	return u.latest.Load()
}

func (u *updates) Run(ctx context.Context) {
	for {
		if err := u.check(ctx); err != nil && ctx.Err() == nil {
			slog.Info("update check failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(24 * time.Hour):
		}
	}
}

func (u *updates) check(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	res, err := u.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", res.StatusCode)
	}
	var rel struct {
		Tag string `json:"tag_name"`
		URL string `json:"html_url"`
	}
	if err := json.NewDecoder(res.Body).Decode(&rel); err != nil {
		return err
	}
	if newerVersion(rel.Tag, version) && strings.HasPrefix(rel.URL, "https://github.com/") {
		u.latest.Store(&Update{Version: rel.Tag, URL: rel.URL})
	} else {
		u.latest.Store(nil)
	}
	return nil
}

// newerVersion reports whether tag is a later release than cur. Both look like
// v1.2.3; anything else, such as "dev", is never newer or older.
func newerVersion(tag, cur string) bool {
	a, ok1 := parseVersion(tag)
	b, ok2 := parseVersion(cur)
	if !ok1 || !ok2 {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

func parseVersion(s string) ([3]int, bool) {
	var v [3]int
	s, _, _ = strings.Cut(strings.TrimPrefix(s, "v"), "-")
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v[i] = n
	}
	return v, true
}
