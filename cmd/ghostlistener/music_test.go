package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	librespot "github.com/devgianlu/go-librespot"
	pbhttp "github.com/devgianlu/go-librespot/proto/spotify/clienttoken/http/v0"
	"github.com/devgianlu/go-librespot/spclient"
	"google.golang.org/protobuf/proto"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func newTestSpclient(t *testing.T, rt http.RoundTripper) *spclient.Spclient {
	t.Helper()
	hc := &http.Client{Transport: rt}
	sp, err := spclient.NewSpclient(
		context.Background(),
		&librespot.NullLogger{},
		hc,
		func(context.Context) string { return "spclient.test" },
		func(context.Context, bool) (string, error) { return "access-token", nil },
		"dev-1",
		"client-token",
	)
	if err != nil {
		t.Fatalf("NewSpclient: %v", err)
	}
	return sp
}

func TestMusicLibraryAndLikedSongsUseStoredUsername(t *testing.T) {
	store, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var seenPaths []string
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		seenPaths = append(seenPaths, r.URL.Path)
		rec := httptest.NewRecorder()
		rec.WriteHeader(http.StatusNotFound)
		return rec.Result(), nil
	})
	sp := newTestSpclient(t, rt)

	m := newMusic(store)
	m.mu.Lock()
	m.sp = sp
	m.username = "alice.user"
	m.mu.Unlock()

	// State.Music is nil (simulating concurrent Unlink after m.client() succeeded).
	if store.Get().Music != nil {
		t.Fatal("expected nil State.Music")
	}

	gotSP, gotUser, err := m.client()
	if err != nil || gotSP != sp || gotUser != "alice.user" {
		t.Fatalf("client() = (%v, %q, %v), want (sp, alice.user, nil)", gotSP, gotUser, err)
	}

	// Neither Library nor LikedSongs may panic when State.Music is nil.
	_, _ = m.Library(context.Background())
	_, _ = m.LikedSongs(context.Background())

	if len(seenPaths) < 1 || !strings.Contains(seenPaths[0], "/playlist/v2/user/alice.user/rootlist") {
		t.Fatalf("Library request paths = %v, want rootlist path for alice.user", seenPaths)
	}
}

func TestMusicCommitLinkPersistsBeforeExposing(t *testing.T) {
	dir := t.TempDir()
	store, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	// Point store at a missing directory so saving fails reliably across OSes.
	store.dir = filepath.Join(dir, "missing", "dir")

	sp := newTestSpclient(t, roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("unused")
	}))
	m := newMusic(store)
	creds := &MusicCreds{Username: "alice", Data: []byte("secret"), DeviceID: "dev1"}

	if err := m.commitLink(context.Background(), creds, sp, 0); err == nil {
		t.Fatal("expected commitLink to fail when store write fails")
	}
	if m.Status().Linked {
		t.Fatal("m.sp must not be exposed when store.Update fails")
	}
	if _, _, err := m.client(); !errors.Is(err, errMusicNotLinked) {
		t.Fatalf("client() err = %v, want errMusicNotLinked", err)
	}
}

func TestMusicCommitLinkRespectsCancel(t *testing.T) {
	store, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sp := newTestSpclient(t, roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("unused")
	}))
	m := newMusic(store)
	creds := &MusicCreds{Username: "alice", Data: []byte("secret"), DeviceID: "dev1"}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := m.commitLink(ctx, creds, sp, 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("commitLink(canceled) err = %v, want context.Canceled", err)
	}
	if m.Status().Linked {
		t.Fatal("cancelled commitLink must not expose m.sp")
	}
	if store.Get().Music != nil {
		t.Fatal("cancelled commitLink must not persist s.Music")
	}
}

