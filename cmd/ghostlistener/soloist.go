package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// SoloistState is what the local Soloist player last reported.
type SoloistState struct {
	Connected  bool      `json:"connected"`
	LoggedIn   bool      `json:"logged_in"`
	Active     bool      `json:"active"`
	Status     string    `json:"status"` // playing, paused, ...
	TrackURI   string    `json:"track_uri"`
	TrackName  string    `json:"track_name"`
	Artists    string    `json:"artists"`
	DurationMS int       `json:"duration_ms"`
	PositionMS int       `json:"position_ms"`
	PositionAt time.Time `json:"position_at"`
	Speed      float64   `json:"speed"`
	Shuffle    bool      `json:"shuffle"`
	Repeat     string    `json:"repeat"`        // off, context, track; "" until known
	Smart      bool      `json:"smart_shuffle"` // Smart Shuffle, set from a phone
	ContextURI string    `json:"context_uri"`   // what Soloist plays from
	DeviceName string    `json:"device_name"`   // Soloist's name in Spotify; "" until it says
}

// Position estimates the current playback position from the last report.
func (s SoloistState) Position(now time.Time) int {
	if s.Status != "playing" || s.PositionAt.IsZero() {
		return s.PositionMS
	}
	return s.PositionMS + int(float64(now.Sub(s.PositionAt).Milliseconds())*s.Speed)
}

// Soloist keeps a WebSocket open to Soloist's local API and reconnects on loss.
// The API has no authentication, so it must only ever listen on loopback.
type Soloist struct {
	url         string
	baseBackoff time.Duration // optional test override; defaults to 1s

	mu    sync.Mutex
	conn  *websocket.Conn
	state SoloistState
}

func newSoloist(url string) *Soloist { return &Soloist{url: url} }

func (s *Soloist) Snapshot() SoloistState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// soloistWarnAfter is how long Soloist may stay unreachable before the log
// says what to check.
const soloistWarnAfter = 30 * time.Second

