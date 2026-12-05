package main

import (
	"math"
	"math/rand/v2"
	"slices"
	"strings"
)

// defaultQueuedSongs is how long a queued entry of unknown size (an artist)
// plays before ghost moves on.
const (
	defaultQueuedSongs = 10
	maxSourceTracks    = 100_000
)

// turn is what ghost is playing: its context, or an entry from the queue, and
// how many songs of it have started on our device.
type turn struct {
	Src       Source
	Queued    bool
	Pool      bool   // one song drawn from the pool
	Track     string // mixed pool: the one song this turn plays
	Songs     int
	lastTrack string
	lastPos   int
}

// count notes the track on our device and reports whether a new song started:
// a different track, or the same one starting over (repeat).
func (t *turn) count(track string, pos int) bool {
	if track == "" {
		return false
	}
	started := track != t.lastTrack || pos+5000 < t.lastPos
	if started {
		t.Songs++
	}
	t.lastTrack, t.lastPos = track, pos
	return started
}

// budget is how many songs a queued entry plays before it leaves the queue,
// the way Spotify plays queued songs once each.
func budget(src Source) int {
	switch {
	case strings.HasPrefix(src.URI, "spotify:track:"):
		return 1
	case src.Tracks > 0:
		return src.Tracks
	}
	return defaultQueuedSongs
}

// pick draws a pool source, weighted by its size, so every song in the pool is
// about equally likely. An empty pool is Liked Songs.
func pick(pool []Source, intn func(int) int) Source {
	total := 0
	for _, p := range pool {
		b := budget(p)
		if b <= 0 {
			continue
		}
		if total > math.MaxInt-b {
			return Source{}
		}
		total += b
	}
	if total <= 0 {
		return Source{}
	}
	n := intn(total)
	for _, p := range pool {
		if n -= budget(p); n < 0 {
			return p
		}
	}
	return pool[len(pool)-1]
}

// nextTurn is what ghost should start now.
func nextTurn(s Settings) turn {
	if s.pooled() {
		return turn{Src: pick(s.Pool, rand.IntN), Pool: true}
	}
	src, queued := head(s)
	return turn{Src: src, Queued: queued}
}

// head is what ghost should play now in classic mode: the first queued entry,
// else the context.
func head(s Settings) (Source, bool) {
	if len(s.Queue) > 0 {
		return s.Queue[0], true
	}
	return s.Context, false
}

// present reports whether a turn's source is still the context or queued.
func present(s Settings, t turn) bool {
	if t.Pool != s.pooled() {
		return false
	}
	if t.Pool {
		if len(s.Pool) == 0 {
			return t.Src.URI == ""
		}
		return slices.ContainsFunc(s.Pool, func(p Source) bool { return p.URI == t.Src.URI })
	}
	if !t.Queued {
		return t.Src.URI == s.Context.URI
	}
	for _, q := range s.Queue {
		if q.URI == t.Src.URI {
			return true
		}
	}
	return false
}

// contextURI is what Soloist plays for a source.
func contextURI(src Source, userID string) string {
	if src.URI == "" {
		return "spotify:user:" + userID + ":collection"
	}
	return src.URI
}
