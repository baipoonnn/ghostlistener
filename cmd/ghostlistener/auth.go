package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	sessionCookie     = "gl_session"
	oauthCookie       = "gl_oauth"
	secureOAuthCookie = "__Host-gl_oauth"
	oauthTTL          = 10 * time.Minute
	sessionTTL        = 30 * 24 * time.Hour

	maxPendingOAuth  = 256
	authRateBurst    = 10
	authRateInterval = 6 * time.Second
	maxRateLimitIPs  = 1024
)

type pendingOAuth struct {
	verifier  string
	expiresAt time.Time
}

type ipBucket struct {
	tokens   float64
	lastSeen time.Time
}

type Auth struct {
	cfg   Config
	store *Store
	api   *API
	now   func() time.Time // defaults to time.Now; overridden in tests

	mu      sync.Mutex
	pending map[string]pendingOAuth
	buckets map[string]*ipBucket
}

func (a *Auth) currentTime() time.Time {
	if a.now != nil {
		return a.now()
	}
	return time.Now()
}

func randomString(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func (a *Auth) secure() bool {
	return strings.HasPrefix(strings.ToLower(a.cfg.BaseURL), "https://")
}

func (a *Auth) setCookie(w http.ResponseWriter, name, value string, ttl time.Duration) {
	a.setCookiePath(w, name, value, "/", ttl)
}

func (a *Auth) setCookiePath(w http.ResponseWriter, name, value, path string, ttl time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: path, MaxAge: int(ttl.Seconds()),
		HttpOnly: true, Secure: a.secure(), SameSite: http.SameSiteLaxMode,
	})
}

// oauthCookieMeta returns the cookie name and path for the OAuth state cookie.
// RFC 6265bis requires Path="/" for __Host- cookies, so secure deployments use
// __Host-gl_oauth on "/" (the PKCE verifier is kept server-side, never in the
// cookie), while plain HTTP scopes gl_oauth to "/callback".
func (a *Auth) oauthCookieMeta() (name, path string) {
	if a.secure() {
		return secureOAuthCookie, "/"
	}
	return oauthCookie, "/callback"
}

func (a *Auth) storeOAuth(state, verifier string) {
	now := a.currentTime()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.pending == nil {
		a.pending = make(map[string]pendingOAuth)
	}
	for k, v := range a.pending {
		if !now.Before(v.expiresAt) {
			delete(a.pending, k)
		}
	}
	for len(a.pending) >= maxPendingOAuth {
		var oldestKey string
		var oldestExp time.Time
		for k, v := range a.pending {
			if oldestKey == "" || v.expiresAt.Before(oldestExp) {
				oldestKey, oldestExp = k, v.expiresAt
			}
		}
		delete(a.pending, oldestKey)
	}
	a.pending[state] = pendingOAuth{verifier: verifier, expiresAt: now.Add(oauthTTL)}
}

func (a *Auth) consumeOAuth(state string) (string, bool) {
	if state == "" {
		return "", false
	}
	now := a.currentTime()
	a.mu.Lock()
	defer a.mu.Unlock()
	p, ok := a.pending[state]
	if !ok {
		return "", false
	}
	delete(a.pending, state)
	if !now.Before(p.expiresAt) || p.verifier == "" {
		return "", false
	}
	return p.verifier, true
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}

func (a *Auth) allowAuthRequest(ip string) (bool, time.Duration) {
	now := a.currentTime()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.buckets == nil {
		a.buckets = make(map[string]*ipBucket)
	}
	b, ok := a.buckets[ip]
	if !ok {
		if len(a.buckets) >= maxRateLimitIPs {
			idleCutoff := now.Add(-10 * time.Minute)
			for k, v := range a.buckets {
				if v.lastSeen.Before(idleCutoff) {
					delete(a.buckets, k)
				}
			}
			for len(a.buckets) >= maxRateLimitIPs {
				var oldestKey string
				var oldestSeen time.Time
				for k, v := range a.buckets {
					if oldestKey == "" || v.lastSeen.Before(oldestSeen) {
						oldestKey, oldestSeen = k, v.lastSeen
					}
				}
				delete(a.buckets, oldestKey)
			}
		}
		b = &ipBucket{tokens: authRateBurst, lastSeen: now}
		a.buckets[ip] = b
	} else {
		if elapsed := now.Sub(b.lastSeen); elapsed > 0 {
			b.tokens = min(float64(authRateBurst), b.tokens+elapsed.Seconds()/authRateInterval.Seconds())
		}
		b.lastSeen = now
	}
	if b.tokens < 1 {
		wait := time.Duration((1 - b.tokens) * float64(authRateInterval))
		if wait < time.Second {
			wait = time.Second
		}
		return false, wait
	}
	b.tokens--
	return true, 0
}

