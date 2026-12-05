package main

// The music connection: the private protocol Spotify's own apps speak, through
// go-librespot's building blocks. It reads what the Web API refuses a personal
// app (other people's playlists and their songs) and none of it counts against
// the app's Web API allowance. Spotify can change any of it without notice, so
// everything here has a Web API fallback or is optional.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	librespot "github.com/devgianlu/go-librespot"
	"github.com/devgianlu/go-librespot/ap"
	"github.com/devgianlu/go-librespot/apresolve"
	"github.com/devgianlu/go-librespot/login5"
	pbdata "github.com/devgianlu/go-librespot/proto/spotify/clienttoken/data/v0"
	pbhttp "github.com/devgianlu/go-librespot/proto/spotify/clienttoken/http/v0"
	credentialspb "github.com/devgianlu/go-librespot/proto/spotify/login5/v3/credentials"
	"github.com/devgianlu/go-librespot/spclient"
	"golang.org/x/oauth2"
	"google.golang.org/protobuf/proto"
)

// MusicCreds is the reusable login the music connection keeps. Like the Web
// API token it is a secret: it lives only in state.json (0600).
type MusicCreds struct {
	Username string `json:"username"`
	Data     []byte `json:"data"`
	DeviceID string `json:"device_id"`
}

// PairCode is the code the user approves at Spotify to link the connection.
type PairCode struct {
	URL       string    `json:"url"`
	Code      string    `json:"code"`
	ExpiresAt time.Time `json:"expires_at"`
}

// MusicStatus is what the dashboard shows about the connection.
type MusicStatus struct {
	Linked  bool      `json:"linked"`
	Pairing *PairCode `json:"pairing,omitempty"`
	Error   string    `json:"error,omitempty"`
}

type Music struct {
	store *Store
	http  *http.Client
	log   librespot.Logger

	mu           sync.Mutex
	sp           *spclient.Spclient
	username     string
	tokenRefresh time.Time
	pairing      *PairCode
	cancel       context.CancelFunc // stops a pairing in progress
	err          string

	wake chan struct{}

	// Optional test overrides; production leaves these zero.
	dialFn         func(context.Context, *MusicCreds) (*spclient.Spclient, time.Duration, error)
	initialBackoff time.Duration
	minRefresh     time.Duration

	metaMu sync.Mutex
	meta   map[string]SearchItem // Unbounded track cache, a few MB per 10k songs; add LRU if it grows
}

var errMusicNotLinked = errors.New("the music connection is not linked")

type musicUserError struct {
	msg string
	err error
}

func (e *musicUserError) Error() string { return e.msg }
func (e *musicUserError) Unwrap() error { return e.err }

func newMusic(store *Store) *Music {
	return &Music{
		store: store,
		http:  librespot.NewHttpClient(),
		log:   &librespot.NullLogger{},
		wake:  make(chan struct{}, 1),
		meta:  map[string]SearchItem{},
	}
}

func (m *Music) notify() {
	if m.wake == nil {
		return
	}
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

func (m *Music) waitWake(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		select {
		case <-ctx.Done():
			return false
		case <-m.wake:
			return true
		}
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-m.wake:
		return true
	case <-t.C:
		return true
	}
}

func (m *Music) nextRefresh(d time.Duration) time.Time {
	if d <= 0 {
		d = 12 * time.Hour
	}
	minD := m.minRefresh
	if minD <= 0 {
		minD = time.Minute
	}
	if d < minD {
		d = minD
	}
	return time.Now().Add(d)
}

func (m *Music) Status() MusicStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	return MusicStatus{Linked: m.sp != nil, Pairing: m.pairing, Error: m.err}
}

func (m *Music) client() (*spclient.Spclient, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.sp == nil {
		return nil, "", errMusicNotLinked
	}
	return m.sp, m.username, nil
}

func (m *Music) setErr(err error) {
	m.mu.Lock()
	m.err = ""
	if err != nil {
		m.err = err.Error()
	}
	m.mu.Unlock()
}

// Start connects with the saved login, retrying with exponential backoff on
// transient failures, and refreshes the client token before it expires.
func (m *Music) Start(ctx context.Context) {
	base := m.initialBackoff
	if base <= 0 {
		base = time.Second
	}
	backoff := base
	for ctx.Err() == nil {
		creds := m.store.Get().Music
		if creds == nil {
			backoff = base
			if !m.waitWake(ctx, 0) {
				return
			}
			continue
		}

		m.mu.Lock()
		linked := m.sp != nil
		refreshAt := m.tokenRefresh
		m.mu.Unlock()

		if linked && !refreshAt.IsZero() {
			if d := time.Until(refreshAt); d > 0 {
				if !m.waitWake(ctx, d) {
					return
				}
				continue
			}
		}

		if err := m.connect(ctx, creds); err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Warn("music connection failed", "err", err, "retry_in", backoff)
			if !linked {
				m.setErr(errors.New("Could not connect to Spotify's music service. Ghost will keep retrying, or you can unlink and link again."))
			}
			if !m.waitWake(ctx, backoff) {
				return
			}
			backoff = min(backoff*2, 5*time.Minute)
			continue
		}
		backoff = base
	}
}

