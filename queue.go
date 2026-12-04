package main

import "strings"

// defaultQueuedSongs is how long a queued entry of unknown size (an artist)
// plays before ghost moves on.
const defaultQueuedSongs = 10

// turn is what ghost is playing: its context, or an entry from the queue, and
// how many songs of it have started on our device.
type turn struct {
	Src       Source
	Queued    bool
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

// head is what ghost should play now: the first queued entry, else the context.
func head(s Settings) (Source, bool) {
	if len(s.Queue) > 0 {
		return s.Queue[0], true
	}
	return s.Context, false
}

// present reports whether a turn's source is still the context or queued.
func present(s Settings, t turn) bool {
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