// limit applies per-IP rate limiting to public OAuth endpoints.
func (a *Auth) limit(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if ok, wait := a.allowAuthRequest(clientIP(r)); !ok {
			w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())))
			http.Error(w, "Too many sign-in attempts. Please wait a moment and try again.", http.StatusTooManyRequests)
			return
		}
		next(w, r)
	}
}

// login starts Spotify's Authorization Code flow with PKCE.
func (a *Auth) login(w http.ResponseWriter, r *http.Request) {
	state, verifier := randomString(16), randomString(48)
	sum := sha256.Sum256([]byte(verifier))
	a.storeOAuth(state, verifier)
	cookieName, cookiePath := a.oauthCookieMeta()
	a.setCookiePath(w, cookieName, state, cookiePath, oauthTTL)
	q := url.Values{
		"client_id": {a.cfg.ClientID}, "response_type": {"code"}, "redirect_uri": {a.cfg.RedirectURI()},
		"scope": {scopes}, "state": {state},
		"code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])},
	}
	http.Redirect(w, r, authorize+"?"+q.Encode(), http.StatusFound)
}

func (a *Auth) callback(w http.ResponseWriter, r *http.Request) {
	cookieName, cookiePath := a.oauthCookieMeta()
	c, err := r.Cookie(cookieName)
	a.setCookiePath(w, cookieName, "", cookiePath, -time.Second)
	cookieState := valueOf(c, err)
	queryState := r.URL.Query().Get("state")
	if cookieState == "" || queryState == "" || subtle.ConstantTimeCompare([]byte(cookieState), []byte(queryState)) != 1 {
		http.Error(w, "Sign-in expired or was started elsewhere. Try again from the start page.", http.StatusBadRequest)
		return
	}
	verifier, ok := a.consumeOAuth(queryState)
	if !ok {
		http.Error(w, "Sign-in expired or was started elsewhere. Try again from the start page.", http.StatusBadRequest)
		return
	}
	if e := r.URL.Query().Get("error"); e != "" {
		http.Error(w, "Spotify sign-in was cancelled: "+e, http.StatusBadRequest)
		return
	}
	code := r.URL.Query().Get("code")
	if code == "" {
		http.Error(w, "Spotify sign-in did not include an authorization code.", http.StatusBadRequest)
		return
	}
	tok, err := a.api.exchangeCode(r.Context(), code, verifier)
	if err != nil {
		slog.Error("token exchange failed", "err", err)
		http.Error(w, "Spotify sign-in failed. Check that the redirect URI in your Spotify app is "+a.cfg.RedirectURI(), http.StatusBadGateway)
		return
	}
	me, err := meWithToken(r.Context(), a.api.http, tok.Access)
	if err != nil {
		slog.Error("reading Spotify profile failed", "err", err)
		http.Error(w, "Could not read your Spotify profile.", http.StatusBadGateway)
		return
	}
	if !slices.Contains(a.cfg.AllowedUsers, me.ID) {
		slog.Warn("sign-in refused: not on allowlist", "user", me.ID)
		http.Error(w, fmt.Sprintf("Spotify user %q is not allowed here. Add it to GHOST_ALLOWED_USERS.", me.ID), http.StatusForbidden)
		return
	}
	// One linked account; the first allowed user to sign in owns
	// playback and is the only one let in. If the previously linked user was
	// removed from GHOST_ALLOWED_USERS, let an allowed user take over.
	if cur := a.store.Get().UserID; cur != "" && cur != me.ID && slices.Contains(a.cfg.AllowedUsers, cur) {
		slog.Warn("sign-in refused: another account is linked", "user", me.ID)
		http.Error(w, "This ghostlistener is linked to another Spotify account.", http.StatusForbidden)
		return
	}
	linkedOther := false
	err = a.store.Update(func(s *State) {
		if linkedOther = s.UserID != "" && s.UserID != me.ID && slices.Contains(a.cfg.AllowedUsers, s.UserID); !linkedOther {
			s.UserID, s.Token = me.ID, tok
		}
	})
	if err != nil {
		http.Error(w, "Could not save your sign-in.", http.StatusInternalServerError)
		return
	}
	if linkedOther {
		slog.Warn("sign-in refused: another account is linked", "user", me.ID)
		http.Error(w, "This ghostlistener is linked to another Spotify account.", http.StatusForbidden)
		return
	}
	slog.Info("signed in", "user", me.ID)
	a.setCookie(w, sessionCookie, a.sign(me.ID, time.Now().Add(sessionTTL)), sessionTTL)
	http.Redirect(w, r, "/", http.StatusFound)
}

