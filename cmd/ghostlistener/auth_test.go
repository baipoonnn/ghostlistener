package main

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestSession(t *testing.T) {
	store, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := &Auth{cfg: Config{AllowedUsers: []string{"alice", "alice.smith", "a.b.c"}}, store: store}
	check := func(name, cookie, want string) {
		t.Helper()
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("Cookie", sessionCookie+"="+cookie)
		if got := a.user(r); got != want {
			t.Fatalf("%s: got user %q, want %q", name, got, want)
		}
	}
	good := a.sign("alice", time.Now().Add(time.Hour))
	check("valid", good, "alice")
	check("dotted user", a.sign("alice.smith", time.Now().Add(time.Hour)), "alice.smith")
	check("multi-dot user", a.sign("a.b.c", time.Now().Add(time.Hour)), "a.b.c")
	check("tampered user", base64.RawURLEncoding.EncodeToString([]byte("mallory"))+good[strings.Index(good, "."):], "")
	check("tampered mac", good[:len(good)-2]+"xx", "")
	check("expired", a.sign("alice", time.Now().Add(-time.Minute)), "")
	check("not on allowlist", a.sign("bob", time.Now().Add(time.Hour)), "")
	check("garbage", "nonsense", "")
}

// Until state is kept per user, only the linked account may use the dashboard,
// and logging out ends every session.
func TestSessionLinkedAccountAndLogout(t *testing.T) {
	store, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := &Auth{cfg: Config{AllowedUsers: []string{"alice", "bob"}}, store: store}
	store.Update(func(s *State) { s.UserID = "alice" })
	req := func(cookie string) *http.Request {
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("Cookie", sessionCookie+"="+cookie)
		return r
	}
	alice := a.sign("alice", time.Now().Add(time.Hour))
	if got := a.user(req(a.sign("bob", time.Now().Add(time.Hour)))); got != "" {
		t.Errorf("bob got in as %q while alice is linked", got)
	}
	if got := a.user(req(alice)); got != "alice" {
		t.Fatalf("alice: got %q", got)
	}
	// Unauthenticated logout must not rotate SessionKey or invalidate sessions.
	revBefore, _ := store.Revs()
	unauthRec := httptest.NewRecorder()
	a.logout(unauthRec, httptest.NewRequest("POST", "/logout", nil))
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated logout: got %d, want 401", unauthRec.Code)
	}
	if revAfter, _ := store.Revs(); revAfter != revBefore {
		t.Fatalf("unauthenticated logout mutated state: rev %d -> %d", revBefore, revAfter)
	}
	if got := a.user(req(alice)); got != "alice" {
		t.Fatalf("alice's cookie broke after unauthenticated logout: %q", got)
	}

	// Authenticated logout rotates SessionKey and invalidates existing cookies.
	logoutReq := httptest.NewRequest("POST", "/logout", nil)
	logoutReq.Header.Set("Cookie", sessionCookie+"="+alice)
	logoutRec := httptest.NewRecorder()
	a.logout(logoutRec, logoutReq)
	if logoutRec.Code != http.StatusNoContent {
		t.Fatalf("authenticated logout: got %d, want 204", logoutRec.Code)
	}
	if got := a.user(req(alice)); got != "" {
		t.Errorf("alice's old cookie still works after logout: %q", got)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestOAuthHardening(t *testing.T) {
	store, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	tokenCalls := 0
	api := newAPI(Config{ClientID: "cid", BaseURL: "http://127.0.0.1:8080"}, store)
	api.http = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		tokenCalls++
		return nil, fmt.Errorf("unexpected outbound request to %s", r.URL)
	})}

	// Plain HTTP uses gl_oauth scoped to /callback.
	a := &Auth{cfg: Config{ClientID: "cid", BaseURL: "http://127.0.0.1:8080", AllowedUsers: []string{"alice"}}, store: store, api: api, now: func() time.Time { return now }}
	rec := httptest.NewRecorder()
	a.login(rec, httptest.NewRequest("GET", "/login", nil))
	if rec.Code != http.StatusFound {
		t.Fatalf("login status: got %d, want 302", rec.Code)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("expected 1 cookie, got %d", len(cookies))
	}
	oc := cookies[0]
	if oc.Name != oauthCookie || oc.Path != "/callback" || oc.Secure {
		t.Fatalf("http oauth cookie = %+v", oc)
	}
	if strings.Contains(oc.Value, ".") {
		t.Fatalf("oauth cookie should not embed verifier: %q", oc.Value)
	}
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	state := loc.Query().Get("state")
	if state == "" || state != oc.Value {
		t.Fatalf("state mismatch: query=%q cookie=%q", state, oc.Value)
	}

	// Empty state / forged cookie must not trigger token exchange.
	for _, tc := range []struct {
		name, path, cookie string
	}{
		{"empty dot", "/callback", oauthCookie + "=."},
		{"forged state", "/callback?state=forged&code=abc", oauthCookie + "=forged"},
		{"empty code", "/callback?state=" + state, oauthCookie + "=" + state},
	} {
		r := httptest.NewRequest("GET", tc.path, nil)
		r.Header.Set("Cookie", tc.cookie)
		w := httptest.NewRecorder()
		a.callback(w, r)
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s: got %d, want 400", tc.name, w.Code)
		}
	}
	if tokenCalls != 0 {
		t.Fatalf("invalid callbacks triggered %d outbound token calls", tokenCalls)
	}

	// Replaying the consumed state fails even with a code.
	replayReq := httptest.NewRequest("GET", "/callback?state="+state+"&code=abc", nil)
	replayReq.Header.Set("Cookie", oauthCookie+"="+state)
	replayRec := httptest.NewRecorder()
	a.callback(replayRec, replayReq)
	if replayRec.Code != http.StatusBadRequest {
		t.Fatalf("replayed state: got %d, want 400", replayRec.Code)
	}
	if tokenCalls != 0 {
		t.Fatalf("replayed state triggered %d outbound token calls", tokenCalls)
	}

	// Expired state is rejected.
	expRec := httptest.NewRecorder()
	a.login(expRec, httptest.NewRequest("GET", "/login", nil))
	expCookie := expRec.Result().Cookies()[0]
	now = now.Add(oauthTTL + time.Second)
	expCb := httptest.NewRequest("GET", "/callback?state="+expCookie.Value+"&code=abc", nil)
	expCb.Header.Set("Cookie", oauthCookie+"="+expCookie.Value)
	expCbRec := httptest.NewRecorder()
	a.callback(expCbRec, expCb)
	if expCbRec.Code != http.StatusBadRequest || tokenCalls != 0 {
		t.Fatalf("expired state: code=%d tokenCalls=%d", expCbRec.Code, tokenCalls)
	}

	// HTTPS uses __Host-gl_oauth with Secure=true and Path="/".
	aHTTPS := &Auth{cfg: Config{ClientID: "cid", BaseURL: "https://ghost.example.com", AllowedUsers: []string{"alice"}}, store: store, api: api, now: func() time.Time { return now }}
	secRec := httptest.NewRecorder()
	aHTTPS.login(secRec, httptest.NewRequest("GET", "/login", nil))
	secCookie := secRec.Result().Cookies()[0]
	if secCookie.Name != secureOAuthCookie || !secCookie.Secure || secCookie.Path != "/" {
		t.Fatalf("https oauth cookie = %+v", secCookie)
	}

	// Pending state map stays bounded under repeated /login calls.
	for i := 0; i < maxPendingOAuth+25; i++ {
		w := httptest.NewRecorder()
		a.login(w, httptest.NewRequest("GET", "/login", nil))
	}
	if len(a.pending) > maxPendingOAuth {
		t.Fatalf("pending map grew to %d, max %d", len(a.pending), maxPendingOAuth)
	}
}

