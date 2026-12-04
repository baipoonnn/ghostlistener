package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Token struct {
	Access  string    `json:"access"`
	Refresh string    `json:"refresh"`
	Expiry  time.Time `json:"expiry"`
}

// Source is something ghost can play: a playlist, album, artist or song.
// URI "" means Liked Songs.
type Source struct {
	URI    string `json:"uri"`
	Name   string `json:"name"`
	Image  string `json:"image,omitempty"`
	Tracks int    `json:"tracks,omitempty"` // size when known; how long a queued entry plays
}

type Settings struct {
	Enabled      bool `json:"enabled"`
	GraceMinutes int  `json:"grace_minutes"`
	// Like Spotify: ghost plays from Context (zero value: Liked Songs) on repeat.
	// Queue entries play first, in order, and each leaves the queue once played.
	Context Source   `json:"context"`
	Queue   []Source `json:"queue"`
	Shuffle bool     `json:"shuffle"` // shuffle the songs within what ghost plays
	// Mode "pool" mixes every song of the Pool's sources instead: each song is
	// drawn from a random source, weighted by size. "" or "classic" is the above.
	Mode string   `json:"mode"`
	Pool []Source `json:"pool"`

	// Older layouts, moved into Context and Queue on load.
	Sources      []Source `json:"sources,omitempty"`
	ContextURI   string   `json:"context_uri,omitempty"`
	ContextName  string   `json:"context_name,omitempty"`
	ContextImage string   `json:"context_image,omitempty"`
}

// migrate moves settings saved by older versions into Context and Queue.
func (s *Settings) migrate() {
	if s.Queue == nil {
		switch {
		case len(s.Sources) > 0:
			s.Context, s.Queue = s.Sources[0], s.Sources[1:]
		case s.Sources == nil: // before any queue, ghost always shuffled
			s.Shuffle = true
			s.Context = Source{URI: s.ContextURI, Name: s.ContextName, Image: s.ContextImage}
		}
		if s.Queue == nil {
			s.Queue = []Source{}
		}
	}
	if s.Pool == nil {
		s.Pool = []Source{}
	}
	s.Sources, s.ContextURI, s.ContextName, s.ContextImage = nil, "", "", ""
}

func (s Settings) pooled() bool { return s.Mode == "pool" }

// State is everything that must survive a restart, except the play log.
type State struct {
	UserID     string      `json:"user_id"`
	Token      Token       `json:"token"`
	Settings   Settings    `json:"settings"`
	SessionKey []byte      `json:"session_key"`     // signs dashboard cookies
	Music      *MusicCreds `json:"music,omitempty"` // the music connection's login
}

// Play is one track seen playing, on any of the user's devices.
type Play struct {
	StartedAt  time.Time `json:"started_at"`
	TrackURI   string    `json:"track_uri"`
	Name       string    `json:"name"`
	Artists    string    `json:"artists"`
	DurationMS int       `json:"duration_ms"`
	PlayedMS   int       `json:"played_ms"`
	Device     string    `json:"device"`
	AFKMS      int       `json:"afk_ms"` // part of PlayedMS that played on our device
	AFK        bool      `json:"afk"`    // AFKMS alone was enough to count the stream
}

// One JSON file plus an append-only JSONL log; move to SQLite if
// stats queries over a year of plays get slow or multi-account needs it.
type Store struct {
	mu  sync.Mutex
	dir string
	st  State
	// Change counters, so open dashboards know to reload (reset on restart).
	rev, plays int64
}

// Revs returns how often the state and the play log have changed.
func (s *Store) Revs() (state, plays int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rev, s.plays
}

func openStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &Store{dir: dir}
	b, err := os.ReadFile(s.statePath())
	switch {
	case errors.Is(err, fs.ErrNotExist):
		s.st.Settings = Settings{Enabled: true, GraceMinutes: 5}
	case err != nil:
		return nil, err
	default:
		if err := json.Unmarshal(b, &s.st); err != nil {
			return nil, err
		}
	}
	s.st.Settings.migrate()
	if len(s.st.SessionKey) == 0 {
		s.st.SessionKey = make([]byte, 32)
		rand.Read(s.st.SessionKey)
		if err := s.save(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *Store) statePath() string { return filepath.Join(s.dir, "state.json") }

func (s *Store) Get() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.st
}

// Update changes the state and writes it to disk before returning.
func (s *Store) Update(fn func(*State)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.st)
	s.rev++
	return s.save()
}

// save writes to a temp file and renames it, so a crash never leaves half a file.
func (s *Store) save() error {
	b, err := json.MarshalIndent(s.st, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.statePath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.statePath())
}

func (s *Store) AppendPlay(p Play) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := os.OpenFile(filepath.Join(s.dir, "plays.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	s.plays++
	return json.NewEncoder(f).Encode(p)
}
