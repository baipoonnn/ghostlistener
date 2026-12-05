package main

import (
	"context"
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

func TestTurnCount(t *testing.T) {
	var tr turn
	started := 0
	for _, s := range []struct {
		track string
		pos   int
	}{{"a", 0}, {"a", 60_000}, {"", 0}, {"b", 1000}, {"b", 200_000}, {"b", 500}, {"b", 9000}} {
		if tr.count(s.track, s.pos) {
			started++
		}
	}
	if tr.Songs != 3 || started != 3 { // a, b, b again on repeat
		t.Errorf("songs = %d, started = %d, want 3", tr.Songs, started)
	}
}

func TestBudget(t *testing.T) {
	cases := []struct {
		src  Source
		want int
	}{
		{Source{URI: "spotify:track:x"}, 1},
		{Source{URI: "spotify:album:x", Tracks: 9}, 9},
		{Source{URI: "spotify:artist:x"}, defaultQueuedSongs},
	}
	for _, c := range cases {
		if got := budget(c.src); got != c.want {
			t.Errorf("budget(%v) = %d, want %d", c.src, got, c.want)
		}
	}
}

func TestHeadAndPresent(t *testing.T) {
	s := Settings{Context: Source{URI: "ctx"}, Queue: []Source{{URI: "q1"}, {URI: "q2"}}}
	if src, queued := head(s); src.URI != "q1" || !queued {
		t.Errorf("head = %v %v, want the first queued entry", src, queued)
	}
	if src, queued := head(Settings{Context: Source{URI: "ctx"}}); src.URI != "ctx" || queued {
		t.Errorf("empty queue: head = %v %v, want the context", src, queued)
	}
	if !present(s, turn{Src: Source{URI: "q2"}, Queued: true}) || present(s, turn{Src: Source{URI: "q3"}, Queued: true}) {
		t.Error("queued entries")
	}
	if !present(s, turn{Src: Source{URI: "ctx"}}) || present(s, turn{Src: Source{URI: "old"}}) {
		t.Error("context")
	}
}

func TestMigrate(t *testing.T) {
	s := Settings{ContextURI: "spotify:playlist:x", ContextName: "Mix"}
	s.migrate()
	if s.Context.Name != "Mix" || s.Queue == nil || len(s.Queue) != 0 || s.ContextURI != "" || !s.Shuffle {
		t.Errorf("from a single playlist: %+v", s)
	}
	s = Settings{Sources: []Source{{URI: "a"}, {URI: "b"}}}
	s.migrate()
	if s.Context.URI != "a" || len(s.Queue) != 1 || s.Queue[0].URI != "b" || s.Sources != nil {
		t.Errorf("from the turns queue: %+v", s)
	}
	s = Settings{Queue: []Source{}}
	s.migrate()
	if s.Shuffle {
		t.Error("migrate changed settings that were already current")
	}
}

func TestPick(t *testing.T) {
	pool := []Source{{URI: "a", Tracks: 1}, {URI: "b", Tracks: 3}}
	got := map[string]int{}
	for n := range 4 { // every draw value once: a once, b three times
		got[pick(pool, func(int) int { return n }).URI]++
	}
	if got["a"] != 1 || got["b"] != 3 {
		t.Errorf("draws = %v, want a:1 b:3", got)
	}
	if pick(nil, func(int) int { return 0 }).URI != "" {
		t.Error("an empty pool should play Liked Songs")
	}
	s := Settings{Mode: "pool", Pool: pool, Context: Source{URI: "ctx"}}
	if !present(s, turn{Src: Source{URI: "b"}, Pool: true}) || present(s, turn{Src: Source{URI: "ctx"}}) {
		t.Error("switching to pool mode should end a classic turn")
	}
	overflow := []Source{
		{URI: "spotify:playlist:1", Tracks: math.MaxInt/2 + 100},
		{URI: "spotify:playlist:2", Tracks: math.MaxInt/2 + 100},
	}
	if got := pick(overflow, rand.IntN); got != (Source{}) {
		t.Errorf("overflowing pool picked %+v, want zero Source", got)
	}
}

// A mixed pool plays its first song as a one-song context with the rest queued
// behind it. If a queued song is lost, Soloist falls back to that first song,
// which is neither the turn's song nor the one waiting: ghost must still move
// on, not let it repeat forever. A stray queued song plays out as before.
func TestAdvanceMixQueueRunsDry(t *testing.T) {
	src := Source{URI: "spotify:playlist:p"}
	st := State{Settings: Settings{Mode: "pool", Pool: []Source{src}}}
	for _, tc := range []struct {
		track     string
		wantStart bool
	}{{"A", true}, {"O", false}} {
		c := &controller{sol: newSoloist(""), music: &Music{}}
		c.turn = turn{Src: src, Pool: true, Track: "B", Songs: 1, lastTrack: "B", lastPos: 190_000}
		c.upNext = &turn{Src: src, Pool: true, Track: "D"}
		s := Status{Ours: SoloistState{TrackURI: tc.track, ContextURI: "A", PositionMS: 1000}}
		c.advanceMix(context.Background(), st, &s, time.Now())
		// No Soloist connected, so a start shows up as its error.
		if started := s.LastError != ""; started != tc.wantStart {
			t.Errorf("track %s: started = %v (%q), want %v", tc.track, started, s.LastError, tc.wantStart)
		}
	}
}
