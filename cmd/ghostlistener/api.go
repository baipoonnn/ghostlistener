package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// writeJSON sends v as JSON. Errors are sent as {"error": "..."}.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

var (
	sourceURIPattern = regexp.MustCompile(`^spotify:((playlist|album|artist|track):[A-Za-z0-9]{22}|user:[A-Za-z0-9._-]+:collection)$`)
	spotifyID        = regexp.MustCompile(`^[A-Za-z0-9]{22}$`)
)

// validate returns a message for the first invalid field, or "".
func (s Settings) validate() string {
	switch {
	case s.GraceMinutes < 1 || s.GraceMinutes > 120:
		return "grace_minutes must be between 1 and 120"
	case s.Mode != "" && s.Mode != "classic" && s.Mode != "pool":
		return "mode must be classic or pool"
	case len(s.Queue) > 50 || len(s.Pool) > 50:
		return "the queue and the pool hold at most 50 entries each"
	case strings.HasPrefix(s.Context.URI, "spotify:track:"):
		return "ghost plays from a playlist, album or artist, not a single song"
	}
	if msg := s.Context.validate(); msg != "" {
		return "context: " + msg
	}
	for name, list := range map[string][]Source{"queue": s.Queue, "pool": s.Pool} {
		seen := map[string]bool{}
		for _, src := range list {
			if msg := src.validate(); msg != "" {
				return name + ": " + msg
			}
			if seen[src.URI] {
				return "the " + name + " has the same entry twice"
			}
			seen[src.URI] = true
		}
	}
	return ""
}

func (src Source) validate() string {
	switch {
	case src.URI != "" && !sourceURIPattern.MatchString(src.URI):
		return "must be a Spotify playlist, album, artist or song URI, or empty for Liked Songs"
	case utf8.RuneCountInString(src.Name) > 200:
		return "names must be at most 200 characters"
	case len(src.Image) > 500 || src.Image != "" && !strings.HasPrefix(src.Image, "https://"):
		return "images must be https URLs"
	case src.Tracks < 0:
		return "track counts can't be negative"
	case src.Tracks > maxSourceTracks:
		return "track counts must be at most 100000"
	}
	return ""
}

type apiHandlers struct {
	store   *Store
	api     *API
	ctl     *controller
	music   *Music
	updates *updates

	// Unbounded, but it only holds top tracks and artists ever shown.
	art sync.Map // "track:<uri>" or "artist:<name>" -> artRef
}

type artRef struct{ URI, Image string }

// lookup finds a top track's cover, or an artist's photo and URI by name (the
// play log only has names). Results, misses included, are kept for later.
func (h *apiHandlers) lookup(ctx context.Context, c *CountItem, artist bool) {
	key := "track:" + c.URI
	if artist {
		key = "artist:" + c.Name
	}
	if v, ok := h.art.Load(key); ok {
		ref := v.(artRef)
		c.URI, c.Image = cmp.Or(c.URI, ref.URI), ref.Image
		return
	}
	var ref artRef
	if artist {
		r, err := h.api.Search(ctx, `artist:"`+c.Name+`"`, "artist")
		if err != nil {
			return // try again next time
		}
		for _, a := range r.Artists.Items {
			if a != nil && strings.EqualFold(a.Name, c.Name) {
				ref = artRef{a.URI, midImage(a.Images)}
				break
			}
		}
	} else if id, ok := strings.CutPrefix(c.URI, "spotify:track:"); ok {
		t, err := h.api.Track(ctx, id)
		if err != nil {
			return
		}
		ref = artRef{c.URI, midImage(t.Album.Images)}
	}
	h.art.Store(key, ref)
	c.URI, c.Image = cmp.Or(c.URI, ref.URI), ref.Image
}

func (h *apiHandlers) status(w http.ResponseWriter, r *http.Request) {
	s := h.ctl.Status()
	s.SettingsRev, s.PlaysRev = h.store.Revs()
	s.Music = h.music.Status()
	h.updates.Refresh()
	s.Update = h.updates.Latest()
	s.Version, s.VersionURL = version, releaseURL(version)
	writeJSON(w, http.StatusOK, s)
}

func (h *apiHandlers) getSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.store.Get().Settings)
}

