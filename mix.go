package main

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"strings"
	"time"
)

// mixer turns the pool into one shuffled list of all its songs, through the
// music connection, and hands them out one at a time. Each song is played on
// its own with the next already in Soloist's queue, so they follow on without
// a gap. Without the music connection the pool falls back to drawing a source
// per song (nextTurn).
type mixer struct {
	key   string // the pool it was built from
	built time.Time
	all   []mixSong
	bag   []mixSong // what's left of this round, in shuffled order
}

type mixSong struct {
	Track string
	Src   Source
}

// mixRefresh is how often the songs are read again, for playlist edits.
const mixRefresh = time.Hour

func poolSources(s Settings) []Source {
	if len(s.Pool) == 0 {
		return []Source{{Name: "Liked Songs"}}
	}
	return s.Pool
}

// draw returns the next song of the pool. ok is false when the songs can't be
// read, so the caller falls back to drawing a source.
func (m *mixer) draw(ctx context.Context, music *Music, s Settings) (mixSong, bool) {
	srcs := poolSources(s)
	var key []string
	for _, src := range srcs {
		key = append(key, src.URI)
	}
	if k := strings.Join(key, ","); k != m.key || time.Since(m.built) > mixRefresh || len(m.all) == 0 {
		var all []mixSong
		for _, src := range srcs {
			tracks, err := music.Tracks(ctx, src.URI)
			if err != nil {
				slog.Warn("reading pool songs failed", "source", src.Name, "err", err)
				continue
			}
			for _, t := range tracks {
				all = append(all, mixSong{Track: t, Src: src})
			}
		}
		if len(all) == 0 {
			return mixSong{}, false
		}
		m.key, m.built, m.all, m.bag = k, time.Now(), all, nil
		slog.Info("pool mixed", "sources", len(srcs), "songs", len(all))
	}
	if len(m.bag) == 0 {
		// Every song once per round, like shuffling one big playlist.
		m.bag = append([]mixSong(nil), m.all...)
		rand.Shuffle(len(m.bag), func(i, j int) { m.bag[i], m.bag[j] = m.bag[j], m.bag[i] })
	}
	n := len(m.bag) - 1
	song := m.bag[n]
	m.bag = m.bag[:n]
	return song, true
}
