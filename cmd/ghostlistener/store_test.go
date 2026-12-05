package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStoreUpdateCopyOnWriteOnFailure(t *testing.T) {
	dir := t.TempDir()
	s, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Update(func(st *State) {
		st.UserID = "alice"
		st.Settings.GraceMinutes = 10
		st.Settings.Queue = []Source{{URI: "spotify:playlist:1111111111111111111111", Name: "Orig"}}
		st.Music = &MusicCreds{Username: "alice", Data: []byte("abc"), DeviceID: "dev1"}
	}); err != nil {
		t.Fatal(err)
	}
	revBefore, _ := s.Revs()

	// Make saving fail by pointing store.dir to a nonexistent directory.
	s.dir = filepath.Join(dir, "missing", "dir")
	err = s.Update(func(st *State) {
		st.UserID = "bob"
		st.Settings.GraceMinutes = 99
		st.Settings.Queue[0].Name = "Mutated"
		st.Music.Username = "bob"
		st.Music.Data[0] = 'z'
	})
	if err == nil {
		t.Fatal("expected Update to fail when directory is missing")
	}

	got := s.Get()
	revAfter, _ := s.Revs()
	if revAfter != revBefore {
		t.Fatalf("rev changed on failed Update: got %d, want %d", revAfter, revBefore)
	}
	if got.UserID != "alice" || got.Settings.GraceMinutes != 10 || got.Settings.Queue[0].Name != "Orig" {
		t.Fatalf("in-memory state mutated on failed Update: %+v", got)
	}
	if got.Music == nil || got.Music.Username != "alice" || string(got.Music.Data) != "abc" {
		t.Fatalf("in-memory Music mutated on failed Update: %+v", got.Music)
	}
}

func TestWriteFileAtomicLeavesNoTempsAndValidJSON(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "playlists.json")
	for i := range 5 {
		payload, err := json.Marshal([]PlaylistOption{{URI: "", Name: "Liked Songs", TrackCount: i}})
		if err != nil {
			t.Fatal(err)
		}
		if err := writeFileAtomic(target, payload, 0o600); err != nil {
			t.Fatalf("writeFileAtomic(%d): %v", i, err)
		}
		b, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		var decoded []PlaylistOption
		if err := json.Unmarshal(b, &decoded); err != nil || len(decoded) != 1 || decoded[0].TrackCount != i {
			t.Fatalf("read back %q: err=%v decoded=%+v", string(b), err, decoded)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("leftover temp file: %s", e.Name())
		}
	}
}
