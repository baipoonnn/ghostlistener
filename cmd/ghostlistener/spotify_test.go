package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func newTestAPI(t *testing.T, rt http.RoundTripper) (*API, *Store) {
	t.Helper()
	store, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Update(func(s *State) {
		s.Token = Token{
			Access:  "tok-old",
			Refresh: "ref-1",
			Expiry:  time.Now().Add(time.Hour),
		}
	}); err != nil {
		t.Fatal(err)
	}
	a := newAPI(Config{ClientID: "cid"}, store)
	a.http = &http.Client{Transport: rt}
	a.baseBackoff = 5 * time.Millisecond
	return a, store
}

func TestAPIConcurrent401SingleRefresh(t *testing.T) {
	var refreshes atomic.Int32
	var apiHits atomic.Int32
	start := make(chan struct{})

	a, _ := newTestAPI(t, roundTripFunc(func(r *http.Request) (*http.Response, error) {
		rec := httptest.NewRecorder()
		if r.URL.Host == "accounts.spotify.com" {
			refreshes.Add(1)
			time.Sleep(20 * time.Millisecond)
			_ = json.NewEncoder(rec).Encode(tokenResponse{
				AccessToken: "tok-new",
				ExpiresIn:   3600,
			})
			return rec.Result(), nil
		}
		if r.Header.Get("Authorization") == "Bearer tok-old" {
			apiHits.Add(1)
			rec.WriteHeader(http.StatusUnauthorized)
			return rec.Result(), nil
		}
		rec.WriteHeader(http.StatusOK)
		_, _ = rec.WriteString(`{"id":"alice"}`)
		return rec.Result(), nil
	}))

	const n = 10
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for range n {
		wg.Go(func() {
			<-start
			me, err := a.Me(context.Background())
			if err != nil {
				errs <- err
				return
			}
			if me.ID != "alice" {
				errs <- fmt.Errorf("got ID %q, want alice", me.ID)
			}
		})
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	if got := refreshes.Load(); got != 1 {
		t.Fatalf("token refreshes = %d, want 1 (api 401 hits = %d)", got, apiHits.Load())
	}
}

func TestAPI429GroupingFormattingAndEviction(t *testing.T) {
	var calls atomic.Int32
	a, _ := newTestAPI(t, roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		rec := httptest.NewRecorder()
		rec.Header().Set("Retry-After", "15")
		rec.WriteHeader(http.StatusTooManyRequests)
		return rec.Result(), nil
	}))

	_, err := a.Track(context.Background(), "trackID111111111111111")
	if err == nil || !strings.Contains(err.Error(), "15s") {
		t.Fatalf("first 429 err = %v, want message containing 15s (not 0s)", err)
	}
	// A different track ID must hit the same grouped cooldown without calling upstream.
	_, err = a.Track(context.Background(), "trackID222222222222222")
	if err == nil || strings.Contains(err.Error(), "0s") {
		t.Fatalf("second track err = %v, want grouped cooldown in seconds", err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("upstream calls = %d, want 1 (grouped tracks/* cooldown)", got)
	}

	// Expired entries are evicted on load and setWait bounds total size.
	past := time.Now().Add(-time.Second)
	a.setWait("GET expired", past, time.Now())
	if _, ok := a.getWait("GET expired", time.Now()); ok {
		t.Fatal("expired wait entry should be evicted")
	}
	now := time.Now()
	for i := range 80 {
		a.setWait(fmt.Sprintf("GET custom/%d", i), now.Add(time.Minute), now)
	}
	a.waitMu.Lock()
	size := len(a.waits)
	a.waitMu.Unlock()
	if size > 64 {
		t.Fatalf("waits map size = %d, want <= 64", size)
	}
}

func TestAPI429ZeroRetryAfterBacksOff(t *testing.T) {
	var attempts atomic.Int32
	a, _ := newTestAPI(t, roundTripFunc(func(r *http.Request) (*http.Response, error) {
		attempts.Add(1)
		rec := httptest.NewRecorder()
		rec.Header().Set("Retry-After", "0")
		rec.WriteHeader(http.StatusTooManyRequests)
		return rec.Result(), nil
	}))
	a.baseBackoff = 10 * time.Millisecond

	start := time.Now()
	_, err := a.Me(context.Background())
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("expected error after 5 429 attempts")
	}
	if got := attempts.Load(); got != 5 {
		t.Fatalf("attempts = %d, want 5", got)
	}
	// 10 + 20 + 40 + 80 + 160 = 310ms; at least 150ms proves Retry-After:0 did not tight-loop.
	if elapsed < 150*time.Millisecond {
		t.Fatalf("elapsed = %v, expected exponential backoff instead of tight loop", elapsed)
	}
}

