package main

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Config comes from environment variables only. See .env.example.
type Config struct {
	ClientID     string        // SPOTIFY_CLIENT_ID: your Spotify developer app
	BaseURL      string        // GHOST_BASE_URL: public URL of the dashboard, without trailing slash
	Listen       string        // GHOST_LISTEN: address the HTTP server binds to
	StateDir     string        // GHOST_STATE_DIR: tokens, settings and play log
	AllowedUsers []string      // GHOST_ALLOWED_USERS: Spotify user IDs allowed to sign in
	SoloistWS    string        // SOLOIST_WS: Soloist WebSocket URL
	DeviceName   string        // SOLOIST_DEVICE_NAME: must match Soloist's --device-name
	Poll         time.Duration // GHOST_POLL_SECONDS: how often to ask Spotify what is playing
	UpdateCheck  bool          // GHOST_UPDATE_CHECK: ask GitHub once a day for a newer release
}

func (c Config) RedirectURI() string { return c.BaseURL + "/callback" }

func loadConfig(getenv func(string) string) (Config, error) {
	get := func(key, def string) string {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			return v
		}
		return def
	}
	c := Config{
		ClientID:   get("SPOTIFY_CLIENT_ID", ""),
		BaseURL:    strings.TrimRight(get("GHOST_BASE_URL", "http://127.0.0.1:8080"), "/"),
		Listen:     get("GHOST_LISTEN", "127.0.0.1:8080"),
		StateDir:   get("GHOST_STATE_DIR", "state"),
		SoloistWS:  get("SOLOIST_WS", "ws://127.0.0.1:3679"),
		DeviceName: get("SOLOIST_DEVICE_NAME", "ghostlistener"),
	}
	for _, id := range strings.Split(getenv("GHOST_ALLOWED_USERS"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			c.AllowedUsers = append(c.AllowedUsers, id)
		}
	}

	var errs []error
	if c.ClientID == "" {
		errs = append(errs, errors.New("SPOTIFY_CLIENT_ID is required: create an app at developer.spotify.com"))
	}
	// Fail closed: without an allowlist anyone who can reach the page could link their account.
	if len(c.AllowedUsers) == 0 {
		errs = append(errs, errors.New("GHOST_ALLOWED_USERS is required: comma-separated Spotify user IDs"))
	}
	if u, err := url.Parse(c.BaseURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		errs = append(errs, fmt.Errorf("GHOST_BASE_URL %q must be an http(s) URL", c.BaseURL))
	} else {
		u.Scheme = strings.ToLower(u.Scheme)
		c.BaseURL = strings.TrimRight(u.String(), "/")
	}
	if u, err := url.Parse(c.SoloistWS); err != nil || (u.Scheme != "ws" && u.Scheme != "wss") || u.Host == "" {
		errs = append(errs, fmt.Errorf("SOLOIST_WS %q must be a ws(s) URL", c.SoloistWS))
	} else {
		u.Scheme = strings.ToLower(u.Scheme)
		c.SoloistWS = u.String()
		if u.Scheme == "ws" && !isLoopbackHost(u.Hostname()) {
			slog.Warn("SOLOIST_WS uses unencrypted ws:// on a non-loopback host", "url", c.SoloistWS)
		}
	}
	secs, err := strconv.Atoi(get("GHOST_POLL_SECONDS", "20"))
	if err != nil || secs < 5 {
		errs = append(errs, errors.New("GHOST_POLL_SECONDS must be a whole number, 5 or more"))
	}
	c.Poll = time.Duration(secs) * time.Second
	if c.UpdateCheck, err = strconv.ParseBool(get("GHOST_UPDATE_CHECK", "true")); err != nil {
		errs = append(errs, errors.New("GHOST_UPDATE_CHECK must be true or false"))
	}
	return c, errors.Join(errs...)
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