func TestMusicPairUsesHTTPClientContextAndPreservesNewerCode(t *testing.T) {
	store, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var seq atomic.Int32
	firstTokenStarted := make(chan struct{}, 1)
	firstTokenDone := make(chan struct{}, 1)

	m := newMusic(store)
	m.http = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if err := r.Context().Err(); err != nil {
			return nil, err
		}
		switch r.URL.Path {
		case "/oauth2/device/authorize":
			n := seq.Add(1)
			rec := httptest.NewRecorder()
			rec.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(rec).Encode(map[string]any{
				"device_code":               "dev-" + string(rune('0'+n)),
				"user_code":                 "CODE-" + string(rune('0'+n)),
				"verification_uri":          "https://accounts.spotify.com/pair",
				"verification_uri_complete": "https://accounts.spotify.com/pair?code=" + string(rune('0'+n)),
				"expires_in":                600,
				"interval":                  1,
			})
			return rec.Result(), nil
		case "/api/token":
			select {
			case firstTokenStarted <- struct{}{}:
			default:
			}
			<-r.Context().Done()
			select {
			case firstTokenDone <- struct{}{}:
			default:
			}
			return nil, r.Context().Err()
		default:
			return nil, errors.New("unexpected path: " + r.URL.Path)
		}
	})}

	// 1. Cancelled request context aborts DeviceAuth immediately.
	cctx, ccancel := context.WithCancel(context.Background())
	ccancel()
	if _, err := m.Pair(cctx, "alice"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Pair(canceled) err = %v, want context.Canceled", err)
	}

	// 2. Overlapping Pair calls: first goroutine's cancel cleanup must not clear second's pairing code.
	c1, err := m.Pair(context.Background(), "alice")
	if err != nil {
		t.Fatalf("first Pair: %v", err)
	}
	select {
	case <-firstTokenStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for first DeviceAccessToken poll")
	}

	c2, err := m.Pair(context.Background(), "alice")
	if err != nil {
		t.Fatalf("second Pair: %v", err)
	}
	if c1.Code == c2.Code {
		t.Fatalf("expected distinct codes, both %q", c1.Code)
	}
	select {
	case <-firstTokenDone:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for first goroutine to notice cancel")
	}
	// Give the first goroutine a brief moment to run its post-finishPair cleanup.
	time.Sleep(30 * time.Millisecond)

	st := m.Status()
	if st.Pairing == nil || st.Pairing.Code != c2.Code {
		t.Fatalf("Status().Pairing = %+v, want %q preserved", st.Pairing, c2.Code)
	}

	// Clean up background goroutine.
	if err := m.Unlink(); err != nil {
		t.Fatal(err)
	}
}

func TestClientTokenContextNilSafetyAndTTL(t *testing.T) {
	// 1. Respects cancelled context.
	cctx, cancel := context.WithCancel(context.Background())
	cancel()
	hc := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if err := r.Context().Err(); err != nil {
			return nil, err
		}
		return nil, errors.New("should not succeed")
	})}
	if _, _, err := clientToken(cctx, hc, "dev1"); !errors.Is(err, context.Canceled) {
		t.Fatalf("clientToken(canceled) err = %v, want context.Canceled", err)
	}

	// 2. Nil GrantedToken does not panic and returns an error.
	emptyResp, err := proto.Marshal(&pbhttp.ClientTokenResponse{
		ResponseType: pbhttp.ClientTokenResponseType_RESPONSE_GRANTED_TOKEN_RESPONSE,
	})
	if err != nil {
		t.Fatal(err)
	}
	hcNil := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		rec := httptest.NewRecorder()
		_, _ = rec.Write(emptyResp)
		return rec.Result(), nil
	})}
	if _, _, err := clientToken(context.Background(), hcNil, "dev1"); err == nil {
		t.Fatal("expected error when GrantedToken is nil/empty")
	}

	// 3. Extracts token and RefreshAfterSeconds.
	validResp, err := proto.Marshal(&pbhttp.ClientTokenResponse{
		ResponseType: pbhttp.ClientTokenResponseType_RESPONSE_GRANTED_TOKEN_RESPONSE,
		Response: &pbhttp.ClientTokenResponse_GrantedToken{GrantedToken: &pbhttp.GrantedTokenResponse{
			Token:               "ctok-123",
			ExpiresAfterSeconds: 7200,
			RefreshAfterSeconds: 3600,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	hcOK := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		rec := httptest.NewRecorder()
		_, _ = rec.Write(validResp)
		return rec.Result(), nil
	})}
	tok, refresh, err := clientToken(context.Background(), hcOK, "dev1")
	if err != nil || tok != "ctok-123" || refresh != 3600*time.Second {
		t.Fatalf("clientToken() = (%q, %v, %v), want (ctok-123, 1h, nil)", tok, refresh, err)
	}
}

func TestMusicStartRetriesAndRefreshesClientToken(t *testing.T) {
	store, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Update(func(s *State) {
		s.Music = &MusicCreds{Username: "alice", Data: []byte("d"), DeviceID: "dev1"}
	}); err != nil {
		t.Fatal(err)
	}

	sp := newTestSpclient(t, roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("unused")
	}))
	var attempts atomic.Int32
	refreshed := make(chan struct{}, 1)

	m := newMusic(store)
	m.initialBackoff = 5 * time.Millisecond
	m.minRefresh = 20 * time.Millisecond
	m.dialFn = func(ctx context.Context, c *MusicCreds) (*spclient.Spclient, time.Duration, error) {
		n := attempts.Add(1)
		if n <= 2 {
			return nil, 0, errors.New("transient dns error")
		}
		if n >= 4 {
			select {
			case refreshed <- struct{}{}:
			default:
			}
		}
		return sp, 25 * time.Millisecond, nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		m.Start(ctx)
	}()

	select {
	case <-refreshed:
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for retry + token refresh (attempts=%d)", attempts.Load())
	}
	if !m.Status().Linked {
		t.Fatal("expected Music to be linked after retries")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Music.Start did not exit after cancel")
	}
}
