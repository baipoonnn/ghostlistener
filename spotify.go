package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	apiBase   = "https://api.spotify.com/v1/"
	tokenURL  = "https://accounts.spotify.com/api/token"
	authorize = "https://accounts.spotify.com/authorize"
	scopes    = "user-read-playback-state user-read-recently-played playlist-read-private playlist-read-collaborative"
)

var errNotLinked = errors.New("no Spotify account linked yet")

// API talks to the Spotify Web API for the linked account.
type API struct {
	cfg   Config
	store *Store
	http  *http.Client
	mu    sync.Mutex // one token refresh at a time

	// Endpoints Spotify told us to leave alone for a while, until when.
	waits sync.Map // "GET me/playlists" -> time.Time
}

func newAPI(cfg Config, store *Store) *API {
	return &API{cfg: cfg, store: store, http: &http.Client{Timeout: 15 * time.Second}}
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
}

func (t tokenResponse) token(old Token) Token {
	out := Token{Access: t.AccessToken, Refresh: t.RefreshToken, Expiry: time.Now().Add(time.Duration(t.ExpiresIn) * time.Second)}
	if out.Refresh == "" { // Spotify may omit it on refresh; keep the old one
		out.Refresh = old.Refresh
	}
	return out
}

// postToken calls the accounts service. PKCE needs no client secret.
func (a *API) postToken(ctx context.Context, form url.Values) (tokenResponse, error) {
	form.Set("client_id", a.cfg.ClientID)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := a.http.Do(req)
	if err != nil {
		return tokenResponse{}, err
	}
	defer resp.Body.Close()
	var tr tokenResponse
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return tr, fmt.Errorf("token request: %s: %s", resp.Status, b)
	}
	return tr, json.NewDecoder(resp.Body).Decode(&tr)
}

func (a *API) exchangeCode(ctx context.Context, code, verifier string) (Token, error) {
	tr, err := a.postToken(ctx, url.Values{
		"grant_type": {"authorization_code"}, "code": {code},
		"redirect_uri": {a.cfg.RedirectURI()}, "code_verifier": {verifier},
	})
	return tr.token(Token{}), err
}

// accessToken returns a valid access token, refreshing it a minute before expiry.
func (a *API) accessToken(ctx context.Context, force bool) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	t := a.store.Get().Token
	if t.Refresh == "" {
		return "", errNotLinked
	}
	if !force && time.Until(t.Expiry) > time.Minute {
		return t.Access, nil
	}
	tr, err := a.postToken(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {t.Refresh}})
	if err != nil {
		return "", err
	}
	nt := tr.token(t)
	return nt.Access, a.store.Update(func(s *State) { s.Token = nt })
}

