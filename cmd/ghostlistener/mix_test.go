package main

import (
	"context"
	"errors"
	"testing"
	"time"
)

type stubTrackReader struct {
	fn func(ctx context.Context, uri string) ([]string, error)
}

func (s stubTrackReader) Tracks(ctx context.Context, uri string) ([]string, error) {
	return s.fn(ctx, uri)
}

func TestMixerDedicatedTimeoutAndPreserveOnCancel(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	m := &mixer{now: func() time.Time { return now }, loadTimeout: 50 * time.Millisecond}
	set := Settings{
		Mode: "pool",
		Pool: []Source{
			{URI: "spotify:playlist:p1", Name: "P1"},
			{URI: "spotify:playlist:p2", Name: "P2"},
		},
	}

	// Initial full load succeeds with both sources and receives a dedicated deadline.
	var sawDeadline bool
	full := stubTrackReader{fn: func(ctx context.Context, uri string) ([]string, error) {
		if _, ok := ctx.Deadline(); ok {
			sawDeadline = true
		}
		switch uri {
		case "spotify:playlist:p1":
			return []string{"spotify:track:t1", "spotify:track:t2"}, nil
		default:
			return []string{"spotify:track:t3"}, nil
		}
	}}
	if _, ok := m.draw(context.Background(), full, set); !ok {
		t.Fatal("initial draw failed")
	}
	if !sawDeadline {
		t.Fatal("expected mixer refresh to set a dedicated context deadline")
	}
	if len(m.all) != 3 || !m.complete || m.ttl != mixRefresh {
		t.Fatalf("after full load: len=%d complete=%v ttl=%v", len(m.all), m.complete, m.ttl)
	}

	// Advance past mixRefresh, then cancel during refresh after first source.
	// Prior complete m.all (3 tracks) must be preserved with short retry TTL.
	now = now.Add(mixRefresh + time.Minute)
	cancelCtx, cancel := context.WithCancel(context.Background())
	cancelledReader := stubTrackReader{fn: func(ctx context.Context, uri string) ([]string, error) {
		if uri == "spotify:playlist:p1" {
			cancel()
			return []string{"spotify:track:t1"}, nil
		}
		return nil, ctx.Err()
	}}
	if _, ok := m.draw(cancelCtx, cancelledReader, set); !ok {
		t.Fatal("draw on cancelled refresh should fall back to preserved m.all")
	}
	if len(m.all) != 3 {
		t.Fatalf("cancelled refresh clobbered prior m.all: got len %d, want 3", len(m.all))
	}
	if m.ttl != mixRetryRefresh {
		t.Fatalf("cancelled refresh ttl = %v, want %v", m.ttl, mixRetryRefresh)
	}
}

func TestMixerPartialFailureUsesShortRetryTTL(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	m := &mixer{now: func() time.Time { return now }}
	set := Settings{
		Mode: "pool",
		Pool: []Source{
			{URI: "spotify:playlist:p1", Name: "P1"},
			{URI: "spotify:playlist:p2", Name: "P2"},
		},
	}

	calls := 0
	p2OK := false
	reader := stubTrackReader{fn: func(ctx context.Context, uri string) ([]string, error) {
		calls++
		if uri == "spotify:playlist:p1" {
			return []string{"spotify:track:t1"}, nil
		}
		if !p2OK {
			return nil, errors.New("temporary error")
		}
		return []string{"spotify:track:t2"}, nil
	}}

	if _, ok := m.draw(context.Background(), reader, set); !ok {
		t.Fatal("partial load should still draw from available source")
	}
	if len(m.all) != 1 || m.ttl != mixRetryRefresh || m.complete {
		t.Fatalf("after partial load: len=%d ttl=%v complete=%v", len(m.all), m.ttl, m.complete)
	}

	// Within retry TTL, no reload happens.
	calls = 0
	now = now.Add(mixRetryRefresh / 2)
	if _, ok := m.draw(context.Background(), reader, set); !ok || calls != 0 {
		t.Fatalf("unexpected reload within retry TTL: ok=%v calls=%d", ok, calls)
	}

	// Past retry TTL, pool reloads and upgrades to full mixRefresh TTL.
	p2OK = true
	now = now.Add(mixRetryRefresh)
	if _, ok := m.draw(context.Background(), reader, set); !ok {
		t.Fatal("retry load failed")
	}
	if len(m.all) != 2 || m.ttl != mixRefresh || !m.complete {
		t.Fatalf("after recovered load: len=%d ttl=%v complete=%v", len(m.all), m.ttl, m.complete)
	}
}

func TestMixerDeduplicatesAndAvoidsConsecutiveRepeats(t *testing.T) {
	m := &mixer{}
	set := Settings{
		Mode: "pool",
		Pool: []Source{
			{URI: "spotify:playlist:p1", Name: "P1"},
			{URI: "spotify:playlist:p2", Name: "P2"},
		},
	}
	reader := stubTrackReader{fn: func(ctx context.Context, uri string) ([]string, error) {
		switch uri {
		case "spotify:playlist:p1":
			return []string{"spotify:track:a", "spotify:track:b", "spotify:track:a"}, nil
		default:
			return []string{"spotify:track:b", "spotify:track:a"}, nil
		}
	}}

	prev := ""
	for i := 0; i < 40; i++ {
		song, ok := m.draw(context.Background(), reader, set)
		if !ok {
			t.Fatalf("draw %d failed", i)
		}
		if len(m.all) != 2 {
			t.Fatalf("expected deduplicated pool of 2 songs, got %d", len(m.all))
		}
		if song.Track == prev {
			t.Fatalf("draw %d repeated consecutive track %q", i, prev)
		}
		prev = song.Track
	}
}
