package main

import (
	"encoding/json"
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