func TestOAuthRateLimit(t *testing.T) {
	store, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	a := &Auth{
		cfg:   Config{ClientID: "cid", BaseURL: "http://127.0.0.1:8080", AllowedUsers: []string{"alice"}},
		store: store,
		api:   newAPI(Config{ClientID: "cid", BaseURL: "http://127.0.0.1:8080"}, store),
		now:   func() time.Time { return now },
	}
	h := a.limit(a.login)
	for i := 0; i < authRateBurst; i++ {
		req := httptest.NewRequest("GET", "/login", nil)
		req.RemoteAddr = "203.0.113.10:5555"
		rec := httptest.NewRecorder()
		h(rec, req)
		if rec.Code != http.StatusFound {
			t.Fatalf("req %d: got %d, want 302", i, rec.Code)
		}
	}
	blocked := httptest.NewRequest("GET", "/login", nil)
	blocked.RemoteAddr = "203.0.113.10:5556"
	blockedRec := httptest.NewRecorder()
	h(blockedRec, blocked)
	if blockedRec.Code != http.StatusTooManyRequests || blockedRec.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 429 with Retry-After, got %d retry=%q", blockedRec.Code, blockedRec.Header().Get("Retry-After"))
	}

	// Different IP is still allowed.
	other := httptest.NewRequest("GET", "/login", nil)
	other.RemoteAddr = "203.0.113.11:5555"
	otherRec := httptest.NewRecorder()
	h(otherRec, other)
	if otherRec.Code != http.StatusFound {
		t.Fatalf("other IP: got %d, want 302", otherRec.Code)
	}

	// After interval passes, original IP is allowed again.
	now = now.Add(authRateInterval)
	refilledRec := httptest.NewRecorder()
	h(refilledRec, blocked)
	if refilledRec.Code != http.StatusFound {
		t.Fatalf("after refill: got %d, want 302", refilledRec.Code)
	}
}

