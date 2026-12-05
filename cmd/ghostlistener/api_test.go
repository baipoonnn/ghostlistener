package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	playlist4pb "github.com/devgianlu/go-librespot/proto/spotify/playlist4"
	"google.golang.org/protobuf/proto"
)

func TestSettingsValidate(t *testing.T) {
	q := func(srcs ...Source) Settings { return Settings{GraceMinutes: 5, Queue: srcs} }
	cases := []struct {
		s  Settings
		ok bool
	}{
		{Settings{GraceMinutes: 5}, true},
		{q(Source{URI: "spotify:playlist:37i9dQZF1DXcBWIGoYBM5M"}), true},
		{q(Source{URI: "spotify:user:exampleuser:collection"}), true},
		{q(Source{URI: "spotify:album:4aawyAB9vmqN3uQ7FjRGTy"}, Source{URI: "spotify:artist:0TnOYISbd1XYRBk9myaseg"}, Source{URI: ""}), true},
		{q(Source{URI: "spotify:track:2MLORSqi25PiSzUu0dZfqH", Image: "https://i.scdn.co/image/ab67"}), true},
		{Settings{GraceMinutes: 0}, false},
		{Settings{GraceMinutes: 500}, false},
		{Settings{GraceMinutes: 5, Context: Source{URI: "spotify:album:4aawyAB9vmqN3uQ7FjRGTy"}}, true},
		{Settings{GraceMinutes: 5, Context: Source{URI: "spotify:track:2MLORSqi25PiSzUu0dZfqH"}}, false},
		{Settings{GraceMinutes: 5, Context: Source{URI: "javascript:x"}}, false},
		{q(Source{URI: "https://evil.example"}), false},
		{q(Source{URI: "spotify:album:4aawyAB9vmqN3uQ7FjRGTy"}, Source{URI: "spotify:album:4aawyAB9vmqN3uQ7FjRGTy"}), false},
		{q(Source{URI: "", Image: "javascript:alert(1)"}), false},
		{q(Source{URI: "spotify:playlist:37i9dQZF1DXcBWIGoYBM5M", Tracks: 100_000}), true},
		{q(Source{URI: "spotify:playlist:37i9dQZF1DXcBWIGoYBM5M", Tracks: 100_001}), false},
		{q(Source{URI: "spotify:playlist:37i9dQZF1DXcBWIGoYBM5M", Tracks: -1}), false},
	}
	for _, c := range cases {
		if got := c.s.validate() == ""; got != c.ok {
			t.Errorf("%+v: valid=%v, want %v", c.s, got, c.ok)
		}
	}
}

func TestSearchResults(t *testing.T) {
	var r SearchResponse
	raw := `{
		"tracks": {"items": [{"uri": "spotify:track:t", "name": "Song", "duration_ms": 1000,
			"artists": [{"name": "A"}, {"name": "B"}],
			"album": {"uri": "spotify:album:a", "name": "Record", "images": [{"url": "https://big"}, {"url": "https://mid"}, {"url": "https://small"}]}}]},
		"artists": {"items": [null, {"uri": "spotify:artist:x", "name": "A", "images": []}]},
		"albums": {"items": [{"uri": "spotify:album:a", "name": "Record", "release_date": "2019-05-01", "artists": [{"name": "A"}]}]},
		"playlists": {"items": [null, null]}
	}`
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		t.Fatal(err)
	}
	got := toSearchResults(&r)
	if len(got.Tracks) != 1 || got.Tracks[0].Detail != "A, B" || got.Tracks[0].AlbumURI != "spotify:album:a" || got.Tracks[0].Image != "https://mid" {
		t.Errorf("tracks: %+v", got.Tracks)
	}
	if len(got.Artists) != 1 || got.Artists[0].Image != "" {
		t.Errorf("null artist not skipped: %+v", got.Artists)
	}
	if len(got.Albums) != 1 || got.Albums[0].Detail != "2019 · A" {
		t.Errorf("albums: %+v", got.Albums)
	}
	if got.Playlists == nil || len(got.Playlists) != 0 {
		t.Errorf("playlists should be an empty list, got %#v", got.Playlists)
	}
}

