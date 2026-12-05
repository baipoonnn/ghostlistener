package main

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Config comes from environment variables only. See .env.example.
type Config struct {
	ClientID     string        // SPOTIFY_CLIENT_ID: your Spotify developer app
	BaseURL      string        // GHOST_BASE_URL: public URL of the dashboard, without trailing slash
	Listen       string        // GHOST_LISTEN: address the HTTP server binds to; GHOST_PORT sets only the port
	StateDir     string        // GHOST_STATE_DIR: tokens, settings and play log
	AllowedUsers []string      // GHOST_ALLOWED_USERS: Spotify user IDs allowed to sign in
	SoloistWS    string        // SOLOIST_WS: Soloist WebSocket URL
	DeviceName   string        // SOLOIST_DEVICE_NAME: fallback until Soloist reports its own name
	Poll         time.Duration // GHOST_POLL_SECONDS: how often to ask Spotify what is playing
	UpdateCheck  bool          // GHOST_UPDATE_CHECK: check GitHub for a newer release while the dashboard is open
}

func (c Config) RedirectURI() string { return c.BaseURL + "/callback" }

// defaultPort is the dashboard's port unless GHOST_PORT says otherwise. 8080
// clashes with many self-hosted apps; 4467 spells GHOS on a phone keypad and
// sits below Linux's ephemeral port range.
const defaultPort = "4467"