func (h *apiHandlers) putSettings(w http.ResponseWriter, r *http.Request) {
	var s Settings
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusBadRequest, "Request is too large (limit is 128 KB). Remove some items from your queue or pool and try again.")
			return
		}
		writeError(w, http.StatusBadRequest, "Could not read those settings. Reload the page and try again.")
		return
	}
	if s.Queue == nil {
		s.Queue = []Source{}
	}
	if s.Pool == nil {
		s.Pool = []Source{}
	}
	s.Sources, s.ContextURI, s.ContextName, s.ContextImage = nil, "", "", "" // older layouts
	if msg := s.validate(); msg != "" {
		writeError(w, http.StatusUnprocessableEntity, msg)
		return
	}
	if err := h.store.Update(func(st *State) { st.Settings = s }); err != nil {
		slog.Error("saving settings failed", "err", err)
		writeError(w, http.StatusInternalServerError, "Could not save your settings to disk. Check that the server's data folder is writable and has free space.")
		return
	}
	slog.Info("settings changed", "enabled", s.Enabled, "context", s.Context.URI, "queued", len(s.Queue), "shuffle", s.Shuffle, "grace_minutes", s.GraceMinutes)
	writeJSON(w, http.StatusOK, s)
}

// PlaylistOption is one choice in the dashboard's playlist picker.
type PlaylistOption struct {
	URI        string `json:"uri"` // "" means Liked Songs
	Name       string `json:"name"`
	Image      string `json:"image,omitempty"`
	TrackCount int    `json:"track_count,omitempty"`
	Owner      string `json:"owner,omitempty"`
}

func (h *apiHandlers) playlists(w http.ResponseWriter, r *http.Request) {
	// The Web API first, as spotifast does: it gives covers (mosaics too) and
	// owner names. The music connection fills in when it refuses.
	cache := filepath.Join(h.store.dir, "playlists.json")
	lists, err := h.api.Playlists(r.Context())
	if errors.Is(err, errNotLinked) {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil && h.music.Status().Linked {
		out, merr := h.musicLibrary(r.Context(), cache)
		if merr == nil {
			writeJSON(w, http.StatusOK, out)
			return
		}
		slog.Warn("music library failed", "err", merr)
	}
	if err != nil {
		// Serve the last list that worked: Spotify can refuse this for hours.
		if b, rerr := os.ReadFile(cache); rerr == nil {
			slog.Warn("listing playlists failed, serving the saved list", "err", err)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			w.Write(b)
			return
		}
		slog.Warn("listing playlists failed", "err", err)
		writeError(w, http.StatusBadGateway, friendlyError(err))
		return
	}
	out := []PlaylistOption{{URI: "", Name: "Liked Songs"}}
	for _, p := range lists {
		o := PlaylistOption{
			URI:        p.URI,
			Name:       p.Name,
			TrackCount: p.Items.Total,
			Owner:      p.Owner.DisplayName,
		}
		if len(p.Images) > 0 {
			o.Image = p.Images[0].URL
		}
		out = append(out, o)
	}
	if b, err := json.Marshal(out); err == nil {
		if err := writeFileAtomic(cache, b, 0o600); err != nil {
			slog.Warn("saving playlist cache failed", "err", err)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *apiHandlers) stats(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("days")
	days, err := strconv.Atoi(q)
	switch {
	case q == "year":
		days = thisYear
	case err != nil || days < 1 || days > 366:
		days = 30
	}
	st, err := h.store.Stats(days)
	if err != nil {
		slog.Error("reading play log failed", "err", err)
		writeError(w, http.StatusInternalServerError, "Could not read your play history from disk. Check the server's data folder permissions.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	for i := range st.TopTracks {
		wg.Go(func() { h.lookup(ctx, &st.TopTracks[i], false) })
	}
	for i := range st.TopArtists {
		wg.Go(func() { h.lookup(ctx, &st.TopArtists[i], true) })
	}
	wg.Wait()
	writeJSON(w, http.StatusOK, st)
}

// SearchItem is one search hit, shaped for the dashboard.
type SearchItem struct {
	URI    string `json:"uri"`
	Name   string `json:"name"`
	Detail string `json:"detail,omitempty"`
	Image  string `json:"image,omitempty"`
	// Songs only: ghost plays whole contexts, so picking a song plays its album.
	AlbumURI   string `json:"album_uri,omitempty"`
	AlbumName  string `json:"album_name,omitempty"`
	AlbumImage string `json:"album_image,omitempty"`
	DurationMS int    `json:"duration_ms,omitempty"`
	Tracks     int    `json:"tracks,omitempty"` // albums and playlists: how many songs
}

func trackItem(t *Track) SearchItem {
	img := midImage(t.Album.Images)
	return SearchItem{
		URI: t.URI, Name: t.Name, Detail: t.ArtistNames(), Image: img,
		AlbumURI: t.Album.URI, AlbumName: t.Album.Name, AlbumImage: img, DurationMS: t.DurationMS,
	}
}

func albumItem(a *Album) SearchItem {
	detail := artistNames(a.Artists)
	if len(a.ReleaseDate) >= 4 {
		detail = a.ReleaseDate[:4] + " · " + detail
	}
	return SearchItem{URI: a.URI, Name: a.Name, Detail: detail, Image: midImage(a.Images), Tracks: a.TotalTracks}
}

type SearchResults struct {
	Tracks    []SearchItem `json:"tracks"`
	Artists   []SearchItem `json:"artists"`
	Albums    []SearchItem `json:"albums"`
	Playlists []SearchItem `json:"playlists"`
}

func toSearchResults(r *SearchResponse) SearchResults {
	out := SearchResults{Tracks: []SearchItem{}, Artists: []SearchItem{}, Albums: []SearchItem{}, Playlists: []SearchItem{}}
	for _, t := range r.Tracks.Items {
		if t != nil {
			out.Tracks = append(out.Tracks, trackItem(t))
		}
	}
	for _, a := range r.Artists.Items {
		if a != nil {
			out.Artists = append(out.Artists, SearchItem{URI: a.URI, Name: a.Name, Detail: "Artist", Image: midImage(a.Images)})
		}
	}
	for _, a := range r.Albums.Items {
		if a != nil {
			out.Albums = append(out.Albums, albumItem(a))
		}
	}
	for _, p := range r.Playlists.Items {
		if p != nil {
			out.Playlists = append(out.Playlists, SearchItem{
				URI: p.URI, Name: p.Name, Detail: "By " + p.Owner.DisplayName, Image: midImage(p.Images), Tracks: p.Items.Total,
			})
		}
	}
	return out
}

func (h *apiHandlers) search(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" || utf8.RuneCountInString(q) > 200 {
		writeError(w, http.StatusBadRequest, "q must be 1 to 200 characters")
		return
	}
	res, err := h.api.Search(r.Context(), q, "track,artist,album,playlist")
	if upstream(w, err, "Spotify search failed, try again") {
		return
	}
	writeJSON(w, http.StatusOK, toSearchResults(res))
}

// upstream answers for a failed Spotify call and reports whether it did.
func upstream(w http.ResponseWriter, err error, msg string) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, errNotLinked):
		writeError(w, http.StatusConflict, friendlyError(err))
	case errors.Is(err, context.Canceled):
		// The browser gave up on it (a newer search, say): nothing to report.
	default:
		slog.Warn(msg, "err", err)
		var apiErr *spotifyAPIError
		var oauthErr *spotifyOAuthError
		if errors.As(err, &apiErr) || errors.As(err, &oauthErr) {
			writeError(w, http.StatusBadGateway, friendlyError(err))
		} else {
			writeError(w, http.StatusBadGateway, msg)
		}
	}
	return true
}