// dial signs in with a reusable login through login5, which needs no
// accesspoint connection, and opens the client the reads go through.
func (m *Music) dial(ctx context.Context, c *MusicCreds) (*spclient.Spclient, time.Duration, error) {
	if m.dialFn != nil {
		return m.dialFn(ctx, c)
	}
	token, refresh, err := clientToken(ctx, m.http, c.DeviceID)
	if err != nil {
		return nil, 0, err
	}
	l5 := login5.NewLogin5(m.log, m.http, c.DeviceID, token)
	if err := l5.Login(ctx, &credentialspb.StoredCredential{Username: c.Username, Data: c.Data}); err != nil {
		return nil, 0, fmt.Errorf("signing in: %w", err)
	}
	res := apresolve.NewApResolver(m.log, m.http, apresolve.AccesspointPorts(nil, true))
	addr, err := res.GetSpclient(ctx)
	if err != nil {
		return nil, 0, err
	}
	sp, err := spclient.NewSpclient(ctx, m.log, m.http, addr, l5.AccessToken(), c.DeviceID, token)
	if err != nil {
		return nil, 0, err
	}
	return sp, refresh, nil
}

func (m *Music) connect(ctx context.Context, c *MusicCreds) error {
	sp, refresh, err := m.dial(ctx, c)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	cur := m.store.Get().Music
	if cur == nil || cur.DeviceID != c.DeviceID {
		return nil
	}
	m.sp, m.username, m.tokenRefresh, m.err = sp, c.Username, m.nextRefresh(refresh), ""
	return nil
}

// Pair starts linking: Spotify issues a code the user approves on any device.
// It returns once the code is known; approval is awaited in the background.
func (m *Music) Pair(reqCtx context.Context, userID string) (*PairCode, error) {
	m.mu.Lock()
	if m.cancel != nil {
		m.cancel()
	}
	pairCtx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	pairClient := &http.Client{
		Transport: ctxRoundTripper{ctx: pairCtx, base: m.http.Transport},
		Timeout:   m.http.Timeout,
	}
	pairCtx = context.WithValue(pairCtx, oauth2.HTTPClient, pairClient)
	m.cancel = cancel
	m.mu.Unlock()

	conf := &oauth2.Config{
		ClientID: librespot.ClientIdHex,
		Scopes:   []string{"streaming", "playlist-read", "playlist-read-private", "playlist-read-collaborative", "user-library-read"},
		Endpoint: oauth2.Endpoint{
			TokenURL:      "https://accounts.spotify.com/api/token",
			DeviceAuthURL: "https://accounts.spotify.com/oauth2/device/authorize",
		},
	}
	daCtx, daCancel := context.WithCancel(reqCtx)
	stop := context.AfterFunc(pairCtx, daCancel)
	// x/oauth2's DeviceAuth uses http.NewRequest without ctx; bind daCtx on the client.
	daClient := &http.Client{
		Transport: ctxRoundTripper{ctx: daCtx, base: m.http.Transport},
		Timeout:   m.http.Timeout,
	}
	daCtx = context.WithValue(daCtx, oauth2.HTTPClient, daClient)
	da, err := conf.DeviceAuth(daCtx)
	stop()
	daCancel()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("Spotify did not issue a code: %w", err)
	}
	pairURL := ""
	for _, cand := range []string{da.VerificationURIComplete, da.VerificationURI} {
		if validPairURL(cand) {
			pairURL = cand
			break
		}
	}
	if pairURL == "" {
		cancel()
		return nil, errors.New("Spotify returned an invalid verification URL")
	}
	code := &PairCode{URL: pairURL, Code: da.UserCode, ExpiresAt: da.Expiry}
	m.mu.Lock()
	if pairCtx.Err() != nil {
		m.mu.Unlock()
		cancel()
		return nil, pairCtx.Err()
	}
	m.pairing, m.err = code, ""
	m.mu.Unlock()

	go func() {
		defer cancel()
		err := m.finishPair(pairCtx, conf, da, userID)
		m.mu.Lock()
		if m.pairing == code {
			m.pairing = nil
			if err != nil && !errors.Is(err, context.Canceled) && pairCtx.Err() == nil {
				slog.Warn("music pairing failed", "err", err)
				var uerr *musicUserError
				if errors.As(err, &uerr) {
					m.err = uerr.msg
				} else {
					m.err = "Could not finish linking the music connection. Check the server logs and click Link to try again."
				}
			}
		}
		m.mu.Unlock()
	}()
	return code, nil
}

