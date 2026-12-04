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

type Settings struct {
	Enabled      bool   `json:"enabled"`
	ContextURI   string `json:"context_uri"` // playlist, album or artist; empty means Liked Songs
	GraceMinutes int    `json:"grace_minutes"`
	// Shown on the dashboard, since albums and artists are not in the playlist list.
	ContextName  string `json:"context_name,omitempty"`
	ContextImage string `json:"context_image,omitempty"`
}

// State is everything that must survive a restart, except the play log.
type State struct {
	UserID     string   `json:"user_id"`
	Token      Token    `json:"token"`
	Settings   Settings `json:"settings"`
	SessionKey []byte   `json:"session_key"` // signs dashboard cookies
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
	return json.NewEncoder(f).Encode(p)
}
