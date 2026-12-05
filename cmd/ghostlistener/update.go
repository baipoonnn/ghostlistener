package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// version is set when a release is built (-ldflags "-X main.version=v1.2.3").
// Builds from source say "dev" and never look for updates.
var version = "dev"

const repoURL = "https://github.com/baipoonnn/ghostlistener"

// latestReleaseURL redirects to the newest release's page, such as
// .../releases/tag/v1.2.3. The REST API allows 60 unauthenticated requests an
// hour, even when nothing changed; this page has no such limit, so a minute
// between checks is cheap.
const latestReleaseURL = repoURL + "/releases/latest"

const (
	checkEvery      = time.Minute
	checkAfterError = 10 * time.Minute
)

// releaseURL is the release notes page for a version, or "" for a build
// that isn't a release.
func releaseURL(v string) string {
	if _, ok := parseVersion(v); !ok {
		return ""
	}
	return repoURL + "/releases/tag/" + v
}

// Update is a newer release than the one running, shown on the dashboard.
type Update struct {
	Version string `json:"version"`
	URL     string `json:"url"` // the release notes on GitHub
}

// updates asks GitHub every minute for the latest release. It only reads; the
// owner installs the update with `docker compose pull`.
type updates struct {
	url    string
	http   *http.Client
	latest atomic.Pointer[Update]
}

func newUpdates() *updates {
	return &updates{url: latestReleaseURL, http: &http.Client{
		Timeout: 15 * time.Second,
		// The redirect itself names the release; following it would fetch a whole page.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// Latest is the newer release, or nil. Safe on a nil *updates.
func (u *updates) Latest() *Update {
	if u == nil {
		return nil
	}
	return u.latest.Load()
}

func (u *updates) Run(ctx context.Context) {
	failing := false
	for {
		err := u.check(ctx)
		if err != nil && ctx.Err() == nil && !failing {
			// Once per outage, not once a minute.
			slog.Info("update check failed", "err", err)
		}
		failing = err != nil
		wait := checkEvery
		if failing {
			wait = checkAfterError
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

func (u *updates) check(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, u.url, nil)
	if err != nil {
		return err
	}
	res, err := u.http.Do(req)
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode < 300 || res.StatusCode > 399 {
		return fmt.Errorf("HTTP %d", res.StatusCode)
	}
	loc, err := res.Request.URL.Parse(res.Header.Get("Location"))
	if err != nil {
		return err
	}
	// Without a release, GitHub redirects to the releases list instead.
	_, tag, ok := strings.Cut(loc.Path, "/releases/tag/")
	if tag, err = url.PathUnescape(tag); err != nil {
		return err
	}
	if ok && loc.Scheme == "https" && loc.Host == "github.com" && newerVersion(tag, version) {
		u.latest.Store(&Update{Version: tag, URL: loc.String()})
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
