package main

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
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

var contextURIPattern = regexp.MustCompile(`^spotify:((playlist|album|artist):[A-Za-z0-9]{22}|user:[A-Za-z0-9._-]+:collection)$`)

// validate returns a message for the first invalid field, or "".
func (s Settings) validate() string {
	switch {
	case s.GraceMinutes < 1 || s.GraceMinutes > 120:
		return "grace_minutes must be between 1 and 120"
	case s.ContextURI != "" && !contextURIPattern.MatchString(s.ContextURI):
		return "context_uri must be a Spotify playlist, album or artist URI, or empty for Liked Songs"
	case utf8.RuneCountInString(s.ContextName) > 200:
		return "context_name must be at most 200 characters"
	case len(s.ContextImage) > 500 || s.ContextImage != "" && !strings.HasPrefix(s.ContextImage, "https://"):
		return "context_image must be an https URL"
	}
	return ""
}

type apiHandlers struct {
	store *Store
	api   *API
	ctl   *controller
}

func (h *apiHandlers) status(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.ctl.Status())
}

func (h *apiHandlers) getSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.store.Get().Settings)
}

func (h *apiHandlers) putSettings(w http.ResponseWriter, r *http.Request) {
	var s Settings
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	if msg := s.validate(); msg != "" {
		writeError(w, http.StatusUnprocessableEntity, msg)
		return
	}
	if err := h.store.Update(func(st *State) { st.Settings = s }); err != nil {
		slog.Error("saving settings failed", "err", err)
		writeError(w, http.StatusInternalServerError, "could not save settings")
		return
	}
	slog.Info("settings changed", "enabled", s.Enabled, "context", s.ContextURI, "grace_minutes", s.GraceMinutes)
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
	lists, err := h.api.Playlists(r.Context())
	if errors.Is(err, errNotLinked) {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		slog.Warn("listing playlists failed", "err", err)
		writeError(w, http.StatusBadGateway, "Spotify did not return your playlists, try again")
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
	writeJSON(w, http.StatusOK, out)
}

func (h *apiHandlers) stats(w http.ResponseWriter, r *http.Request) {
	days, err := strconv.Atoi(r.URL.Query().Get("days"))
	if err != nil || days < 1 || days > 366 {
		days = 30
	}
	st, err := h.store.Stats(days)
	if err != nil {
		slog.Error("reading play log failed", "err", err)
		writeError(w, http.StatusInternalServerError, "could not read the play log")
		return
	}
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
			img := midImage(t.Album.Images)
			out.Tracks = append(out.Tracks, SearchItem{
				URI: t.URI, Name: t.Name, Detail: t.ArtistNames(), Image: img,
				AlbumURI: t.Album.URI, AlbumName: t.Album.Name, AlbumImage: img, DurationMS: t.DurationMS,
			})
		}
	}
	for _, a := range r.Artists.Items {
		if a != nil {
			out.Artists = append(out.Artists, SearchItem{URI: a.URI, Name: a.Name, Detail: "Artist", Image: midImage(a.Images)})
		}
	}
	for _, a := range r.Albums.Items {
		if a != nil {
			detail := artistNames(a.Artists)
			if len(a.ReleaseDate) >= 4 {
				detail = a.ReleaseDate[:4] + " · " + detail
			}
			out.Albums = append(out.Albums, SearchItem{URI: a.URI, Name: a.Name, Detail: detail, Image: midImage(a.Images)})
		}
	}
	for _, p := range r.Playlists.Items {
		if p != nil {
			out.Playlists = append(out.Playlists, SearchItem{URI: p.URI, Name: p.Name, Detail: "By " + p.Owner.DisplayName, Image: midImage(p.Images)})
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
	res, err := h.api.Search(r.Context(), q)
	if errors.Is(err, errNotLinked) {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		slog.Warn("search failed", "err", err)
		writeError(w, http.StatusBadGateway, "Spotify search failed, try again")
		return
	}
	writeJSON(w, http.StatusOK, toSearchResults(res))
}
