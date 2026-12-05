package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

func main() {
	cfg, err := loadConfig(os.Getenv)
	if err != nil {
		fmt.Fprintln(os.Stderr, formatConfigError(err))
		os.Exit(2)
	}
	store, err := openStore(cfg.StateDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, formatStateError(cfg.StateDir, err))
		os.Exit(1)
	}
	api := newAPI(cfg, store)
	sol := newSoloist(cfg.SoloistWS)
	auth := &Auth{cfg: cfg, store: store, api: api}
	music := newMusic(store)
	ctl := &controller{cfg: cfg, store: store, api: api, sol: sol, music: music}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go sol.Run(ctx)
	go music.Start(ctx)
	go ctl.run(ctx)
	var upd *updates // nil: never checks
	if cfg.UpdateCheck && version != "dev" {
		upd = newUpdates()
	}

	handler := routes(auth, &apiHandlers{store: store, api: api, ctl: ctl, music: music, updates: upd})
	srv := newHTTPServer(cfg.Listen, handler)
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(sctx)
	}()
	slog.Info("ghostlistener listening", "addr", cfg.Listen, "url", cfg.BaseURL, "redirect_uri", cfg.RedirectURI(), "version", version)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintln(os.Stderr, formatListenError(cfg.Listen, err))
		slog.Error("http server stopped", "addr", cfg.Listen, "err", err)
		os.Exit(1)
	}
}

func formatConfigError(err error) string {
	var b strings.Builder
	b.WriteString("ghostlistener cannot start because the configuration is invalid:")
	for _, line := range strings.Split(strings.TrimSpace(err.Error()), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			b.WriteString("\n- ")
			b.WriteString(line)
		}
	}
	return b.String()
}

func formatStateError(dir string, err error) string {
	low := strings.ToLower(err.Error())
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	switch {
	case errors.Is(err, fs.ErrPermission) || strings.Contains(low, "permission denied") || strings.Contains(low, "access is denied"):
		return fmt.Sprintf(
			"Cannot read or write the state folder %q (%v).\nIn Docker or Podman, ghostlistener runs as UID 65532. Make the mounted folder writable by UID 65532 (for example: chown -R 65532:65532 <folder>), use a named volume, or in rootless Podman set UserNS=keep-id:uid=65532,gid=65532 and add :Z to the volume if SELinux is enabled.",
			dir, err,
		)
	case strings.Contains(low, "read-only file system"):
		return fmt.Sprintf(
			"Cannot write to the state folder %q because the volume is mounted read-only (%v).\nRemove :ro from the /data volume mount in your Docker or Podman config.",
			dir, err,
		)
	case errors.As(err, &syntaxErr) || errors.As(err, &typeErr):
		return fmt.Sprintf(
			"State file %q contains invalid JSON (%v).\nFix the JSON syntax or move the file aside and restart ghostlistener, then sign in with Spotify again.",
			filepath.Join(dir, "state.json"), err,
		)
	default:
		return fmt.Sprintf(
			"Cannot open the state folder %q: %v.\nCheck GHOST_STATE_DIR and your volume mount.",
			dir, err,
		)
	}
}

func formatListenError(addr string, err error) string {
	low := strings.ToLower(err.Error())
	switch {
	case strings.Contains(low, "address already in use") || strings.Contains(low, "only one usage of each socket address"):
		return fmt.Sprintf(
			"Cannot start the web server on %s because that port is already in use.\nStop the other process using it, or set GHOST_PORT to a free port (for example 4468) and add http://127.0.0.1:<that port>/callback to your Spotify app's redirect URIs.",
			addr,
		)
	case errors.Is(err, fs.ErrPermission) || strings.Contains(low, "permission denied") || strings.Contains(low, "access is denied"):
		return fmt.Sprintf(
			"Permission denied while binding to %s.\nPorts below 1024 require elevated privileges. Set GHOST_PORT to a port above 1024 (such as 4467) and put a reverse proxy in front of it.",
			addr,
		)
	case strings.Contains(low, "cannot assign requested address") || strings.Contains(low, "requested address is not valid"):
		return fmt.Sprintf(
			"Cannot bind to %s because that IP address is not available on this host.\nSet GHOST_LISTEN to 127.0.0.1:<port> or 0.0.0.0:<port>.",
			addr,
		)
	default:
		return fmt.Sprintf(
			"Cannot start the web server on %s: %v.\nCheck GHOST_LISTEN in your configuration.",
			addr, err,
		)
	}
}

func newHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

func routes(auth *Auth, h *apiHandlers) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /", uiHandler())
	mux.HandleFunc("GET /login", auth.limit(auth.login))
	mux.HandleFunc("GET /callback", auth.limit(auth.callback))
	mux.HandleFunc("POST /logout", auth.require(auth.logout))
	mux.HandleFunc("GET /api/status", auth.require(h.status))
	mux.HandleFunc("GET /api/settings", auth.require(h.getSettings))
	mux.HandleFunc("PUT /api/settings", auth.require(h.putSettings))
	mux.HandleFunc("GET /api/playlists", auth.require(h.playlists))
	mux.HandleFunc("GET /api/search", auth.require(h.search))
	mux.HandleFunc("GET /api/artists/{id}", auth.require(h.artist))
	mux.HandleFunc("GET /api/albums/{id}", auth.require(h.album))
	mux.HandleFunc("GET /api/playlists/{id}", auth.require(h.playlist))
	mux.HandleFunc("GET /api/music", auth.require(h.musicStatus))
	mux.HandleFunc("POST /api/music/pair", auth.require(h.musicPair))
	mux.HandleFunc("DELETE /api/music", auth.require(h.musicUnlink))
	mux.HandleFunc("GET /api/stats", auth.require(h.stats))
	mux.HandleFunc("GET /api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "no such API endpoint")
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok\n")) })

	// Refuses cross-site non-GET requests (CSRF) using Sec-Fetch-Site / Origin.
	return securityHeaders(auth, http.NewCrossOriginProtection().Handler(mux))
}