func TestAuthSecureCaseInsensitive(t *testing.T) {
	for _, tc := range []struct {
		baseURL string
		want    bool
	}{
		{"https://ghost.example.com", true},
		{"HTTPS://ghost.example.com", true},
		{"HtTpS://ghost.example.com", true},
		{"http://127.0.0.1:8080", false},
		{"HTTP://127.0.0.1:8080", false},
	} {
		a := &Auth{cfg: Config{BaseURL: tc.baseURL}}
		if got := a.secure(); got != tc.want {
			t.Errorf("secure(%q) = %v, want %v", tc.baseURL, got, tc.want)
		}
	}
}

func TestCallbackRelinkAndLinkedOtherNoWrite(t *testing.T) {
	store, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Update(func(s *State) {
		s.UserID = "alice"
		s.Token = Token{Access: "old-a", Refresh: "old-r"}
	}); err != nil {
		t.Fatal(err)
	}
	stubTransport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		var body string
		switch r.URL.String() {
		case tokenURL:
			body = `{"access_token":"bob-access","refresh_token":"bob-refresh","expires_in":3600}`
		case apiBase + "me":
			body = `{"id":"bob","display_name":"Bob"}`
		default:
			return nil, fmt.Errorf("unexpected url %s", r.URL)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
		}, nil
	})

	runCallback := func(a *Auth) *httptest.ResponseRecorder {
		loginRec := httptest.NewRecorder()
		a.login(loginRec, httptest.NewRequest("GET", "/login", nil))
		c := loginRec.Result().Cookies()[0]
		cbReq := httptest.NewRequest("GET", "/callback?state="+c.Value+"&code=authcode", nil)
		cbReq.Header.Set("Cookie", c.Name+"="+c.Value)
		cbRec := httptest.NewRecorder()
		a.callback(cbRec, cbReq)
		return cbRec
	}

	// Case 1: alice is still allowed -> bob gets 403 and store.Update is NOT called.
	cfgBoth := Config{ClientID: "cid", BaseURL: "http://127.0.0.1:8080", AllowedUsers: []string{"alice", "bob"}}
	apiBoth := newAPI(cfgBoth, store)
	apiBoth.http = &http.Client{Transport: stubTransport}
	aBoth := &Auth{cfg: cfgBoth, store: store, api: apiBoth}
	revBefore, _ := store.Revs()
	rec := runCallback(aBoth)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("bob while alice allowed: got %d, want 403", rec.Code)
	}
	if revAfter, _ := store.Revs(); revAfter != revBefore {
		t.Fatalf("linkedOther rejection called store.Update: rev %d -> %d", revBefore, revAfter)
	}
	if got := store.Get().UserID; got != "alice" {
		t.Fatalf("stored UserID changed to %q", got)
	}

	// Case 2: alice removed from AllowedUsers -> bob is still refused; her data stays hers.
	cfgBob := Config{ClientID: "cid", BaseURL: "http://127.0.0.1:8080", AllowedUsers: []string{"bob"}}
	apiBob := newAPI(cfgBob, store)
	apiBob.http = &http.Client{Transport: stubTransport}
	aBob := &Auth{cfg: cfgBob, store: store, api: apiBob}
	rec = runCallback(aBob)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("bob after alice removed: got %d, want 403 (%s)", rec.Code, rec.Body.String())
	}
	if st := store.Get(); st.UserID != "alice" || st.Token.Refresh != "old-r" {
		t.Fatalf("takeover changed state: user=%q refresh=%q", st.UserID, st.Token.Refresh)
	}
}

