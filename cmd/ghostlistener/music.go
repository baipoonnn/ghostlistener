package main

// The music connection: the private protocol Spotify's own apps speak, through
// go-librespot's building blocks. It reads what the Web API refuses a personal
// app (other people's playlists and their songs) and none of it counts against
// the app's Web API allowance. Spotify can change any of it without notice, so
// everything here has a Web API fallback or is optional.

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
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

	mu       sync.Mutex
	sp       *spclient.Spclient
	username string
	pairing  *PairCode
	cancel   context.CancelFunc // stops a pairing in progress
	err      string

	metaMu sync.Mutex
	meta   map[string]SearchItem // Unbounded track cache, a few MB per 10k songs; add LRU if it grows
}

var errMusicNotLinked = errors.New("the music connection is not linked")

func newMusic(store *Store) *Music {
	return &Music{store: store, http: librespot.NewHttpClient(), log: &librespot.NullLogger{}, meta: map[string]SearchItem{}}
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

// Start connects with the saved login, if there is one.
func (m *Music) Start(ctx context.Context) {
	c := m.store.Get().Music
	if c == nil {
		return
	}
	if err := m.connect(ctx, c); err != nil {
		slog.Warn("music connection failed", "err", err)
		m.setErr(err)
	}
}

// dial signs in with a reusable login through login5, which needs no
// accesspoint connection, and opens the client the reads go through.
func (m *Music) dial(ctx context.Context, c *MusicCreds) (*spclient.Spclient, error) {
	token, err := clientToken(m.http, c.DeviceID)
	if err != nil {
		return nil, err
	}
	l5 := login5.NewLogin5(m.log, m.http, c.DeviceID, token)
	if err := l5.Login(ctx, &credentialspb.StoredCredential{Username: c.Username, Data: c.Data}); err != nil {
		return nil, fmt.Errorf("signing in: %w", err)
	}
	res := apresolve.NewApResolver(m.log, m.http, apresolve.AccesspointPorts(nil, true))
	addr, err := res.GetSpclient(ctx)
	if err != nil {
		return nil, err
	}
	return spclient.NewSpclient(ctx, m.log, m.http, addr, l5.AccessToken(), c.DeviceID, token)
}

func (m *Music) connect(ctx context.Context, c *MusicCreds) error {
	sp, err := m.dial(ctx, c)
	if err != nil {
		return err
	}
	m.mu.Lock()
	m.sp, m.username, m.err = sp, c.Username, ""
	m.mu.Unlock()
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
	code := &PairCode{URL: cmp.Or(da.VerificationURIComplete, da.VerificationURI), Code: da.UserCode, ExpiresAt: da.Expiry}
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
				m.err = err.Error()
			}
		}
		m.mu.Unlock()
	}()
	return code, nil
}

func (m *Music) finishPair(ctx context.Context, conf *oauth2.Config, da *oauth2.DeviceAuthResponse, userID string) error {
	tok, err := conf.DeviceAccessToken(ctx, da)
	if err != nil {
		return fmt.Errorf("the code was not approved: %w", err)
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
		return fmt.Errorf("that code was approved by Spotify account %q, but ghost is linked to %q", acc.Username(), userID)
	}
	creds := &MusicCreds{Username: acc.Username(), Data: acc.StoredCredentials(), DeviceID: deviceID}
	sp, err := m.dial(ctx, creds)
	if err != nil {
		return err
	}
	if err := m.commitLink(ctx, creds, sp); err != nil {
		return err
	}
	slog.Info("music connection linked")
	return nil
}

// commitLink persists creds before exposing sp so readers never see a linked
// client without stored credentials, and checks ctx under m.mu so a concurrent
// Unlink cannot be overwritten.
func (m *Music) commitLink(ctx context.Context, creds *MusicCreds, sp *spclient.Spclient) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := m.store.Update(func(s *State) { s.Music = creds }); err != nil {
		return err
	}
	m.sp, m.username, m.err = sp, creds.Username, ""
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
	m.sp, m.username, m.pairing, m.err = nil, "", nil, ""
	return m.store.Update(func(s *State) { s.Music = nil })
}

// clientToken asks Spotify for the client token every private request carries.
// Copied from go-librespot's session package, which can't be imported without
// cgo: it pulls in the audio decoders.
func clientToken(c *http.Client, deviceID string) (string, error) {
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
		return "", err
	}
	req, _ := http.NewRequest("POST", "https://clienttoken.spotify.com/v1/clienttoken", bytes.NewReader(body))
	req.Header.Set("Accept", "application/x-protobuf")
	req.Header.Set("User-Agent", librespot.UserAgent())
	resp, err := c.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("client token: %s", resp.Status)
	}
	var out pbhttp.ClientTokenResponse
	if err := proto.Unmarshal(b, &out); err != nil {
		return "", err
	}
	if out.ResponseType != pbhttp.ClientTokenResponseType_RESPONSE_GRANTED_TOKEN_RESPONSE {
		return "", fmt.Errorf("client token: Spotify answered %v", out.ResponseType)
	}
	return out.GetGrantedToken().Token, nil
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
