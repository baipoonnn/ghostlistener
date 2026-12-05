package main

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"strings"
	"time"
)

// trackReader is the subset of Music that mixer needs to load a pool's tracks.
type trackReader interface {
	Tracks(ctx context.Context, uri string) ([]string, error)
}

// mixer turns the pool into one shuffled list of all its songs, through the
// music connection, and hands them out one at a time. Each song is played on
// its own with the next already in Soloist's queue, so they follow on without
// a gap. Without the music connection the pool falls back to drawing a source
// per song (nextTurn).
type mixer struct {
	key         string // the pool it was built from
	built       time.Time
	ttl         time.Duration
	complete    bool
	all         []mixSong
	bag         []mixSong // what's left of this round, in shuffled order
	last        string    // last track URI drawn, to avoid back-to-back repeats across reshuffles
	now         func() time.Time
	loadTimeout time.Duration
}

type mixSong struct {
	Track string
	Src   Source
}

const (
	// mixRefresh is how often a complete pool is read again, for playlist edits.
	mixRefresh = time.Hour
	// mixRetryRefresh is the shorter TTL used when any source failed to load.
	mixRetryRefresh = 2 * time.Minute
	// mixLoadTimeout bounds a full pool refresh independently of the poll tick.
	mixLoadTimeout = 45 * time.Second
)

func (m *mixer) currentTime() time.Time {
	if m.now != nil {
		return m.now()
	}
	return time.Now()
}

func (m *mixer) timeout() time.Duration {
	if m.loadTimeout > 0 {
		return m.loadTimeout
	}
	return mixLoadTimeout
}

func poolSources(s Settings) []Source {
	if len(s.Pool) == 0 {
		return []Source{{Name: "Liked Songs"}}
	}
	return s.Pool
}

// draw returns the next song of the pool. ok is false when the songs can't be
// read, so the caller falls back to drawing a source.
func (m *mixer) draw(ctx context.Context, music trackReader, s Settings) (mixSong, bool) {
	srcs := poolSources(s)
	var key []string
	for _, src := range srcs {
		key = append(key, src.URI)
	}
	now := m.currentTime()
	ttl := m.ttl
	if ttl == 0 {
		ttl = mixRefresh
	}
	if k := strings.Join(key, ","); k != m.key || now.Sub(m.built) > ttl || len(m.all) == 0 {
		loadCtx, cancel := context.WithTimeout(ctx, m.timeout())
		defer cancel()
		var all []mixSong
		seen := make(map[string]struct{})
		var failed, cancelled bool
		for _, src := range srcs {
			tracks, err := music.Tracks(loadCtx, src.URI)
			if err != nil {
				slog.Warn("reading pool songs failed", "source", src.Name, "err", err)
				if loadCtx.Err() != nil {
					cancelled = true
					break
				}
				failed = true
				continue
			}
			for _, t := range tracks {
				if _, dup := seen[t]; dup {
					continue
				}
				seen[t] = struct{}{}
				all = append(all, mixSong{Track: t, Src: src})
			}
		}
		switch {
		case cancelled:
			if k == m.key && len(m.all) > 0 {
				m.built, m.ttl = now, mixRetryRefresh
			} else {
				return mixSong{}, false
			}
		case len(all) == 0:
			if k == m.key && len(m.all) > 0 {
				m.built, m.ttl = now, mixRetryRefresh
			} else {
				return mixSong{}, false
			}
		default:
			m.key, m.built, m.all, m.bag = k, now, all, nil
			if failed {
				m.ttl, m.complete = mixRetryRefresh, false
			} else {
				m.ttl, m.complete = mixRefresh, true
			}
			slog.Info("pool mixed", "sources", len(srcs), "songs", len(all), "partial", failed)
		}
	}
	if len(m.bag) == 0 {
		// Every song once per round, like shuffling one big playlist.
		m.bag = append([]mixSong(nil), m.all...)
		rand.Shuffle(len(m.bag), func(i, j int) { m.bag[i], m.bag[j] = m.bag[j], m.bag[i] })
		// draw pops from the end of m.bag, so avoid placing m.last there.
		if end := len(m.bag) - 1; end > 0 && m.bag[end].Track == m.last {
			m.bag[0], m.bag[end] = m.bag[end], m.bag[0]
		}
	}
	n := len(m.bag) - 1
	song := m.bag[n]
	m.bag = m.bag[:n]
	m.last = song.Track
	return song, true
}
