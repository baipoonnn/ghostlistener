package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStats(t *testing.T) {
	store, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC)
	add := func(daysAgo int, uri, name, artists string, played, afk int) {
		t.Helper()
		err := store.AppendPlay(Play{
			StartedAt: now.AddDate(0, 0, -daysAgo), TrackURI: uri, Name: name, Artists: artists,
			PlayedMS: played, AFKMS: afk, AFK: afk >= countedMS,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	add(0, "t:a", "A", "X, Y", 60_000, 60_000) // AFK
	add(0, "t:a", "A", "X, Y", 60_000, 0)      // user
	add(1, "t:b", "B", "X", 100_000, 40_000)   // AFK credit 40 s, user 60 s
	add(9, "t:c", "C", "Z", 60_000, 0)         // outside a 7-day window

	// A torn last line, as after a crash mid-write, must be skipped.
	f, _ := os.OpenFile(filepath.Join(store.dir, "plays.jsonl"), os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(`{"started_at":"2026-12-04T1`)
	f.Close()

	st, err := store.statsAt(now, 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Days) != 7 || st.Days[6].Date != "2026-12-04" || st.Days[0].Date != "2026-11-28" {
		t.Fatalf("days window wrong: first=%s last=%s len=%d", st.Days[0].Date, st.Days[len(st.Days)-1].Date, len(st.Days))
	}
	if st.Streams != 3 || st.AFKStreams != 2 {
		t.Fatalf("streams: got %d (afk %d), want 3 (afk 2)", st.Streams, st.AFKStreams)
	}
	if st.Days[6].AFKMS != 60_000 || st.Days[6].UserMS != 60_000 || st.Days[5].AFKMS != 40_000 || st.Days[5].UserMS != 60_000 {
		t.Fatalf("per-day split wrong: %+v %+v", st.Days[5], st.Days[6])
	}
	if st.TopTracks[0].Name != "A" || st.TopTracks[0].Plays != 2 || st.TopTracks[0].AFKPlays != 1 {
		t.Fatalf("top track wrong: %+v", st.TopTracks)
	}
	if st.TopArtists[0].Name != "X" || st.TopArtists[0].Plays != 3 {
		t.Fatalf("top artist wrong: %+v", st.TopArtists)
	}
	if empty, _ := openStore(t.TempDir()); empty != nil {
		if st, err := empty.statsAt(now, 30); err != nil || st.Streams != 0 || len(st.Days) != 30 {
			t.Fatalf("empty log: %+v %v", st, err)
		}
	}
}