type ArtistPage struct {
	Artist  SearchItem   `json:"artist"`
	Popular []SearchItem `json:"popular"`
	Albums  []SearchItem `json:"albums"`
	Singles []SearchItem `json:"singles"`
}

func (h *apiHandlers) artist(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !spotifyID.MatchString(id) {
		writeError(w, http.StatusBadRequest, "not a Spotify artist ID")
		return
	}
	ar, err := h.api.Artist(r.Context(), id)
	if upstream(w, err, "Spotify did not return that artist, try again") {
		return
	}
	albums, err := h.api.ArtistAlbums(r.Context(), id)
	if upstream(w, err, "Spotify did not return that artist's releases, try again") {
		return
	}
	page := ArtistPage{
		Artist:  SearchItem{URI: ar.URI, Name: ar.Name, Detail: "Artist", Image: midImage(ar.Images)},
		Popular: []SearchItem{}, Albums: []SearchItem{}, Singles: []SearchItem{},
	}
	for _, al := range albums {
		switch {
		case al == nil:
		case al.AlbumType == "single":
			page.Singles = append(page.Singles, albumItem(al))
		default:
			page.Albums = append(page.Albums, albumItem(al))
		}
	}
	// Spotify no longer gives apps an artist's top tracks, but its search ranks
	// by popularity, so the artist's best matches stand in for them.
	q := `artist:"` + strings.ReplaceAll(ar.Name, `"`, "") + `"`
	if res, err := h.api.Search(r.Context(), q, "track"); err != nil {
		slog.Warn("popular tracks search failed", "err", err)
	} else {
		for _, t := range res.Tracks.Items {
			if t != nil && slices.ContainsFunc(t.Artists, func(a Artist) bool { return a.URI == ar.URI }) {
				page.Popular = append(page.Popular, trackItem(t))
			}
		}
	}
	writeJSON(w, http.StatusOK, page)
}

type AlbumPage struct {
	Album  SearchItem   `json:"album"`
	Tracks []SearchItem `json:"tracks"`
}

