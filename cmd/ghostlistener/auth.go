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
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	sessionCookie = "gl_session"
	oauthCookie   = "gl_oauth"
	sessionTTL    = 30 * 24 * time.Hour
)

type Auth struct {
	cfg   Config
	store *Store
	api   *API
}

func randomString(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func (a *Auth) secure() bool { return strings.HasPrefix(a.cfg.BaseURL, "https://") }

func (a *Auth) setCookie(w http.ResponseWriter, name, value string, ttl time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: int(ttl.Seconds()),
		HttpOnly: true, Secure: a.secure(), SameSite: http.SameSiteLaxMode,
	})
}

// login starts Spotify's Authorization Code flow with PKCE.
func (a *Auth) login(w http.ResponseWriter, r *http.Request) {
	state, verifier := randomString(16), randomString(48)
	sum := sha256.Sum256([]byte(verifier))
	a.setCookie(w, oauthCookie, state+"."+verifier, 10*time.Minute)
	q := url.Values{
		"client_id": {a.cfg.ClientID}, "response_type": {"code"}, "redirect_uri": {a.cfg.RedirectURI()},
		"scope": {scopes}, "state": {state},
		"code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])},
	}
	http.Redirect(w, r, authorize+"?"+q.Encode(), http.StatusFound)
}

func (a *Auth) callback(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(oauthCookie)
	a.setCookie(w, oauthCookie, "", -time.Second)
	state, verifier, ok := strings.Cut(valueOf(c, err), ".")
	if !ok || subtle.ConstantTimeCompare([]byte(state), []byte(r.URL.Query().Get("state"))) != 1 {
		http.Error(w, "Sign-in expired or was started elsewhere. Try again from the start page.", http.StatusBadRequest)
		return
	}
	if e := r.URL.Query().Get("error"); e != "" {
		http.Error(w, "Spotify sign-in was cancelled: "+e, http.StatusBadRequest)
		return
	}
	tok, err := a.api.exchangeCode(r.Context(), r.URL.Query().Get("code"), verifier)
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
	// playback and is the only one let in. Phase 4 keys state by user.
	linkedOther := false
	err = a.store.Update(func(s *State) {
		if linkedOther = s.UserID != "" && s.UserID != me.ID; !linkedOther {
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

// sign makes "user.expiry.mac", where mac is an HMAC of the rest.
func (a *Auth) sign(user string, exp time.Time) string {
	payload := user + "." + strconv.FormatInt(exp.Unix(), 10)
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
	user, expStr, ok := strings.Cut(payload, ".")
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if !ok || err != nil || time.Now().Unix() > exp {
		return ""
	}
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
