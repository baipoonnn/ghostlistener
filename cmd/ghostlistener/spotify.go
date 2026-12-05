package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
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

type spotifyOAuthError struct {
	Status      int
	Code        string
	Description string
	Raw         string
}

func (e *spotifyOAuthError) Error() string {
	if e.Code != "" && e.Description != "" {
		return fmt.Sprintf("token request: HTTP %d (%s: %s)", e.Status, e.Code, e.Description)
	}
	if e.Code != "" {
		return fmt.Sprintf("token request: HTTP %d (%s)", e.Status, e.Code)
	}
	return fmt.Sprintf("token request: HTTP %d: %s", e.Status, e.Raw)
}

func (e *spotifyOAuthError) userMessage() string {
	switch e.Code {
	case "invalid_client":
		return "Spotify rejected SPOTIFY_CLIENT_ID. Check that it matches your app at developer.spotify.com and restart ghostlistener."
	case "invalid_grant":
		return "Your Spotify sign-in expired or was revoked. Log out and sign in with Spotify again."
	default:
		return "Spotify rejected the sign-in token. Log out and sign in with Spotify again."
	}
}

type spotifyAPIError struct {
	Status  int
	Method  string
	Path    string
	Message string
	Wait    time.Duration
}

func (e *spotifyAPIError) Error() string {
	if e.Status == http.StatusTooManyRequests && e.Wait > 0 {
		return fmt.Sprintf("Spotify is limiting requests; try again in %s", formatWait(e.Wait))
	}
	if e.Message != "" {
		return fmt.Sprintf("%s %s: HTTP %d: %s", e.Method, e.Path, e.Status, e.Message)
	}
	return fmt.Sprintf("%s %s: HTTP %d", e.Method, e.Path, e.Status)
}

func (e *spotifyAPIError) userMessage() string {
	switch {
	case e.Status == http.StatusTooManyRequests && e.Wait > 0:
		return fmt.Sprintf("Spotify is limiting requests. Try again in %s.", formatWait(e.Wait))
	case e.Status == http.StatusTooManyRequests:
		return "Spotify is limiting requests right now. Wait a moment and try again."
	case e.Status == http.StatusForbidden && e.Message != "" && !strings.Contains(strings.ToLower(e.Message), "registered"):
		// Player refusals such as "Restriction violated" are not about the app's settings.
		return fmt.Sprintf("Spotify refused that request: %s.", strings.TrimSuffix(e.Message, "."))
	case e.Status == http.StatusForbidden:
		return "Spotify refused access (HTTP 403). While your app is in Development Mode, add your Spotify account under User Management at developer.spotify.com and make sure the app owner has Premium."
	case e.Status == http.StatusUnauthorized:
		return "Your Spotify session expired. Log out and sign in with Spotify again."
	case e.Status == http.StatusNotFound:
		return "Spotify could not find that item."
	case e.Status >= 500:
		return "Spotify is having trouble right now. Try again in a moment."
	default:
		return fmt.Sprintf("Spotify returned an unexpected error (HTTP %d). Try again in a moment.", e.Status)
	}
}

func parseSpotifyAPIMessage(body []byte) string {
	var wrap struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &wrap) == nil && strings.TrimSpace(wrap.Error.Message) != "" {
		return strings.TrimSpace(wrap.Error.Message)
	}
	trimmed := strings.TrimSpace(string(body))
	if len(trimmed) > 200 {
		return trimmed[:200]
	}
	return trimmed
}

// friendlyError turns internal Spotify, Soloist, and network errors into
// plain messages safe to show on the dashboard.
func friendlyError(err error) string {
	if err == nil {
		return ""
	}
	var oauthErr *spotifyOAuthError
	if errors.As(err, &oauthErr) {
		return oauthErr.userMessage()
	}
	var apiErr *spotifyAPIError
	if errors.As(err, &apiErr) {
		return apiErr.userMessage()
	}
	switch {
	case errors.Is(err, errNotLinked):
		return "No Spotify account is linked yet. Sign in with Spotify to continue."
	case errors.Is(err, errSoloistDown):
		return "Cannot reach the Soloist player. Check that the soloist container is running and reachable."
	case errors.Is(err, errSoloistActivateTimeout):
		return "Soloist did not become the active Spotify device within 10 seconds. Check the soloist container logs and make sure it is paired."
	case errors.Is(err, context.DeadlineExceeded):
		return "Timed out waiting for a response. Check the server's internet connection and try again."
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return "Could not reach Spotify. Check the server's internet connection and DNS, then try again."
	}
	return "Something went wrong talking to Spotify or the player. The server log has the details."
}

// API talks to the Spotify Web API for the linked account.
type API struct {
	cfg         Config
	store       *Store
	http        *http.Client
	mu          sync.Mutex    // one token refresh at a time
	baseBackoff time.Duration // optional test override; defaults to 1s

	// Endpoints Spotify told us to leave alone for a while, until when.
	waitMu sync.Mutex
	waits  map[string]time.Time // "GET me/playlists" -> time.Time
}

func newAPI(cfg Config, store *Store) *API {
	return &API{cfg: cfg, store: store, http: &http.Client{Timeout: 15 * time.Second}}
}

func (a *API) initialBackoff() time.Duration {
	if a.baseBackoff > 0 {
		return a.baseBackoff
	}
	return time.Second
}