func securityHeaders(auth *Auth, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		if r.URL.Path == "/callback" {
			h.Set("Referrer-Policy", "no-referrer")
		} else {
			h.Set("Referrer-Policy", "same-origin")
		}
		if auth.secure() {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		switch r.URL.Path {
		case "/login", "/callback", "/logout":
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

// Status is what the dashboard shows. It never contains tokens.
type Status struct {
	Mode             Mode         `json:"mode"`
	StartsIn         int          `json:"starts_in_seconds,omitempty"`
	Device           string       `json:"remote_device,omitempty"`
	RemoteDeviceType string       `json:"remote_device_type,omitempty"`
	Track            string       `json:"remote_track,omitempty"`
	RemoteTrackName  string       `json:"remote_track_name,omitempty"`
	RemoteArtists    string       `json:"remote_artists,omitempty"`
	RemoteAlbum      string       `json:"remote_album,omitempty"`
	RemoteAlbumArt   string       `json:"remote_album_art,omitempty"`
	RemoteProgressMS int          `json:"remote_progress_ms,omitempty"`
	RemoteDurationMS int          `json:"remote_duration_ms,omitempty"`
	Playing          bool         `json:"remote_playing"`
	Ours             SoloistState `json:"soloist"`
	OurName          string       `json:"device_name"` // Soloist's name in Spotify's device list
	AccountID        string       `json:"account_id,omitempty"`
	PollSeconds      int          `json:"poll_seconds"`
	LastError        string       `json:"last_error,omitempty"`
	Turn             *TurnStatus  `json:"turn,omitempty"`        // ghost's place in its queue
	SettingsRev      int64        `json:"settings_rev"`          // changes when settings (or tokens) are saved
	PlaysRev         int64        `json:"plays_rev"`             // changes when a play is logged
	Music            MusicStatus  `json:"music"`                 // the music connection
	Update           *Update      `json:"update,omitempty"`      // a newer release, if any
	Version          string       `json:"version"`               // the running build, such as v1.2.3 or dev
	VersionURL       string       `json:"version_url,omitempty"` // its release notes
	UpdatedAt        time.Time    `json:"updated_at"`
}

const ModeNotLinked Mode = "not_linked"

type TurnStatus struct {
	URI    string `json:"uri"`
	Queued bool   `json:"queued"`          // playing a queue entry, not the context
	Song   int    `json:"song"`            // songs started so far
	Songs  int    `json:"songs,omitempty"` // a queue entry's length; the context has none
	Pool   bool   `json:"pool"`            // drawn from the pool
}

type controller struct {
	cfg   Config
	store *Store
	api   *API
	sol   *Soloist

	mu     sync.Mutex
	status Status
	mem    Memory
	tr     tracker

	turn     turn
	started  bool // turn is set
	fixedMix bool // shuffle was corrected last tick
	music    *Music
	mix      mixer
	upNext   *turn // mixed pool: the song waiting in Soloist's queue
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

func (c *controller) opTimeout() time.Duration {
	return max(c.cfg.Poll, 15*time.Second)
}

func (c *controller) tick(ctx context.Context) {
	now := time.Now()
	st := c.store.Get()
	ours := c.sol.Snapshot()
	// Soloist reports its own name; the setting only covers the moment before it does.
	ourName := cmp.Or(ours.DeviceName, c.cfg.DeviceName)
	s := Status{
		Ours:        ours,
		OurName:     ourName,
		AccountID:   st.UserID,
		PollSeconds: int(c.cfg.Poll.Seconds()),
		UpdatedAt:   now,
	}
	defer func() {
		c.mu.Lock()
		c.status = s
		c.mu.Unlock()
	}()
	if st.Token.Refresh == "" || !slices.Contains(c.cfg.AllowedUsers, st.UserID) {
		s.Mode = ModeNotLinked
		s.AccountID = ""
		return
	}

	pCtx, pCancel := context.WithTimeout(ctx, c.cfg.Poll)
	remote, err := c.api.Player(pCtx)
	pCancel()
	if err != nil {
		s.LastError = friendlyError(err)
		slog.Warn("reading player state failed", "err", err)
	} else {
		if p := c.tr.observe(now, remote, ourName); p != nil {
			if err := c.store.AppendPlay(*p); err != nil {
				slog.Error("saving play failed", "err", err)
			}
		}
		if remote != nil {
			s.Device, s.RemoteDeviceType, s.Playing = remote.Device.Name, remote.Device.Type, remote.IsPlaying
			s.RemoteProgressMS = remote.ProgressMS
			if remote.Item != nil {
				s.RemoteTrackName = remote.Item.Name
				s.RemoteArtists = remote.Item.ArtistNames()
				s.RemoteAlbum = remote.Item.Album.Name
				s.RemoteAlbumArt = remote.Item.ImageURL()
				s.RemoteDurationMS = remote.Item.DurationMS
				s.Track = s.RemoteTrackName + " · " + s.RemoteArtists
			}
		}
	}

	c.mu.Lock()
	d := decide(Observation{
		Now: now, Settings: st.Settings, Remote: remote, RemoteErr: err != nil,
		Ours: s.Ours, OurDevice: ourName,
	}, &c.mem)
	c.mu.Unlock()
	s.Mode, s.StartsIn = d.Mode, int(d.StartsIn.Seconds())

	if d.Pause {
		pauseCtx, pauseCancel := context.WithTimeout(ctx, c.opTimeout())
		err := c.sol.Pause(pauseCtx)
		pauseCancel()
		if err != nil {
			s.LastError = "Could not pause the player. " + friendlyError(err)
		}
	}
	// After a restart ghost may already be playing but has lost its place in
	// the queue, so it starts again from the head.
	startedNow := d.Start || d.Mode == ModeAFK && !c.started
	if startedNow {
		if err := c.start(ctx, st.UserID, st.Settings, c.next(ctx, st.Settings)); err != nil {
			s.LastError = "Could not start playback. " + friendlyError(err)
			slog.Warn("taking over playback failed", "err", err)
		}
	}
	// Not in the tick that started: its snapshot still shows the old song.
	if d.Mode == ModeAFK && c.started && !startedNow {
		c.advance(ctx, st, &s, now)
	}
	if d.Mode != ModeAFK && d.Mode != ModeUnknown && !startedNow {
		c.started = false
		c.turn = turn{}
		c.upNext = nil
		c.fixedMix = false
	}
	if d.Mode == ModeAFK && c.started {
		s.Turn = &TurnStatus{URI: c.turn.Src.URI, Queued: c.turn.Queued, Song: max(c.turn.Songs, 0)}
		if c.turn.Queued {
			s.Turn.Songs = budget(c.turn.Src)
		}
		s.Turn.Pool = c.turn.Pool
	}
}

// advance follows Spotify's rules while ghost plays: a queued entry leaves the
// queue once its songs have played; a newly queued entry starts when the
// current song ends; and a new context, or a removed queue entry, takes effect
// at once.
func (c *controller) advance(ctx context.Context, st State, s *Status, now time.Time) {
	set := st.Settings
	// Only the dashboard decides how ghost plays: undo shuffle, Smart Shuffle
	// or repeat changes made from a phone. Plain shuffle also ends Smart Shuffle.
	if o := s.Ours; o.Repeat != "" {
		if c.turn.Track == "" {
			wrongMix := o.Shuffle != mix(set) || o.Smart
			if wrongMix && c.fixedMix {
				// Soloist can ignore shuffle-on once shuffle was turned off mid-
				// playlist (seen live); playing the source again applies it.
				c.fixedMix = false
				if err := c.start(ctx, st.UserID, set, c.turn); err != nil {
					s.LastError = "Could not update shuffle. " + friendlyError(err)
				}
				return
			}
			if wrongMix {
				opCtx, opCancel := context.WithTimeout(ctx, c.opTimeout())
				c.sol.SetShuffle(opCtx, mix(set))
				opCancel()
			}
			c.fixedMix = wrongMix
		} else {
			c.fixedMix = false
		}
		if o.Repeat != "context" {
			opCtx, opCancel := context.WithTimeout(ctx, c.opTimeout())
			c.sol.Repeat(opCtx)
			opCancel()
		}
	}
	if c.turn.Track != "" && present(set, c.turn) {
		c.advanceMix(ctx, st, s, now)
		return
	}
	newSong := c.turn.count(s.Ours.TrackURI, s.Ours.Position(now))
	want, queued := head(set)
	switch {
	case !present(set, c.turn):
	case c.turn.Pool:
		if c.turn.Songs <= 1 { // pool mode draws again for every song
			return
		}
	case c.turn.Queued && c.turn.Songs > budget(c.turn.Src):
		set = c.pop(c.turn.Src.URI)
	case newSong && (want.URI != c.turn.Src.URI || queued != c.turn.Queued):
	default:
		return
	}
	if err := c.start(ctx, st.UserID, set, c.next(ctx, set)); err != nil {
		s.LastError = "Could not switch to the next item. " + friendlyError(err)
		slog.Warn("moving to the next source failed", "err", err)
	}
}

// pop removes a played entry from the front of the queue and returns the settings after.
func (c *controller) pop(uri string) Settings {
	var out Settings
	err := c.store.Update(func(st *State) {
		if q := st.Settings.Queue; len(q) > 0 && q[0].URI == uri {
			st.Settings.Queue = slices.Clone(q[1:])
		}
		out = st.Settings
	})
	if err != nil {
		slog.Error("saving the queue failed", "err", err)
	}
	return out
}

// mix is the shuffle ghost plays with: pool mode always shuffles, so each
// draw lands on a random song of its source.
func mix(s Settings) bool { return s.Shuffle || s.pooled() }

// start plays a turn's source on Soloist: the context on repeat, a queue
// entry, or a pool draw.
func (c *controller) start(ctx context.Context, userID string, set Settings, t turn) error {
	opCtx, opCancel := context.WithTimeout(ctx, c.opTimeout())
	defer opCancel()
	src, shuffle := t.Src, mix(set)
	uri := contextURI(src, userID)
	slog.Info("taking over playback", "context", uri, "name", src.Name, "queued", t.Queued, "pool", t.Pool)
	if err := c.sol.Activate(opCtx); err != nil {
		return err
	}
	// Shuffle goes first: set before play, Soloist starts on a random song.
	// Set after, it starts on the first song, and skipping on from there
	// always lands on the same second song (seen live).
	if err := c.sol.SetShuffle(opCtx, shuffle); err != nil {
		return err
	}
	ours := c.sol.Snapshot()
	if t.Track != "" {
		// A mixed pool song plays on its own, with the next one queued behind it.
		uri = t.Track
		if err := c.sol.Play(opCtx, uri); err != nil {
			return err
		}
		c.queueNext(ctx, set)
	} else if t.Pool && ours.ContextURI == uri && ours.Status == "playing" {
		// Playing the same source again resumes its last song; the next
		// shuffled song is the random pick.
		if err := c.sol.SkipNext(opCtx); err != nil {
			return err
		}
	} else if err := c.sol.Play(opCtx, uri); err != nil {
		return err
	}
	if err := c.sol.Repeat(opCtx); err != nil {
		return err
	}
	if t.Track == "" {
		c.upNext = nil
	}
	if !c.started || t.Pool || src.URI != c.turn.Src.URI || t.Queued != c.turn.Queued {
		// Count from the next tick: by then Soloist has moved to the new song,
		// even when it is the same track it was playing before.
		c.turn = turn{Src: src, Queued: t.Queued, Pool: t.Pool, Track: t.Track}
	}
	c.started = true
	return nil
}

// next is the turn to start: in pool mode with the music connection, one song
// of the mixed pool; otherwise what nextTurn draws.
func (c *controller) next(ctx context.Context, set Settings) turn {
	t := nextTurn(set)
	if t.Pool && c.music != nil && c.music.Status().Linked {
		if song, ok := c.mix.draw(ctx, c.music, set); ok {
			t.Src, t.Track = song.Src, song.Track
		}
	}
	return t
}

// queueNext draws the following song and puts it in Soloist's queue.
func (c *controller) queueNext(ctx context.Context, set Settings) {
	t := c.next(ctx, set)
	if t.Track == "" {
		c.upNext = nil
		return
	}
	opCtx, opCancel := context.WithTimeout(ctx, c.opTimeout())
	defer opCancel()
	if err := c.sol.AddToQueue(opCtx, t.Track); err != nil {
		slog.Warn("queueing the next pool song failed", "err", err)
		c.upNext = nil
		return
	}
	c.upNext = &t
}

// advanceMix follows a mixed pool: when the queued song starts it becomes the
// turn and another is queued. If the queue runs dry instead (the queued song
// was lost), Soloist falls back to its context, the one song the chain was
// started with, on repeat; then the next song is played directly.
func (c *controller) advanceMix(ctx context.Context, st State, s *Status, now time.Time) {
	track, pos := s.Ours.TrackURI, s.Ours.Position(now)
	dry := track == c.turn.Track || track == s.Ours.ContextURI || c.upNext == nil
	switch {
	case c.upNext != nil && track == c.upNext.Track:
		if track == c.turn.Track && (!c.turn.count(track, pos) || c.turn.Songs <= 1) {
			return
		}
		t := *c.upNext
		t.Songs, t.lastTrack, t.lastPos = 1, track, pos
		c.turn = t
		c.queueNext(ctx, st.Settings)
	case c.turn.count(track, pos) && dry && c.turn.Songs > 1:
		if err := c.start(ctx, st.UserID, st.Settings, c.next(ctx, st.Settings)); err != nil {
			s.LastError = "Could not play the next pool song. " + friendlyError(err)
		}
	}
}