func (h *apiHandlers) album(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !spotifyID.MatchString(id) {
		writeError(w, http.StatusBadRequest, "not a Spotify album ID")
		return
	}
	al, err := h.api.Album(r.Context(), id)
	if upstream(w, err, "Spotify did not return that album, try again") {
		return
	}
	page := AlbumPage{Album: albumItem(&al.Album), Tracks: []SearchItem{}}
	for _, t := range al.Tracks.Items {
		if t != nil {
			t.Album = al.Album // album tracks come without their album
			page.Tracks = append(page.Tracks, trackItem(t))
		}
	}
	writeJSON(w, http.StatusOK, page)
}

// musicLibrary lists the library through the music connection. Its playlists
// often have no picture of their own (a mosaic of their covers), and give the
// owner's ID, not their name, so both come from the Web API's last list.
func (h *apiHandlers) musicLibrary(ctx context.Context, cache string) ([]PlaylistOption, error) {
	lists, err := h.music.Library(ctx)
	if err != nil {
		return nil, err
	}
	known := map[string]PlaylistOption{}
	if b, err := os.ReadFile(cache); err == nil {
		var old []PlaylistOption
		if json.Unmarshal(b, &old) == nil {
			for _, o := range old {
				known[o.URI] = o
			}
		}
	}
	// Owners come as user IDs; look up each one's name once, in parallel.
	names := map[string]string{}
	var owners []string
	for _, p := range lists {
		if _, ok := names[p.Owner]; !ok {
			names[p.Owner] = ""
			owners = append(owners, p.Owner)
		}
	}
	const libraryConcurrency = 8
	sem := make(chan struct{}, libraryConcurrency)
	var mu sync.Mutex
	var wg sync.WaitGroup
ownersLoop:
	for _, owner := range owners {
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			break ownersLoop
		}
		wg.Go(func() {
			defer func() { <-sem }()
			n := h.music.OwnerName(ctx, owner)
			mu.Lock()
			names[owner] = n
			mu.Unlock()
		})
	}
	wg.Wait()
	out := []PlaylistOption{{URI: "", Name: "Liked Songs"}}
	for _, p := range lists {
		k := known[p.URI]
		p.Image = cmp.Or(p.Image, k.Image)
		p.Owner = cmp.Or(names[p.Owner], k.Owner, p.Owner)
		out = append(out, p)
	}
	// Playlists without a picture of their own get a mosaic, as in Spotify.
coversLoop:
	for i := range out {
		if out[i].Image == "" && out[i].URI != "" {
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				break coversLoop
			}
			wg.Go(func() {
				defer func() { <-sem }()
				out[i].Image = h.music.Cover(ctx, out[i].URI)
			})
		}
	}
	wg.Wait()
	return out, nil
}

type PlaylistPage struct {
	Playlist SearchItem   `json:"playlist"`
	Tracks   []SearchItem `json:"tracks"`
}

func (h *apiHandlers) playlist(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !spotifyID.MatchString(id) {
		writeError(w, http.StatusBadRequest, "not a Spotify playlist ID")
		return
	}
	head, uris, err := h.music.Playlist(r.Context(), id)
	if errors.Is(err, errMusicNotLinked) {
		writeError(w, http.StatusConflict, "Link the music connection to open playlists")
		return
	}
	if upstream(w, err, "Spotify did not return that playlist, try again") {
		return
	}
	songs, err := h.music.Songs(r.Context(), uris)
	if upstream(w, err, "Spotify did not return that playlist's songs, try again") {
		return
	}
	owner := cmp.Or(h.music.OwnerName(r.Context(), head.Owner), head.Owner)
	head.Image = cmp.Or(head.Image, mosaic(songs))
	page := PlaylistPage{Playlist: SearchItem{URI: head.URI, Name: head.Name, Image: head.Image, Detail: owner, Tracks: len(songs)}, Tracks: songs}
	writeJSON(w, http.StatusOK, page)
}

func (h *apiHandlers) musicStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.music.Status())
}

func (h *apiHandlers) musicPair(w http.ResponseWriter, r *http.Request) {
	if _, err := h.music.Pair(r.Context(), h.store.Get().UserID); err != nil {
		slog.Warn("starting music pairing failed", "err", err)
		writeError(w, http.StatusBadGateway, "Could not start Spotify device pairing. Check that the server can reach accounts.spotify.com and try again.")
		return
	}
	writeJSON(w, http.StatusOK, h.music.Status())
}

func (h *apiHandlers) musicUnlink(w http.ResponseWriter, r *http.Request) {
	if err := h.music.Unlink(); err != nil {
		slog.Error("unlinking music connection failed", "err", err)
		writeError(w, http.StatusInternalServerError, "Could not unlink the music connection. Check that the server's data folder is writable and try again.")
		return
	}
	writeJSON(w, http.StatusOK, h.music.Status())
}
