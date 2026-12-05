package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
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

func TestSecurityHeadersMiddleware(t *testing.T) {
	store, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mkHandler := func(baseURL string) (http.Handler, *Auth) {
		cfg := Config{ClientID: "x", BaseURL: baseURL, AllowedUsers: []string{"me"}}
		api := newAPI(cfg, store)
		auth := &Auth{cfg: cfg, store: store, api: api}
		return routes(auth, &apiHandlers{store: store, api: api}), auth
	}

	// HTTP: no HSTS, nosniff + Referrer-Policy everywhere, no-store on auth routes.
	hHTTP, _ := mkHandler("http://127.0.0.1:8080")
	for _, tc := range []struct {
		method, path string
		wantRef      string
		wantNoStore  bool
	}{
		{"GET", "/api/status", "same-origin", false},
		{"GET", "/healthz", "same-origin", false},
		{"GET", "/login", "same-origin", true},
		{"GET", "/callback", "no-referrer", true},
		{"POST", "/logout", "same-origin", true},
	} {
		rec := httptest.NewRecorder()
		hHTTP.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("%s %s: X-Content-Type-Options = %q, want nosniff", tc.method, tc.path, got)
		}
		if got := rec.Header().Get("Referrer-Policy"); got != tc.wantRef {
			t.Errorf("%s %s: Referrer-Policy = %q, want %q", tc.method, tc.path, got, tc.wantRef)
		}
		if got := rec.Header().Get("Strict-Transport-Security"); got != "" {
			t.Errorf("%s %s: unexpected HSTS on HTTP: %q", tc.method, tc.path, got)
		}
		if tc.wantNoStore && rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s %s: Cache-Control = %q, want no-store", tc.method, tc.path, rec.Header().Get("Cache-Control"))
		}
	}

	// HTTPS: emits Strict-Transport-Security.
	hHTTPS, _ := mkHandler("https://ghost.example.com")
	rec := httptest.NewRecorder()
	hHTTPS.ServeHTTP(rec, httptest.NewRequest("GET", "/healthz", nil))
	if got := rec.Header().Get("Strict-Transport-Security"); !strings.Contains(got, "max-age=") {
		t.Errorf("HTTPS HSTS = %q, want max-age=...", got)
	}
}

func TestControllerTickSkipsRemovedAllowedUser(t *testing.T) {
	store, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Update(func(s *State) {
		s.UserID = "alice"
		s.Token = Token{Access: "a", Refresh: "r", Expiry: time.Now().Add(time.Hour)}
	}); err != nil {
		t.Fatal(err)
	}
	cfg := Config{ClientID: "cid", BaseURL: "http://127.0.0.1:8080", AllowedUsers: []string{"bob"}, Poll: 10 * time.Second}
	api := newAPI(cfg, store)
	apiCalls := 0
	api.http = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		apiCalls++
		return nil, fmt.Errorf("unexpected Spotify call: %s", r.URL)
	})}
	ctl := &controller{cfg: cfg, store: store, api: api, sol: newSoloist("ws://127.0.0.1:3679")}
	ctl.tick(context.Background())

	if apiCalls != 0 {
		t.Fatalf("tick made %d Spotify API calls for removed user", apiCalls)
	}
	if st := ctl.Status(); st.Mode != ModeNotLinked || st.AccountID != "" {
		t.Fatalf("status = (mode=%q, account=%q), want (%q, %q)", st.Mode, st.AccountID, ModeNotLinked, "")
	}
}