type errReadCloser struct{ err error }

func (e errReadCloser) Read([]byte) (int, error) { return 0, e.err }
func (e errReadCloser) Close() error             { return nil }

func TestAPIChecksNewRequestAndReadAllErrors(t *testing.T) {
	readBoom := errors.New("connection reset mid-body")
	a, _ := newTestAPI(t, roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       errReadCloser{err: readBoom},
		}, nil
	}))

	// Malformed URL path must return error rather than nil-pointer panicking.
	if _, err := a.do(context.Background(), http.MethodGet, "bad\x7fpath", nil); err == nil {
		t.Fatal("expected error for malformed path")
	}

	// Body read error on 200 OK must return error, not nil with zero struct.
	var out Me
	if _, err := a.do(context.Background(), http.MethodGet, "me", &out); !errors.Is(err, readBoom) {
		t.Fatalf("read error = %v, want %v", err, readBoom)
	}
}

func TestFormatWait(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{500 * time.Millisecond, "1s"},
		{15 * time.Second, "15s"},
		{29 * time.Second, "29s"},
		{59 * time.Second, "59s"},
		{2 * time.Minute, "2m0s"},
	}
	for _, tc := range cases {
		if got := formatWait(tc.d); got != tc.want {
			t.Errorf("formatWait(%v) = %q, want %q", tc.d, got, tc.want)
		}
	}
}

func TestFriendlyErrorSanitizesAndExplains(t *testing.T) {
	cases := []struct {
		name      string
		err       error
		wantSub   string
		forbidSub string
	}{
		{
			name:    "oauth invalid_client",
			err:     &spotifyOAuthError{Status: 400, Code: "invalid_client"},
			wantSub: "SPOTIFY_CLIENT_ID",
		},
		{
			name:    "oauth invalid_grant",
			err:     &spotifyOAuthError{Status: 400, Code: "invalid_grant"},
			wantSub: "sign in with Spotify again",
		},
		{
			name:    "api 403 dev mode",
			err:     &spotifyAPIError{Status: 403, Method: "GET", Path: "me/player"},
			wantSub: "User Management",
		},
		{
			name:    "api 429 cooldown",
			err:     &spotifyAPIError{Status: 429, Wait: 25 * time.Second},
			wantSub: "25s",
		},
		{
			name:    "soloist offline",
			err:     errSoloistDown,
			wantSub: "soloist container",
		},
		{
			name:      "internal network detail hidden",
			err:       &net.OpError{Op: "dial", Net: "tcp", Addr: &net.TCPAddr{IP: net.IPv4(10, 99, 0, 1), Port: 443}, Err: errors.New("i/o timeout")},
			wantSub:   "internet connection",
			forbidSub: "10.99.0.1",
		},
		{
			name:      "player refusal keeps Spotify's reason",
			err:       &spotifyAPIError{Status: 403, Method: "PUT", Path: "me/player/play", Message: "Player command failed: Restriction violated"},
			wantSub:   "Restriction violated",
			forbidSub: "User Management",
		},
		{
			name:      "unknown error points to the log",
			err:       errors.New("soloist: play failed: secret-detail"),
			wantSub:   "server log",
			forbidSub: "secret-detail",
		},
	}
	for _, tc := range cases {
		got := friendlyError(tc.err)
		if !strings.Contains(got, tc.wantSub) {
			t.Errorf("%s: friendlyError() = %q, want substring %q", tc.name, got, tc.wantSub)
		}
		if tc.forbidSub != "" && strings.Contains(got, tc.forbidSub) {
			t.Errorf("%s: friendlyError() leaked %q in %q", tc.name, tc.forbidSub, got)
		}
	}
}

// Spotify can return null entries in the playlist list; they must not show up
// as nameless playlists, whose empty URI the dashboard reads as Liked Songs.
func TestPlaylistsSkipsNullEntries(t *testing.T) {
	a, _ := newTestAPI(t, roundTripFunc(func(r *http.Request) (*http.Response, error) {
		rec := httptest.NewRecorder()
		fmt.Fprint(rec, `{"items":[null,{"uri":"spotify:playlist:abc","name":"Mix"},null],"next":null}`)
		return rec.Result(), nil
	}))
	got, err := a.Playlists(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].URI != "spotify:playlist:abc" {
		t.Fatalf("Playlists() = %+v, want only spotify:playlist:abc", got)
	}
}
