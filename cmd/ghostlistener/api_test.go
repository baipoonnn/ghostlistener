package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
