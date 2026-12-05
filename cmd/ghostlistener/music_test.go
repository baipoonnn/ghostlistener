package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	librespot "github.com/devgianlu/go-librespot"
	"github.com/devgianlu/go-librespot/spclient"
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

	if err := m.commitLink(creds, sp); err == nil {
		t.Fatal("expected commitLink to fail when store write fails")
	}
	if m.Status().Linked {
		t.Fatal("m.sp must not be exposed when store.Update fails")
	}
	if _, _, err := m.client(); !errors.Is(err, errMusicNotLinked) {
		t.Fatalf("client() err = %v, want errMusicNotLinked", err)
	}
}