func loadConfig(getenv func(string) string) (Config, error) {
	get := func(key, def string) string {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			return v
		}
		return def
	}
	var errs []error
	// GHOST_PORT moves the dashboard without spelling out GHOST_LISTEN and
	// GHOST_BASE_URL; either of those, when set, still wins.
	port := get("GHOST_PORT", defaultPort)
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		errs = append(errs, fmt.Errorf("GHOST_PORT %q must be a port number between 1 and 65535 (default is %s).", port, defaultPort))
		port = defaultPort
	}
	c := Config{
		ClientID:   get("SPOTIFY_CLIENT_ID", ""),
		BaseURL:    strings.TrimRight(get("GHOST_BASE_URL", "http://127.0.0.1:"+port), "/"),
		Listen:     get("GHOST_LISTEN", "127.0.0.1:"+port),
		StateDir:   get("GHOST_STATE_DIR", "state"),
		SoloistWS:  get("SOLOIST_WS", "ws://127.0.0.1:3679"),
		DeviceName: get("SOLOIST_DEVICE_NAME", "ghostlistener"),
	}
	for _, id := range strings.Split(getenv("GHOST_ALLOWED_USERS"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			c.AllowedUsers = append(c.AllowedUsers, id)
		}
	}

	switch {
	case c.ClientID == "":
		errs = append(errs, errors.New("SPOTIFY_CLIENT_ID is not set. Create an app at developer.spotify.com, copy its Client ID, and set SPOTIFY_CLIENT_ID in your compose file or .env."))
	case strings.EqualFold(c.ClientID, "your-spotify-app-client-id"):
		errs = append(errs, errors.New("SPOTIFY_CLIENT_ID is still the example placeholder. Replace it with the Client ID from your app at developer.spotify.com."))
	}
	// Fail closed: without an allowlist anyone who can reach the page could link their account.
	switch {
	case len(c.AllowedUsers) == 0:
		errs = append(errs, errors.New("GHOST_ALLOWED_USERS is not set. Set it to your Spotify user ID (comma-separated for multiple) so only your account can sign in."))
	case slices.ContainsFunc(c.AllowedUsers, func(id string) bool { return strings.EqualFold(id, "your-spotify-username") }):
		errs = append(errs, errors.New(`GHOST_ALLOWED_USERS still contains the example placeholder "your-spotify-username". Replace it with your real Spotify user ID.`))
	}
	if u, err := url.Parse(c.BaseURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		errs = append(errs, fmt.Errorf("GHOST_BASE_URL %q is not a valid URL. Include http:// or https:// and a host, for example https://ghost.example.com or http://127.0.0.1:4467.", c.BaseURL))
	} else {
		u.Scheme = strings.ToLower(u.Scheme)
		switch {
		case u.RawQuery != "" || u.Fragment != "":
			errs = append(errs, fmt.Errorf("GHOST_BASE_URL %q cannot include a query string or fragment. Use only the site address, for example https://ghost.example.com.", c.BaseURL))
		case strings.HasSuffix(strings.ToLower(strings.TrimRight(u.Path, "/")), "/callback"):
			errs = append(errs, fmt.Errorf("GHOST_BASE_URL %q should not end with /callback. Ghostlistener adds /callback automatically, so remove /callback from GHOST_BASE_URL.", c.BaseURL))
		case u.Scheme == "http" && strings.EqualFold(u.Hostname(), "localhost"):
			errs = append(errs, fmt.Errorf("GHOST_BASE_URL %q uses http://localhost, which Spotify rejects as a redirect URI. Use http://127.0.0.1 with the same port, or serve it behind https://.", c.BaseURL))
		case u.Scheme == "http" && !isLoopbackIP(u.Hostname()):
			errs = append(errs, fmt.Errorf("GHOST_BASE_URL %q uses plain http:// on a non-loopback address, which Spotify rejects. Put ghostlistener behind HTTPS (such as nginx or Caddy) and use https://, or use http://127.0.0.1 for local access.", c.BaseURL))
		default:
			c.BaseURL = strings.TrimRight(u.String(), "/")
		}
	}
	if err := validateListenAddr(c.Listen); err != nil {
		errs = append(errs, err)
	}
	if u, err := url.Parse(c.SoloistWS); err != nil || (u.Scheme != "ws" && u.Scheme != "wss") || u.Host == "" {
		if err == nil && (strings.EqualFold(u.Scheme, "http") || strings.EqualFold(u.Scheme, "https")) && u.Host != "" {
			errs = append(errs, fmt.Errorf("SOLOIST_WS %q uses %s:// instead of a WebSocket URL. Change it to ws:// or wss://, for example ws://127.0.0.1:3679.", c.SoloistWS, strings.ToLower(u.Scheme)))
		} else {
			errs = append(errs, fmt.Errorf("SOLOIST_WS %q is not a valid WebSocket URL. Start it with ws:// or wss:// and include a host, for example ws://127.0.0.1:3679.", c.SoloistWS))
		}
	} else {
		u.Scheme = strings.ToLower(u.Scheme)
		c.SoloistWS = u.String()
		if u.Scheme == "ws" && !isLoopbackHost(u.Hostname()) {
			slog.Warn("SOLOIST_WS uses unencrypted ws:// on a non-loopback host", "url", c.SoloistWS)
		}
	}
	rawPoll := get("GHOST_POLL_SECONDS", "20")
	secs, err := strconv.Atoi(rawPoll)
	if err != nil || secs < 5 {
		errs = append(errs, fmt.Errorf("GHOST_POLL_SECONDS %q must be a whole number of at least 5 seconds (default is 20).", rawPoll))
	}
	c.Poll = time.Duration(secs) * time.Second
	rawUpdateCheck := get("GHOST_UPDATE_CHECK", "true")
	if c.UpdateCheck, err = strconv.ParseBool(rawUpdateCheck); err != nil {
		errs = append(errs, fmt.Errorf("GHOST_UPDATE_CHECK %q must be true or false.", rawUpdateCheck))
	}
	return c, errors.Join(errs...)
}

func validateListenAddr(addr string) error {
	if strings.Contains(addr, "://") {
		return fmt.Errorf("GHOST_LISTEN %q should be a host:port address without http://, for example 127.0.0.1:4467 or :4467.", addr)
	}
	_, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("GHOST_LISTEN %q must be a host:port address, for example 127.0.0.1:4467 or 0.0.0.0:4467.", addr)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 0 || port > 65535 {
		return fmt.Errorf("GHOST_LISTEN %q has an invalid port %q. Use a port number between 1 and 65535 (for example 127.0.0.1:4467).", addr, portStr)
	}
	return nil
}

func isLoopbackIP(host string) bool {
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	return isLoopbackIP(host)
}