func TestAdvanceMixGuardsSameTrackPromotion(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	src := Source{URI: "spotify:playlist:p1", Name: "P1"}
	st := State{
		UserID:   "alice",
		Settings: Settings{Enabled: true, Mode: "pool", Pool: []Source{src}},
	}
	ctl := &controller{
		cfg:     Config{Poll: 10 * time.Second},
		sol:     newSoloist("ws://127.0.0.1:3679"),
		started: true,
		turn:    turn{Src: src, Pool: true, Track: "spotify:track:only"},
		upNext:  &turn{Src: src, Pool: true, Track: "spotify:track:only"},
	}

	// Tick 1 (first play at 10s): must NOT promote upNext yet.
	s := Status{Ours: SoloistState{Status: "playing", TrackURI: "spotify:track:only", PositionMS: 10_000}}
	ctl.advanceMix(context.Background(), st, &s, now)
	if ctl.upNext == nil || ctl.turn.Songs != 1 {
		t.Fatalf("tick 1: prematurely promoted upNext=%v songs=%d", ctl.upNext, ctl.turn.Songs)
	}

	// Tick 2 (same play advancing to 30s): still must NOT promote.
	s.Ours.PositionMS = 30_000
	ctl.advanceMix(context.Background(), st, &s, now)
	if ctl.upNext == nil || ctl.turn.Songs != 1 {
		t.Fatalf("tick 2: prematurely promoted upNext=%v songs=%d", ctl.upNext, ctl.turn.Songs)
	}

	// Tick 3 (position jumps back to 2s -> queued copy actually started): promotes upNext.
	s.Ours.PositionMS = 2_000
	ctl.advanceMix(context.Background(), st, &s, now)
	if ctl.upNext != nil {
		t.Fatalf("tick 3: expected upNext to be promoted (queueNext runs and clears upNext without music)")
	}
	if ctl.turn.Songs != 1 || ctl.turn.lastPos != 2_000 {
		t.Fatalf("tick 3: turn not reset for promoted track: %+v", ctl.turn)
	}
}

func TestControllerClearsTurnOffAFKAndSkipsWrongMixForMixedPool(t *testing.T) {
	store, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Update(func(s *State) {
		s.UserID = "alice"
		s.Token = Token{Access: "a", Refresh: "r", Expiry: time.Now().Add(time.Hour)}
		s.Settings = Settings{Enabled: false, GraceMinutes: 5}
	}); err != nil {
		t.Fatal(err)
	}
	cfg := Config{ClientID: "cid", BaseURL: "http://127.0.0.1:8080", AllowedUsers: []string{"alice"}, Poll: 10 * time.Second}
	api := newAPI(cfg, store)
	api.http = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusNoContent, Body: http.NoBody}, nil
	})}
	sol := newSoloist("ws://127.0.0.1:3679")
	sol.mu.Lock()
	sol.state = SoloistState{Connected: true, LoggedIn: true}
	sol.mu.Unlock()

	src := Source{URI: "spotify:playlist:p1", Name: "P1"}
	ctl := &controller{
		cfg:     cfg,
		store:   store,
		api:     api,
		sol:     sol,
		started: true,
		turn:    turn{Src: src, Pool: true, Track: "spotify:track:t1", Songs: 1},
		upNext:  &turn{Src: src, Pool: true, Track: "spotify:track:t2"},
	}
	ctl.tick(context.Background())
	if st := ctl.Status(); st.Mode != ModeOff || st.Turn != nil {
		t.Fatalf("off-AFK status = (mode=%q, turn=%+v), want (%q, nil)", st.Mode, st.Turn, ModeOff)
	}
	if ctl.started || ctl.upNext != nil {
		t.Fatalf("off-AFK did not clear controller state: started=%v upNext=%v", ctl.started, ctl.upNext)
	}

	// Mixed-pool advance must skip wrongMix shuffle-retry (which would restart the song).
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	st := State{
		UserID:   "alice",
		Settings: Settings{Enabled: true, Mode: "pool", Pool: []Source{src}},
	}
	ctl2 := &controller{
		cfg:      cfg,
		sol:      newSoloist("ws://127.0.0.1:3679"), // disconnected; c.start would fail & set s.LastError
		started:  true,
		fixedMix: true,
		turn:     turn{Src: src, Pool: true, Track: "spotify:track:t1"},
		upNext:   &turn{Src: src, Pool: true, Track: "spotify:track:t2"},
	}
	s := Status{Ours: SoloistState{
		Status:     "playing",
		TrackURI:   "spotify:track:t1",
		PositionMS: 10_000,
		Shuffle:    false, // differs from mix(set)==true
		Repeat:     "context",
	}}
	ctl2.advance(context.Background(), st, &s, now)
	if s.LastError != "" {
		t.Fatalf("mixed-pool advance unexpectedly ran shuffle restart: err=%q", s.LastError)
	}
	if ctl2.fixedMix {
		t.Fatal("expected fixedMix to be cleared in mixed-pool mode")
	}
	if ctl2.turn.Songs != 1 {
		t.Fatalf("expected advanceMix to still count current song, got songs=%d", ctl2.turn.Songs)
	}
}
