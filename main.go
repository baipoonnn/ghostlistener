package main

import (
	"context"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

func main() {
	cfg, err := loadConfig(os.Getenv)
	if err != nil {
		fmt.Fprintln(os.Stderr, "config error:\n"+err.Error())
		os.Exit(2)
	}
	store, err := openStore(cfg.StateDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "state error:", err)
		os.Exit(1)
	}
	api := newAPI(cfg, store)
	sol := newSoloist(cfg.SoloistWS)
	auth := &Auth{cfg: cfg, store: store, api: api}
	ctl := &controller{cfg: cfg, store: store, api: api, sol: sol}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go sol.Run(ctx)
	go ctl.run(ctx)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { home(w, auth.user(r)) })
	mux.HandleFunc("GET /login", auth.login)
	mux.HandleFunc("GET /callback", auth.callback)
	mux.HandleFunc("GET /logout", auth.logout)
	h := &apiHandlers{store: store, api: api, ctl: ctl}
	mux.HandleFunc("GET /api/status", auth.require(h.status))
	mux.HandleFunc("GET /api/settings", auth.require(h.getSettings))
	mux.HandleFunc("PUT /api/settings", auth.require(h.putSettings))
	mux.HandleFunc("GET /api/playlists", auth.require(h.playlists))
	mux.HandleFunc("GET /api/stats", auth.require(h.stats))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok\n")) })

	// Refuses cross-site non-GET requests (CSRF) using Sec-Fetch-Site / Origin.
	handler := http.NewCrossOriginProtection().Handler(mux)
	srv := &http.Server{Addr: cfg.Listen, Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(sctx)
	}()
	slog.Info("ghostlistener listening", "addr", cfg.Listen, "url", cfg.BaseURL)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		slog.Error("http server stopped", "err", err)
		os.Exit(1)
	}
}

// home is a placeholder until the Phase 2 dashboard.
func home(w http.ResponseWriter, user string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	body := `<p><a href="/login">Sign in with Spotify</a></p>`
	if user != "" {
		body = `<p>Signed in as ` + html.EscapeString(user) + `.</p><p><a href="/api/status">Status</a> · <a href="/logout">Sign out</a></p>`
	}
	fmt.Fprint(w, `<!doctype html><meta name="viewport" content="width=device-width"><title>ghostlistener</title><h1>ghostlistener</h1>`+body)
}

// Status is what the dashboard shows. It never contains tokens.
type Status struct {
	Mode      Mode         `json:"mode"`
	StartsIn  int          `json:"starts_in_seconds,omitempty"`
	Device    string       `json:"remote_device,omitempty"`
	Track     string       `json:"remote_track,omitempty"`
	Playing   bool         `json:"remote_playing"`
	Ours      SoloistState `json:"soloist"`
	LastError string       `json:"last_error,omitempty"`
	UpdatedAt time.Time    `json:"updated_at"`
}

const ModeNotLinked Mode = "not_linked"

type controller struct {
	cfg   Config
	store *Store
	api   *API
	sol   *Soloist

	mu     sync.Mutex
	status Status
	mem    Memory
	tr     tracker
}

func (c *controller) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.status
}

func (c *controller) run(ctx context.Context) {
	t := time.NewTicker(c.cfg.Poll)
	defer t.Stop()
	for {
		c.tick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (c *controller) tick(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, c.cfg.Poll)
	defer cancel()
	now := time.Now()
	st := c.store.Get()
	s := Status{Ours: c.sol.Snapshot(), UpdatedAt: now}
	defer func() {
		c.mu.Lock()
		c.status = s
		c.mu.Unlock()
	}()
	if st.Token.Refresh == "" {
		s.Mode = ModeNotLinked
		return
	}

	remote, err := c.api.Player(ctx)
	if err != nil {
		s.LastError = err.Error()
		slog.Warn("reading player state failed", "err", err)
	} else {
		if p := c.tr.observe(now, remote, c.cfg.DeviceName); p != nil {
			if err := c.store.AppendPlay(*p); err != nil {
				slog.Error("saving play failed", "err", err)
			}
		}
		if remote != nil {
			s.Device, s.Playing = remote.Device.Name, remote.IsPlaying
			if remote.Item != nil {
				s.Track = remote.Item.Name + " · " + remote.Item.ArtistNames()
			}
		}
	}

	c.mu.Lock()
	d := decide(Observation{
		Now: now, Settings: st.Settings, Remote: remote, RemoteErr: err != nil,
		Ours: s.Ours, OurDevice: c.cfg.DeviceName,
	}, &c.mem)
	c.mu.Unlock()
	s.Mode, s.StartsIn = d.Mode, int(d.StartsIn.Seconds())

	if d.Pause {
		if err := c.sol.Pause(ctx); err != nil {
			s.LastError = "pause: " + err.Error()
		}
	}
	if d.Start {
		if err := c.start(ctx, st); err != nil {
			s.LastError = "start: " + err.Error()
			slog.Warn("taking over playback failed", "err", err)
		}
	}
}

// start plays the chosen playlist (or Liked Songs) on Soloist, shuffled and repeating.
func (c *controller) start(ctx context.Context, st State) error {
	uri := st.Settings.ContextURI
	if uri == "" {
		uri = "spotify:user:" + st.UserID + ":collection"
	}
	slog.Info("taking over playback", "context", uri)
	if err := c.sol.Activate(ctx); err != nil {
		return err
	}
	if err := c.sol.Play(ctx, uri); err != nil {
		return err
	}
	if err := c.sol.ShuffleRepeat(ctx); err != nil {
		return err
	}
	// Play starts at the context's first track even with shuffle on, which
	// would give that one track a stream on every takeover. Skip to a random one.
	return c.sol.SkipNext(ctx)
}
