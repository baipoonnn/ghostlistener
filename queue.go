package main

import (
	"math/rand/v2"
	"slices"
	"strings"
)

// defaultTurnSongs is the turn length for a source of unknown size, and the
// default number of songs per turn while shuffling.
const defaultTurnSongs = 10

// turn is ghost's place in its queue: which source is playing and how many
// songs of it have started on our device.
type turn struct {
	URI       string
	Songs     int
	lastTrack string
	lastPos   int
}

// count notes the track on our device. A new track, or the same one starting
// over (repeat), is one more song.
func (t *turn) count(track string, pos int) {
	if track == "" {
		return
	}
	if track != t.lastTrack || pos+5000 < t.lastPos {
		t.Songs++
	}
	t.lastTrack, t.lastPos = track, pos
}

// budget is how many songs a source plays before ghost moves to the next one.
func budget(src Source, s Settings) int {
	if strings.HasPrefix(src.URI, "spotify:track:") {
		return 1
	}
	n := src.Tracks
	if n <= 0 {
		n = defaultTurnSongs
	}
	if s.Shuffle && s.TurnSongs > 0 {
		n = min(n, s.TurnSongs)
	}
	return n
}

// queue is the sources ghost plays; Liked Songs when none are chosen.
func queue(s Settings) []Source {
	if len(s.Sources) == 0 {
		return []Source{{URI: "", Name: "Liked Songs"}}
	}
	return s.Sources
}

// next returns the index of the source after cur: the following one in
// order, or any other one at random while shuffling.
func next(srcs []Source, cur string, shuffle bool) int {
	i := slices.IndexFunc(srcs, func(s Source) bool { return s.URI == cur })
	if len(srcs) <= 1 {
		return 0
	}
	if shuffle {
		if i < 0 {
			return rand.IntN(len(srcs))
		}
		j := rand.IntN(len(srcs) - 1)
		if j >= i {
			j++
		}
		return j
	}
	return (i + 1) % len(srcs)
}

// contextURI is what Soloist plays for a source.
func contextURI(src Source, userID string) string {
	if src.URI == "" {
		return "spotify:user:" + userID + ":collection"
	}
	return src.URI
}