// Run connects and reads events until ctx ends, reconnecting with backoff.
func (s *Soloist) Run(ctx context.Context) {
	base := s.baseBackoff
	if base <= 0 {
		base = time.Second
	}
	backoff := base
	// Soloist often starts after ghostlistener (it downloads itself first), so a
	// refused connection is normal for a while. Log once while waiting, and say
	// what to check only when it lasts.
	var downSince time.Time
	warned := false
	for ctx.Err() == nil {
		connected, err := s.session(ctx)
		s.mu.Lock()
		s.conn, s.state = nil, SoloistState{}
		s.mu.Unlock()
		if ctx.Err() != nil {
			return
		}
		switch {
		case connected:
			backoff, downSince, warned = base, time.Now(), false
			slog.Warn("soloist connection lost; reconnecting", "err", err)
		case downSince.IsZero():
			downSince = time.Now()
			slog.Info("waiting for soloist", "url", s.url)
		case !warned && time.Since(downSince) >= soloistWarnAfter:
			warned = true
			slog.Warn("can't reach soloist. Check that the soloist container is running "+
				"(docker compose logs soloist) and that both containers use host networking, "+
				"or that SOLOIST_WS points to it", "url", s.url, "err", err)
		}
		if !sleepCtx(ctx, backoff) {
			return
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

func (s *Soloist) session(ctx context.Context) (bool, error) {
	dialCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	conn, _, err := websocket.Dial(dialCtx, s.url, nil)
	cancel()
	if err != nil {
		return false, err
	}
	defer conn.CloseNow()
	conn.SetReadLimit(1 << 20)
	s.mu.Lock()
	s.conn, s.state.Connected = conn, true
	s.mu.Unlock()
	slog.Info("soloist connected", "url", s.url)

	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return true, err
		}
		s.handle(ctx, data)
	}
}

type wsEntity struct {
	URI         string `json:"uri"`
	Decorations struct {
		Identity struct {
			Name string `json:"name"`
		} `json:"identity"`
		Creators []struct {
			Entity struct {
				Decorations struct {
					Identity struct {
						Name string `json:"name"`
					} `json:"identity"`
				} `json:"decorations"`
			} `json:"entity"`
		} `json:"creators"`
		Playback struct {
			DurationMS int `json:"duration_ms"`
		} `json:"playback"`
	} `json:"decorations"`
}

type wsEvent struct {
	Type     string `json:"type"`
	LoggedIn *bool  `json:"logged_in"`
	IsActive *bool  `json:"is_active"`
	// Soloist sends its --device-name with auth_state on connect.
	DeviceName string    `json:"device_name"`
	Status     string    `json:"status"`
	Item       *wsEntity `json:"item"`
	Context    *struct {
		URI string `json:"uri"`
	} `json:"context"`
	Position *struct {
		PositionMS  int     `json:"position_ms"`
		TimestampMS int64   `json:"timestamp_ms"`
		Speed       float64 `json:"speed"`
	} `json:"position"`
	Options *struct {
		Shuffle bool   `json:"shuffle"`
		Repeat  string `json:"repeat"`
		Modes   struct {
			ContextEnhancement string `json:"context_enhancement"`
		} `json:"modes"`
	} `json:"options"`
	Message string `json:"message"`
}

func (s *Soloist) handle(ctx context.Context, data []byte) {
	var ev wsEvent
	if err := json.Unmarshal(data, &ev); err != nil {
		slog.Warn("soloist sent invalid json", "err", err)
		return
	}
	s.mu.Lock()
	st := &s.state
	if ev.LoggedIn != nil {
		st.LoggedIn = *ev.LoggedIn
	}
	if ev.IsActive != nil {
		st.Active = *ev.IsActive
	}
	if ev.DeviceName != "" {
		st.DeviceName = ev.DeviceName
	}
	switch ev.Type {
	case "playback_state":
		st.LoggedIn = true
		st.Status = ev.Status
		st.TrackURI, st.TrackName, st.Artists, st.DurationMS = "", "", "", 0
		if it := ev.Item; it != nil {
			st.TrackURI, st.TrackName = it.URI, it.Decorations.Identity.Name
			st.DurationMS = it.Decorations.Playback.DurationMS
			var names []string
			for _, c := range it.Decorations.Creators {
				names = append(names, c.Entity.Decorations.Identity.Name)
			}
			st.Artists = strings.Join(names, ", ")
		}
		st.PositionMS, st.PositionAt, st.Speed = 0, time.Time{}, 0
		if p := ev.Position; p != nil {
			st.PositionMS, st.Speed = p.PositionMS, p.Speed
			if p.TimestampMS > 0 {
				st.PositionAt = time.UnixMilli(p.TimestampMS)
			}
		}
		st.ContextURI = ""
		if ev.Context != nil {
			st.ContextURI = ev.Context.URI
		}
		if o := ev.Options; o != nil {
			st.Shuffle, st.Repeat = o.Shuffle, o.Repeat
			st.Smart = o.Modes.ContextEnhancement != "" && o.Modes.ContextEnhancement != "NONE"
		}
	}
	s.mu.Unlock()

	switch {
	case ev.Type == "playback_state" || ev.Type == "auth_state" && ev.LoggedIn != nil && !*ev.LoggedIn:
	case ev.Message != "":
		slog.Warn("soloist", "event", ev.Type, "message", ev.Message)
	default:
		// Any other change (track, status, device, position): ask for the full
		// state instead of patching it field by field.
		if err := s.send(ctx, map[string]any{"command": "get_state"}); err != nil {
			slog.Warn("soloist get_state failed", "err", err)
		}
	}
}

var (
	errSoloistDown            = errors.New("soloist is not connected")
	errSoloistActivateTimeout = errors.New("soloist did not become the active device within 10 s")
)

func (s *Soloist) send(ctx context.Context, cmd map[string]any) error {
	s.mu.Lock()
	conn := s.conn
	s.mu.Unlock()
	if conn == nil {
		return errSoloistDown
	}
	cmd["type"] = "command"
	b, _ := json.Marshal(cmd)
	wctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return conn.Write(wctx, websocket.MessageText, b)
}

// Activate makes Soloist the active Spotify Connect device and waits until it
// reports so. Soloist ignores play while another device is active.
func (s *Soloist) Activate(ctx context.Context) error {
	if s.Snapshot().Active {
		return nil
	}
	if err := s.send(ctx, map[string]any{"command": "activate"}); err != nil {
		return err
	}
	for range 50 {
		if !sleepCtx(ctx, 200*time.Millisecond) {
			return ctx.Err()
		}
		if s.Snapshot().Active {
			return nil
		}
	}
	return errSoloistActivateTimeout
}

func (s *Soloist) Play(ctx context.Context, uri string) error {
	return s.send(ctx, map[string]any{"command": "play", "uri": uri})
}

func (s *Soloist) SkipNext(ctx context.Context) error {
	return s.send(ctx, map[string]any{"command": "skip_next"})
}

// AddToQueue puts one song next in Soloist's queue.
func (s *Soloist) AddToQueue(ctx context.Context, track string) error {
	return s.send(ctx, map[string]any{"command": "add_to_queue", "uri": track})
}

func (s *Soloist) Pause(ctx context.Context) error {
	return s.send(ctx, map[string]any{"command": "pause"})
}

func (s *Soloist) SetShuffle(ctx context.Context, on bool) error {
	return s.send(ctx, map[string]any{"command": "set_shuffle", "enabled": on})
}

// Repeat turns on context repeat, so a source never runs out mid-turn.
func (s *Soloist) Repeat(ctx context.Context) error {
	return s.send(ctx, map[string]any{"command": "set_repeat_context", "enabled": true})
}