// logout ends every session by replacing the key that signs them. With one
// linked account that is the same as ending this one.
func (a *Auth) logout(w http.ResponseWriter, r *http.Request) {
	if a.user(r) == "" {
		http.Error(w, "sign in first", http.StatusUnauthorized)
		return
	}
	err := a.store.Update(func(s *State) {
		s.SessionKey = make([]byte, 32)
		rand.Read(s.SessionKey)
	})
	if err != nil {
		http.Error(w, "Could not end the session.", http.StatusInternalServerError)
		return
	}
	a.setCookie(w, sessionCookie, "", -time.Second)
	w.WriteHeader(http.StatusNoContent)
}

func valueOf(c *http.Cookie, err error) string {
	if err != nil {
		return ""
	}
	return c.Value
}

// sign makes "base64url(user).expiry.mac", where mac is an HMAC of the rest.
func (a *Auth) sign(user string, exp time.Time) string {
	encoded := base64.RawURLEncoding.EncodeToString([]byte(user))
	payload := encoded + "." + strconv.FormatInt(exp.Unix(), 10)
	mac := hmac.New(sha256.New, a.store.Get().SessionKey)
	mac.Write([]byte(payload))
	return payload + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// user returns the signed-in Spotify user ID, or "" if there is no valid session.
func (a *Auth) user(r *http.Request) string {
	c, err := r.Cookie(sessionCookie)
	v := valueOf(c, err)
	i := strings.LastIndex(v, ".")
	if i < 0 {
		return ""
	}
	payload := v[:i]
	encodedUser, expStr, ok := strings.Cut(payload, ".")
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if !ok || err != nil || a.currentTime().Unix() > exp {
		return ""
	}
	rawUser, err := base64.RawURLEncoding.DecodeString(encodedUser)
	if err != nil || len(rawUser) == 0 {
		return ""
	}
	user := string(rawUser)
	if !hmac.Equal([]byte(a.sign(user, time.Unix(exp, 0))), []byte(v)) {
		return ""
	}
	if !slices.Contains(a.cfg.AllowedUsers, user) { // removed from the allowlist since
		return ""
	}
	if linked := a.store.Get().UserID; linked != "" && linked != user {
		return ""
	}
	return user
}

// require rejects requests without a valid session.
func (a *Auth) require(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if a.user(r) == "" {
			http.Error(w, "sign in first", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func meWithToken(ctx context.Context, c *http.Client, access string) (Me, error) {
	var m Me
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, apiBase+"me", nil)
	req.Header.Set("Authorization", "Bearer "+access)
	resp, err := c.Do(req)
	if err != nil {
		return m, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return m, fmt.Errorf("GET /me: %s", resp.Status)
	}
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		return m, err
	}
	if m.ID == "" {
		return m, fmt.Errorf("GET /me: no user id")
	}
	return m, nil
}