func waitKey(method, path string) string {
	clean := strings.TrimPrefix(strings.SplitN(path, "?", 2)[0], "/")
	segs := strings.Split(clean, "/")
	if len(segs) >= 2 {
		switch segs[0] {
		case "tracks", "artists", "albums", "playlists":
			segs[1] = "*"
		}
	}
	return method + " " + strings.Join(segs, "/")
}

func (a *API) getWait(key string, now time.Time) (time.Time, bool) {
	a.waitMu.Lock()
	defer a.waitMu.Unlock()
	until, ok := a.waits[key]
	if !ok {
		return time.Time{}, false
	}
	if !now.Before(until) {
		delete(a.waits, key)
		return time.Time{}, false
	}
	return until, true
}

func (a *API) setWait(key string, until, now time.Time) {
	a.waitMu.Lock()
	defer a.waitMu.Unlock()
	if a.waits == nil {
		a.waits = map[string]time.Time{}
	}
	for k, u := range a.waits {
		if !now.Before(u) {
			delete(a.waits, k)
		}
	}
	const maxWaits = 64
	if _, exists := a.waits[key]; !exists && len(a.waits) >= maxWaits {
		var oldestKey string
		var oldestTime time.Time
		for k, u := range a.waits {
			if oldestKey == "" || u.Before(oldestTime) {
				oldestKey, oldestTime = k, u
			}
		}
		delete(a.waits, oldestKey)
	}
	a.waits[key] = until
}

func formatWait(d time.Duration) string {
	if d < time.Minute {
		return max(d.Round(time.Second), time.Second).String()
	}
	return d.Round(time.Minute).String()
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
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return tokenResponse{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := a.http.Do(req)
	if err != nil {
		return tokenResponse{}, err
	}
	defer resp.Body.Close()
	var tr tokenResponse
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		var payload struct {
			Error       string `json:"error"`
			Description string `json:"error_description"`
		}
		_ = json.Unmarshal(b, &payload)
		return tr, &spotifyOAuthError{
			Status:      resp.StatusCode,
			Code:        strings.TrimSpace(payload.Error),
			Description: strings.TrimSpace(payload.Description),
			Raw:         strings.TrimSpace(string(b)),
		}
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
// When failedToken is non-empty, it refreshes only if the stored token still matches
// failedToken, preventing concurrent 401 responses from triggering a refresh storm.
func (a *API) accessToken(ctx context.Context, failedToken string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	t := a.store.Get().Token
	if t.Refresh == "" {
		return "", errNotLinked
	}
	if time.Until(t.Expiry) > time.Minute && (failedToken == "" || t.Access != failedToken) {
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
	key := waitKey(method, path)
	if until, ok := a.getWait(key, time.Now()); ok {
		// Asking again during a cooldown can only make it longer.
		return http.StatusTooManyRequests, &spotifyAPIError{
			Status: http.StatusTooManyRequests,
			Method: method,
			Path:   path,
			Wait:   time.Until(until),
		}
	}
	backoff := a.initialBackoff()
	refreshed := false
	for attempt := 0; attempt < 5; attempt++ {
		tok, err := a.accessToken(ctx, "")
		if err != nil {
			return 0, err
		}
		req, err := http.NewRequestWithContext(ctx, method, apiBase+strings.TrimPrefix(path, "/"), nil)
		if err != nil {
			return 0, err
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		resp, err := a.http.Do(req)
		if err != nil {
			if !sleepCtx(ctx, backoff) {
				return 0, ctx.Err()
			}
			backoff *= 2
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if readErr != nil {
			return resp.StatusCode, fmt.Errorf("reading %s %s response: %w", method, path, readErr)
		}

		switch {
		case resp.StatusCode == http.StatusUnauthorized && !refreshed:
			refreshed = true
			if _, err := a.accessToken(ctx, tok); err != nil {
				return resp.StatusCode, err
			}
			continue
		case resp.StatusCode == http.StatusTooManyRequests:
			wait := backoff
			if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 {
				if d := time.Duration(s) * time.Second; d > wait {
					wait = d
				}
			}
			if wait > 10*time.Second {
				now := time.Now()
				a.setWait(key, now.Add(wait), now)
				return resp.StatusCode, &spotifyAPIError{
					Status: resp.StatusCode,
					Method: method,
					Path:   path,
					Wait:   wait,
				}
			}
			if !sleepCtx(ctx, wait) {
				return resp.StatusCode, ctx.Err()
			}
			backoff *= 2
			continue
		case resp.StatusCode >= 500:
			if !sleepCtx(ctx, backoff) {
				return resp.StatusCode, ctx.Err()
			}
			backoff *= 2
			continue
		case resp.StatusCode >= 300:
			return resp.StatusCode, &spotifyAPIError{
				Status:  resp.StatusCode,
				Method:  method,
				Path:    path,
				Message: parseSpotifyAPIMessage(bytes.TrimSpace(body)),
			}
		}
		if out != nil && len(body) > 0 {
			return resp.StatusCode, json.Unmarshal(body, out)
		}
		return resp.StatusCode, nil
	}
	return 0, &spotifyAPIError{
		Status:  http.StatusBadGateway,
		Method:  method,
		Path:    path,
		Message: "gave up after retries",
	}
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
		for _, p := range page.Items {
			// Spotify sends null for some unavailable playlists. Left in, one would
			// show up nameless, and its empty URI means Liked Songs to the dashboard.
			if p.URI != "" {
				all = append(all, p)
			}
		}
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