func TestCallbackActionableErrorPages(t *testing.T) {
	store, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{ClientID: "cid", BaseURL: "https://ghost.example.com", AllowedUsers: []string{"alice"}}

	startLogin := func(a *Auth) *http.Cookie {
		w := httptest.NewRecorder()
		a.login(w, httptest.NewRequest("GET", "/login", nil))
		return w.Result().Cookies()[0]
	}

	// 1. Missing OAuth cookie explains GHOST_BASE_URL and sets CSP.
	aMissing := &Auth{cfg: cfg, store: store, api: newAPI(cfg, store)}
	rec := httptest.NewRecorder()
	aMissing.callback(rec, httptest.NewRequest("GET", "/callback?state=abc&code=123", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing cookie status = %d, want 400", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("missing cookie Content-Type = %q, want text/html", ct)
	}
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'none'") {
		t.Fatalf("missing cookie CSP = %q", csp)
	}
	if !strings.Contains(rec.Body.String(), "https://ghost.example.com") {
		t.Fatalf("missing cookie page did not show GHOST_BASE_URL")
	}

	// 2. Token exchange invalid_client points to SPOTIFY_CLIENT_ID.
	apiInvalidClient := newAPI(cfg, store)
	apiInvalidClient.http = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusBadRequest,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"error":"invalid_client","error_description":"Invalid client"}`)),
		}, nil
	})}
	aClient := &Auth{cfg: cfg, store: store, api: apiInvalidClient}
	c := startLogin(aClient)
	req := httptest.NewRequest("GET", "/callback?state="+c.Value+"&code=abc", nil)
	req.Header.Set("Cookie", c.Name+"="+c.Value)
	rec = httptest.NewRecorder()
	aClient.callback(rec, req)
	if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "SPOTIFY_CLIENT_ID") {
		t.Fatalf("invalid_client: code=%d body=%q", rec.Code, rec.Body.String())
	}

	// 3. GET /me 403 explains Development Mode User Management.
	apiDevMode := newAPI(cfg, store)
	apiDevMode.http = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() == tokenURL {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": {"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"access_token":"a","refresh_token":"r","expires_in":3600}`)),
			}, nil
		}
		return &http.Response{
			StatusCode: http.StatusForbidden,
			Body:       io.NopCloser(strings.NewReader(`User not registered in the Developer Dashboard`)),
		}, nil
	})}
	aDev := &Auth{cfg: cfg, store: store, api: apiDevMode}
	c = startLogin(aDev)
	req = httptest.NewRequest("GET", "/callback?state="+c.Value+"&code=abc", nil)
	req.Header.Set("Cookie", c.Name+"="+c.Value)
	rec = httptest.NewRecorder()
	aDev.callback(rec, req)
	if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "User Management") {
		t.Fatalf("dev mode 403: code=%d body=%q", rec.Code, rec.Body.String())
	}

	// 4. Not on allowlist escapes user ID and shows GHOST_ALLOWED_USERS.
	apiWrongUser := newAPI(cfg, store)
	apiWrongUser.http = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body := `{"id":"<bob>","display_name":"Bob"}`
		if r.URL.String() == tokenURL {
			body = `{"access_token":"a","refresh_token":"r","expires_in":3600}`
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
		}, nil
	})}
	aUser := &Auth{cfg: cfg, store: store, api: apiWrongUser}
	c = startLogin(aUser)
	req = httptest.NewRequest("GET", "/callback?state="+c.Value+"&code=abc", nil)
	req.Header.Set("Cookie", c.Name+"="+c.Value)
	rec = httptest.NewRecorder()
	aUser.callback(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "&lt;bob&gt;") || !strings.Contains(rec.Body.String(), "GHOST_ALLOWED_USERS") {
		t.Fatalf("not allowed: code=%d body=%q", rec.Code, rec.Body.String())
	}
}
