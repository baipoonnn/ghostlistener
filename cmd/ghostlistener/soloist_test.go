package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestSoloistHandlePositionZeroAndNil(t *testing.T) {
	s := newSoloist("")
	now := time.Unix(1_700_000_010, 0)

	// 1. Valid positive timestamp sets PositionAt and extrapolates.
	s.handle(context.Background(), []byte(`{
		"type": "playback_state",
		"status": "playing",
		"position": {"position_ms": 10000, "timestamp_ms": 1700000000000, "speed": 1.0}
	}`))
	st := s.Snapshot()
	if st.PositionAt.IsZero() {
		t.Fatal("expected non-zero PositionAt for positive timestamp_ms")
	}
	if got := st.Position(now); got != 20000 {
		t.Fatalf("Position(now) = %d, want 20000", got)
	}

	// 2. TimestampMS == 0 leaves PositionAt zero so Position(now) returns PositionMS, not ~56 years.
	s.handle(context.Background(), []byte(`{
		"type": "playback_state",
		"status": "playing",
		"position": {"position_ms": 12345, "timestamp_ms": 0, "speed": 1.0}
	}`))
	st = s.Snapshot()
	if !st.PositionAt.IsZero() {
		t.Fatalf("PositionAt = %v, want zero time for timestamp_ms=0", st.PositionAt)
	}
	if got := st.Position(now); got != 12345 {
		t.Fatalf("Position(now) with timestamp_ms=0 = %d, want 12345", got)
	}

	// 3. Position == nil clears stale position fields from prior event.
	s.handle(context.Background(), []byte(`{
		"type": "playback_state",
		"status": "paused"
	}`))
	st = s.Snapshot()
	if st.PositionMS != 0 || !st.PositionAt.IsZero() || st.Speed != 0 {
		t.Fatalf("position fields not cleared when ev.Position == nil: %+v", st)
	}
}

func TestSoloistRunResetsBackoffAfterConnect(t *testing.T) {
	var calls atomic.Int32
	var mu sync.Mutex
	var times []time.Time
	doneConnecting := make(chan struct{}, 1)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		mu.Lock()
		times = append(times, time.Now())
		mu.Unlock()
		// First 3 attempts fail handshake (backoff grows: 10ms -> 20ms -> 40ms -> 80ms).
		if n <= 3 {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		// Immediately close the first successful session so Run reconnects; on the
		// second successful session, signal completion.
		if n == 4 {
			c.Close(websocket.StatusGoingAway, "restart")
			return
		}
		select {
		case doneConnecting <- struct{}{}:
		default:
		}
		<-r.Context().Done()
		c.CloseNow()
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	s := newSoloist(wsURL)
	s.baseBackoff = 15 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan struct{})
	go func() {
		defer close(runDone)
		s.Run(ctx)
	}()

	select {
	case <-doneConnecting:
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for reconnect after successful session (calls=%d)", calls.Load())
	}
	cancel()
	<-runDone

	mu.Lock()
	defer mu.Unlock()
	if len(times) < 5 {
		t.Fatalf("expected >= 5 dial attempts, got %d", len(times))
	}
	// Gap before attempt 4 (after 3 failures) was 4*base (~60ms); gap between
	// attempt 4 (connected) and attempt 5 must have reset back to ~1*base (15ms),
	// well under 8*base (120ms) and shorter than the un-reset gap.
	gapAfterFailures := times[3].Sub(times[2])
	gapAfterConnect := times[4].Sub(times[3])
	if gapAfterConnect >= gapAfterFailures {
		t.Fatalf("backoff did not reset after connect: gapAfterFailures=%v, gapAfterConnect=%v", gapAfterFailures, gapAfterConnect)
	}
}

func TestSoloistReportsItsDeviceName(t *testing.T) {
	s := newSoloist("")
	// What Soloist sends first on connect, before anyone has paired it.
	s.handle(context.Background(), []byte(`{"type":"auth_state","logged_in":false,"is_active":false,"device_name":"living-room"}`))
	if got := s.Snapshot().DeviceName; got != "living-room" {
		t.Fatalf("DeviceName = %q, want living-room", got)
	}
	// Later events without the field keep the name.
	s.handle(context.Background(), []byte(`{"type":"playback_state","status":"paused"}`))
	if got := s.Snapshot().DeviceName; got != "living-room" {
		t.Fatalf("DeviceName after playback_state = %q, want living-room", got)
	}
}
