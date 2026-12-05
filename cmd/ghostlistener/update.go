package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// version is set when a release is built (-ldflags "-X main.version=v1.2.3").
// Builds from source say "dev" and never look for updates.
var version = "dev"

const repoURL = "https://github.com/baipoonnn/ghostlistener"

// latestReleaseURL redirects to the newest release's page, such as
// .../releases/tag/v1.2.3. A HEAD request reads the tag from the redirect
// without fetching a page or touching the REST API's rate limit.
const latestReleaseURL = repoURL + "/releases/latest"

// checkEvery is how stale the answer may get while the dashboard is open.
const checkEvery = 10 * time.Minute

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

// updates asks GitHub for the latest release, but only while someone has the
// dashboard open: the first status request checks at once, later ones at
// most every checkEvery. Nobody looking means no requests. It only reads; the
// owner installs the update with `docker compose pull`.
type updates struct {
	url     string
	http    *http.Client
	latest  atomic.Pointer[Update]
	mu      sync.Mutex
	checked time.Time // last check started; zero until the first
	busy    bool
	failing bool // log one line per outage, not one per check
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

// Refresh starts a check in the background when the last one is older than
// checkEvery. The status request doesn't wait; its next poll sees the result.
// Safe on a nil *updates, which means checking is off.
func (u *updates) Refresh() {
	if u == nil {
		return
	}
	u.mu.Lock()
	if u.busy || time.Since(u.checked) < checkEvery {
		u.mu.Unlock()
		return
	}
	u.busy, u.checked = true, time.Now()
	u.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		err := u.check(ctx)
		cancel()
		u.mu.Lock()
		if err != nil && !u.failing {
			slog.Info("update check failed", "err", err)
		}
		u.failing, u.busy = err != nil, false
		u.mu.Unlock()
	}()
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