func TestPutSettingsBodyLimit(t *testing.T) {
	store, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h := &apiHandlers{store: store}

	mosaicURL := "https://mosaic.scdn.co/640/" + strings.Repeat("a", 160)
	mkList := func(prefix string) []Source {
		list := make([]Source, 50)
		for i := range list {
			id := fmt.Sprintf("%s%020d", prefix, i)
			list[i] = Source{
				URI:    "spotify:playlist:" + id,
				Name:   fmt.Sprintf("Playlist %s #%02d with a typical title", prefix, i),
				Image:  mosaicURL,
				Tracks: 120,
			}
		}
		return list
	}
	payload := Settings{
		Enabled:      true,
		GraceMinutes: 5,
		Mode:         "pool",
		Context:      Source{URI: "spotify:playlist:0000000000000000000000", Name: "Default", Image: mosaicURL, Tracks: 50},
		Queue:        mkList("q1"),
		Pool:         mkList("p1"),
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	if len(body) <= 4096 {
		t.Fatalf("expected test payload > 4096 bytes, got %d", len(body))
	}

	req := httptest.NewRequest(http.MethodPut, "/api/settings", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	h.putSettings(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/settings status = %d, body = %s, want 200", rec.Code, rec.Body.String())
	}
	if len(store.Get().Settings.Pool) != 50 || len(store.Get().Settings.Queue) != 50 {
		t.Fatalf("saved lengths = (%d, %d), want (50, 50)", len(store.Get().Settings.Queue), len(store.Get().Settings.Pool))
	}

	// Oversized payload (> 128 KiB) must still be rejected.
	big := bytes.Repeat([]byte("a"), (128<<10)+64)
	req2 := httptest.NewRequest(http.MethodPut, "/api/settings", bytes.NewReader(big))
	rec2 := httptest.NewRecorder()
	h.putSettings(rec2, req2)
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("oversized PUT /api/settings status = %d, want 400", rec2.Code)
	}
}

func TestMusicLibraryBoundsConcurrency(t *testing.T) {
	store, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	// Build a rootlist response with 24 playlists, each with a distinct owner and no cover image.
	var items []*playlist4pb.Item
	var metas []*playlist4pb.MetaItem
	for i := range 24 {
		id := fmt.Sprintf("pl%020d", i)
		name := fmt.Sprintf("PL %d", i)
		owner := fmt.Sprintf("owner%d", i)
		uri := "spotify:playlist:" + id
		items = append(items, &playlist4pb.Item{Uri: &uri})
		metas = append(metas, &playlist4pb.MetaItem{
			OwnerUsername: &owner,
			Attributes:    &playlist4pb.ListAttributes{Name: &name},
		})
	}
	rootlistBytes, err := proto.Marshal(&playlist4pb.SelectedListContent{
		Contents: &playlist4pb.ListItems{
			Pos:       proto.Int32(0),
			Truncated: proto.Bool(false),
			Items:     items,
			MetaItems: metas,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	emptyPlaylistBytes, err := proto.Marshal(&playlist4pb.SelectedListContent{
		Contents: &playlist4pb.ListItems{
			Pos:       proto.Int32(0),
			Truncated: proto.Bool(false),
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	var inFlight, maxInFlight atomic.Int32
	sp := newTestSpclient(t, roundTripFunc(func(r *http.Request) (*http.Response, error) {
		rec := httptest.NewRecorder()
		if strings.HasSuffix(r.URL.Path, "/rootlist") {
			_, _ = rec.Write(rootlistBytes)
			return rec.Result(), nil
		}
		cur := inFlight.Add(1)
		for {
			prev := maxInFlight.Load()
			if cur <= prev || maxInFlight.CompareAndSwap(prev, cur) {
				break
			}
		}
		time.Sleep(15 * time.Millisecond)
		inFlight.Add(-1)
		if strings.HasPrefix(r.URL.Path, "/user-profile-view/") {
			_, _ = rec.WriteString(`{"name":"Display"}`)
			return rec.Result(), nil
		}
		_, _ = rec.Write(emptyPlaylistBytes)
		return rec.Result(), nil
	}))

	m := newMusic(store)
	m.mu.Lock()
	m.sp = sp
	m.username = "alice"
	m.mu.Unlock()

	h := &apiHandlers{store: store, music: m}
	out, err := h.musicLibrary(context.Background(), filepath.Join(t.TempDir(), "playlists.json"))
	if err != nil {
		t.Fatalf("musicLibrary: %v", err)
	}
	if len(out) != 25 { // Liked Songs + 24 playlists
		t.Fatalf("len(out) = %d, want 25", len(out))
	}
	if peak := maxInFlight.Load(); peak > 8 {
		t.Fatalf("max concurrent musicLibrary requests = %d, want <= 8", peak)
	}
}

func TestMusicPairAndUnlinkSanitizeErrors(t *testing.T) {
	dir := t.TempDir()
	store, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	m := newMusic(store)
	m.http = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("internal dial tcp 10.0.0.5:443: secret-detail")
	})}
	h := &apiHandlers{store: store, music: m}

	// musicPair must return generic error and not leak internal error details.
	req := httptest.NewRequest(http.MethodPost, "/api/music/pair", nil)
	rec := httptest.NewRecorder()
	h.musicPair(rec, req)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("musicPair status = %d, want 502", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "secret-detail") || strings.Contains(rec.Body.String(), "10.0.0.5") {
		t.Fatalf("musicPair leaked internal error: %s", rec.Body.String())
	}

	// musicUnlink must return generic error and not leak filesystem paths.
	secretDir := filepath.Join(dir, "secret-internal-path", "missing")
	store.dir = secretDir
	req2 := httptest.NewRequest(http.MethodDelete, "/api/music", nil)
	rec2 := httptest.NewRecorder()
	h.musicUnlink(rec2, req2)
	if rec2.Code != http.StatusInternalServerError {
		t.Fatalf("musicUnlink status = %d, want 500", rec2.Code)
	}
	if strings.Contains(rec2.Body.String(), "secret-internal-path") {
		t.Fatalf("musicUnlink leaked filesystem path: %s", rec2.Body.String())
	}
}
