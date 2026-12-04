package main

import "testing"

func TestTurnCount(t *testing.T) {
	var tr turn
	for _, s := range []struct {
		track string
		pos   int
	}{{"a", 0}, {"a", 60_000}, {"", 0}, {"b", 1000}, {"b", 200_000}, {"b", 500}, {"b", 9000}} {
		tr.count(s.track, s.pos)
	}
	if tr.Songs != 3 { // a, b, b again on repeat
		t.Errorf("songs = %d, want 3", tr.Songs)
	}
}

func TestBudget(t *testing.T) {
	shuffle := Settings{Shuffle: true, TurnSongs: 5}
	cases := []struct {
		src  Source
		s    Settings
		want int
	}{
		{Source{URI: "spotify:track:x"}, shuffle, 1},
		{Source{URI: "spotify:album:x", Tracks: 3}, shuffle, 3},
		{Source{URI: "spotify:playlist:x", Tracks: 300}, shuffle, 5},
		{Source{URI: "spotify:playlist:x", Tracks: 300}, Settings{}, 300},
		{Source{URI: "spotify:artist:x"}, Settings{}, defaultTurnSongs},
	}
	for _, c := range cases {
		if got := budget(c.src, c.s); got != c.want {
			t.Errorf("budget(%v, %+v) = %d, want %d", c.src, c.s, got, c.want)
		}
	}
}

func TestNext(t *testing.T) {
	srcs := []Source{{URI: "a"}, {URI: "b"}, {URI: "c"}}
	if got := next(srcs, "c", false); got != 0 {
		t.Errorf("in order after the last: %d, want 0", got)
	}
	if got := next(srcs, "gone", false); got != 0 {
		t.Errorf("unknown current: %d, want 0", got)
	}
	for range 50 {
		if got := next(srcs, "b", true); got == 1 || got < 0 || got > 2 {
			t.Fatalf("shuffle picked %d", got)
		}
	}
	if got := next(srcs[:1], "a", true); got != 0 {
		t.Errorf("single source: %d", got)
	}
}

func TestMigrate(t *testing.T) {
	s := Settings{ContextURI: "spotify:playlist:x", ContextName: "Mix"}
	s.migrate()
	if len(s.Sources) != 1 || s.Sources[0].Name != "Mix" || s.ContextURI != "" || !s.Shuffle {
		t.Errorf("migrate: %+v", s)
	}
	s = Settings{Sources: []Source{}}
	s.migrate()
	if s.Shuffle {
		t.Error("migrate changed a queue that already existed")
	}
}