func (m *Music) finishPair(ctx context.Context, conf *oauth2.Config, da *oauth2.DeviceAuthResponse, userID string) error {
	tok, err := conf.DeviceAccessToken(ctx, da)
	if err != nil {
		low := strings.ToLower(err.Error())
		switch {
		case strings.Contains(low, "expired_token"):
			return &musicUserError{msg: "That pairing code expired before it was approved. Click Link to get a new code.", err: err}
		case strings.Contains(low, "access_denied"):
			return &musicUserError{msg: "Pairing was cancelled on Spotify. Click Link whenever you want to try again.", err: err}
		default:
			return &musicUserError{msg: "Spotify did not complete pairing. Click Link to get a new code and try again.", err: err}
		}
	}
	id := make([]byte, 20)
	rand.Read(id)
	deviceID := hex.EncodeToString(id)

	// The accesspoint turns the one-time token into a reusable login.
	res := apresolve.NewApResolver(m.log, m.http, apresolve.AccesspointPorts(nil, true))
	addr, err := res.GetAccesspoint(ctx)
	if err != nil {
		return err
	}
	acc := ap.NewAccesspoint(m.log, addr, deviceID)
	defer acc.Close()
	username, _ := tok.Extra("username").(string)
	if err := acc.ConnectSpotifyToken(ctx, username, tok.AccessToken); err != nil {
		return fmt.Errorf("signing in: %w", err)
	}
	if acc.Username() != userID {
		return &musicUserError{
			msg: fmt.Sprintf("You approved that code with Spotify account %q, but ghostlistener is linked to %q. Switch to %q on Spotify and click Link again.", acc.Username(), userID, userID),
		}
	}
	creds := &MusicCreds{Username: acc.Username(), Data: acc.StoredCredentials(), DeviceID: deviceID}
	sp, refresh, err := m.dial(ctx, creds)
	if err != nil {
		return err
	}
	if err := m.commitLink(ctx, creds, sp, refresh); err != nil {
		return err
	}
	slog.Info("music connection linked")
	return nil
}

// commitLink persists creds before exposing sp so readers never see a linked
// client without stored credentials, and checks ctx under m.mu so a concurrent
// Unlink cannot be overwritten.
func (m *Music) commitLink(ctx context.Context, creds *MusicCreds, sp *spclient.Spclient, refresh time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := m.store.Update(func(s *State) { s.Music = creds }); err != nil {
		return err
	}
	m.sp, m.username, m.tokenRefresh, m.err = sp, creds.Username, m.nextRefresh(refresh), ""
	m.notify()
	return nil
}

// Unlink forgets the saved login.
func (m *Music) Unlink() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}
	m.sp, m.username, m.tokenRefresh, m.pairing, m.err = nil, "", time.Time{}, nil, ""
	m.notify()
	return m.store.Update(func(s *State) { s.Music = nil })
}

// clientToken asks Spotify for the client token every private request carries.
// Copied from go-librespot's session package, which can't be imported without
// cgo: it pulls in the audio decoders.
func clientToken(ctx context.Context, c *http.Client, deviceID string) (string, time.Duration, error) {
	body, err := proto.Marshal(&pbhttp.ClientTokenRequest{
		RequestType: pbhttp.ClientTokenRequestType_REQUEST_CLIENT_DATA_REQUEST,
		Request: &pbhttp.ClientTokenRequest_ClientData{ClientData: &pbhttp.ClientDataRequest{
			ClientId:      librespot.ClientIdHex,
			ClientVersion: librespot.SpotifyLikeClientVersion(),
			Data: &pbhttp.ClientDataRequest_ConnectivitySdkData{ConnectivitySdkData: &pbdata.ConnectivitySdkData{
				DeviceId:             deviceID,
				PlatformSpecificData: librespot.GetPlatformSpecificData(),
			}},
		}},
	})
	if err != nil {
		return "", 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://clienttoken.spotify.com/v1/clienttoken", bytes.NewReader(body))
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Accept", "application/x-protobuf")
	req.Header.Set("User-Agent", librespot.UserAgent())
	resp, err := c.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", 0, err
	}
	if resp.StatusCode != http.StatusOK {
		return "", 0, fmt.Errorf("client token: %s", resp.Status)
	}
	var out pbhttp.ClientTokenResponse
	if err := proto.Unmarshal(b, &out); err != nil {
		return "", 0, err
	}
	if out.ResponseType != pbhttp.ClientTokenResponseType_RESPONSE_GRANTED_TOKEN_RESPONSE {
		return "", 0, fmt.Errorf("client token: Spotify answered %v", out.ResponseType)
	}
	gt := out.GetGrantedToken()
	tok := gt.GetToken()
	if tok == "" {
		return "", 0, errors.New("client token: Spotify returned an empty token")
	}
	var refresh time.Duration
	if sec := gt.GetRefreshAfterSeconds(); sec > 0 {
		refresh = time.Duration(sec) * time.Second
	} else if exp := gt.GetExpiresAfterSeconds(); exp > 0 {
		d := time.Duration(exp) * time.Second
		refresh = d - min(d/5, 5*time.Minute)
	}
	return tok, refresh, nil
}

type ctxRoundTripper struct {
	ctx  context.Context
	base http.RoundTripper
}

func (rt ctxRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	base := rt.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(r.Clone(rt.ctx))
}

func validPairURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "spotify.com" || strings.HasSuffix(host, ".spotify.com")
}