// do sends one Web API request. It refreshes the token once on 401, waits out
// a short 429 Retry-After and retries 5xx with backoff. out may be nil. A 204
// leaves out untouched. A long Retry-After fails at once: Spotify has asked
// for hours before, and a request held that long ties up the browser too.
func (a *API) do(ctx context.Context, method, path string, out any) (status int, err error) {
	key := method + " " + strings.TrimPrefix(strings.SplitN(path, "?", 2)[0], "/")
	if until, ok := a.waits.Load(key); ok && time.Now().Before(until.(time.Time)) {
		// Asking again during a cooldown can only make it longer.
		return http.StatusTooManyRequests, fmt.Errorf("Spotify is limiting requests; try again in %s", time.Until(until.(time.Time)).Round(time.Minute))
	}
	backoff := time.Second
	refreshed := false
	for attempt := 0; attempt < 5; attempt++ {
		tok, err := a.accessToken(ctx, false)
		if err != nil {
			return 0, err
		}
		req, _ := http.NewRequestWithContext(ctx, method, apiBase+strings.TrimPrefix(path, "/"), nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		resp, err := a.http.Do(req)
		if err != nil {
			if !sleepCtx(ctx, backoff) {
				return 0, ctx.Err()
			}
			backoff *= 2
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()

		switch {
		case resp.StatusCode == http.StatusUnauthorized && !refreshed:
			refreshed = true
			if _, err := a.accessToken(ctx, true); err != nil {
				return resp.StatusCode, err
			}
			continue
		case resp.StatusCode == http.StatusTooManyRequests:
			wait := backoff
			if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil {
				wait = time.Duration(s) * time.Second
			}
			if wait > 10*time.Second {
				a.waits.Store(key, time.Now().Add(wait))
				return resp.StatusCode, fmt.Errorf("Spotify is limiting requests; try again in %s", wait.Round(time.Minute))
			}
			if !sleepCtx(ctx, wait) {
				return resp.StatusCode, ctx.Err()
			}
			continue
		case resp.StatusCode >= 500:
			if !sleepCtx(ctx, backoff) {
				return resp.StatusCode, ctx.Err()
			}
			backoff *= 2
			continue
		case resp.StatusCode >= 300:
			return resp.StatusCode, fmt.Errorf("%s %s: %s: %s", method, path, resp.Status, bytes.TrimSpace(body))
		}
		if out != nil && len(body) > 0 {
			return resp.StatusCode, json.Unmarshal(body, out)
		}
		return resp.StatusCode, nil
	}
	return 0, fmt.Errorf("%s %s: gave up after retries", method, path)
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

type Me struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
}

func (a *API) Me(ctx context.Context) (Me, error) {
	var m Me
	_, err := a.do(ctx, http.MethodGet, "me", &m)
	return m, err
}

// Image is one size of Spotify artwork, largest first in every list.
type Image struct {
	URL string `json:"url"`
}

// midImage picks the middle size (about 300 px), big enough for cards.
func midImage(imgs []Image) string {
	if len(imgs) == 0 {
		return ""
	}
	return imgs[len(imgs)/2].URL
}

type Artist struct {
	URI    string  `json:"uri"`
	Name   string  `json:"name"`
	Images []Image `json:"images"`
}

func artistNames(artists []Artist) string {
	names := make([]string, len(artists))
	for i, a := range artists {
		names[i] = a.Name
	}
	return strings.Join(names, ", ")
}

type Album struct {
	URI         string   `json:"uri"`
	Name        string   `json:"name"`
	AlbumType   string   `json:"album_type"` // album, single or compilation
	TotalTracks int      `json:"total_tracks"`
	ReleaseDate string   `json:"release_date"`
	Images      []Image  `json:"images"`
	Artists     []Artist `json:"artists"`
}

type Track struct {
	URI        string   `json:"uri"`
	Name       string   `json:"name"`
	DurationMS int      `json:"duration_ms"`
	Artists    []Artist `json:"artists"`
	Album      Album    `json:"album"`
}

func (t Track) ArtistNames() string { return artistNames(t.Artists) }

func (t Track) ImageURL() string {
	if len(t.Album.Images) == 0 {
		return ""
	}
	return t.Album.Images[0].URL
}

// PlayerState is GET /me/player. Nil means no device is active at all.
type PlayerState struct {
	Device struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Type string `json:"type"`
	} `json:"device"`
	IsPlaying  bool   `json:"is_playing"`
	ProgressMS int    `json:"progress_ms"`
	Item       *Track `json:"item"`
}

func (a *API) Player(ctx context.Context) (*PlayerState, error) {
	var p PlayerState
	status, err := a.do(ctx, http.MethodGet, "me/player", &p)
	if err != nil || status == http.StatusNoContent {
		return nil, err
	}
	return &p, nil
}

type Playlist struct {
	URI    string  `json:"uri"`
	Name   string  `json:"name"`
	Images []Image `json:"images"`
	Owner  struct {
		DisplayName string `json:"display_name"`
	} `json:"owner"`
	// Renamed from "tracks" in Spotify's February 2026 Web API changes.
	Items struct {
		Total int `json:"total"`
	} `json:"items"`
}

// Playlists lists the user's own and followed playlists, all pages.
func (a *API) Playlists(ctx context.Context) ([]Playlist, error) {
	var all []Playlist
	path := "me/playlists?limit=50"
	for path != "" {
		var page struct {
			Items []Playlist `json:"items"`
			Next  string     `json:"next"`
		}
		if _, err := a.do(ctx, http.MethodGet, path, &page); err != nil {
			return all, err
		}
		all = append(all, page.Items...)
		path = strings.TrimPrefix(page.Next, apiBase)
	}
	return all, nil
}

// SearchResponse is GET /search for songs, artists, albums and playlists.
// Spotify can return null entries, so every item is a pointer.
type SearchResponse struct {
	Tracks struct {
		Items []*Track `json:"items"`
	} `json:"tracks"`
	Artists struct {
		Items []*Artist `json:"items"`
	} `json:"artists"`
	Albums struct {
		Items []*Album `json:"items"`
	} `json:"albums"`
	Playlists struct {
		Items []*Playlist `json:"items"`
	} `json:"playlists"`
}

// Search asks Spotify's catalog for the given comma-separated types. Dev Mode
// apps get at most 10 hits per type.
func (a *API) Search(ctx context.Context, q, types string) (*SearchResponse, error) {
	var r SearchResponse
	_, err := a.do(ctx, http.MethodGet, "search?type="+types+"&limit=10&q="+url.QueryEscape(q), &r)
	return &r, err
}

func (a *API) Track(ctx context.Context, id string) (Track, error) {
	var t Track
	_, err := a.do(ctx, http.MethodGet, "tracks/"+id, &t)
	return t, err
}

func (a *API) Artist(ctx context.Context, id string) (Artist, error) {
	var ar Artist
	_, err := a.do(ctx, http.MethodGet, "artists/"+id, &ar)
	return ar, err
}

// ArtistAlbums lists an artist's albums and singles, newest first. Dev Mode
// pages hold at most 10, so this stops after 50.
func (a *API) ArtistAlbums(ctx context.Context, id string) ([]*Album, error) {
	var all []*Album
	path := "artists/" + id + "/albums?include_groups=album,single&limit=10"
	for path != "" && len(all) < 50 {
		var page struct {
			Items []*Album `json:"items"`
			Next  string   `json:"next"`
		}
		if _, err := a.do(ctx, http.MethodGet, path, &page); err != nil {
			return all, err
		}
		all = append(all, page.Items...)
		path = strings.TrimPrefix(page.Next, apiBase)
	}
	return all, nil
}

// AlbumFull is GET /albums/{id}: the album and its first page of tracks.
type AlbumFull struct {
	Album
	Tracks struct {
		Items []*Track `json:"items"`
	} `json:"tracks"`
}

func (a *API) Album(ctx context.Context, id string) (*AlbumFull, error) {
	var al AlbumFull
	_, err := a.do(ctx, http.MethodGet, "albums/"+id, &al)
	return &al, err
}
