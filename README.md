# ghostlistener

ghostlistener keeps Spotify playing on a silent, headless player while you are
away. When you start playing on your phone or computer, it steps aside. When
you stop, it waits out a grace period and takes over again. A small web
dashboard shows what it is doing and what it has played.

It is a self-hosted Go service (one static binary, about 30 MB of RAM) that
drives [Soloist], Spotify's own headless Linux player.

> [!WARNING]
> Spotify's terms forbid artificially inflating streams. Running this can get
> the account suspended. Use it on your own account, at your own risk.

## How it works

1. Every few seconds ghostlistener asks the Spotify Web API what is playing.
2. Another device playing: you are listening, so it does nothing.
3. Nothing playing for the grace period: it makes Soloist the active device and
   plays your chosen source there. Audio goes to a null sink, so nothing is heard.
4. It checks that playback progress moves, because Spotify can report
   `is_playing` for a player that is stuck.
5. Finished plays go to a local log that feeds the dashboard's stats.

## Requirements

- Linux on x86_64. Soloist ships only for that, and both containers need host
  networking (Docker Desktop on macOS or Windows can't provide it).
- Spotify Premium.
- Your own app on the [Spotify developer dashboard], in Development Mode.
- A Soloist API key from the same dashboard.

## Quick start (Docker Compose)

1. In your Spotify developer app, add `http://127.0.0.1:8080/callback` as a
   redirect URI and copy the client ID.
2. Configure:

   ```sh
   git clone https://github.com/baipoonnn/ghostlistener.git
   cd ghostlistener
   cp .env.example .env
   ```

   Set `SPOTIFY_CLIENT_ID`, and set `GHOST_ALLOWED_USERS` to your Spotify user
   ID (the "Username" on your Spotify account page).
3. Build Soloist and store its API key in its volume (it asks for the key):

   ```sh
   docker compose build soloist
   docker compose run --rm -it soloist soloist setup-api-key --data-dir /data
   ```

4. Start both:

   ```sh
   docker compose up -d
   ```

5. Pair Soloist once: open Spotify on a phone or computer on the same network,
   open the devices list and pick `ghostlistener`. The login is kept in the
   volume.
6. Open `http://127.0.0.1:8080` on the server, sign in with Spotify and pick
   what to play.

On a headless server, reach the dashboard through an SSH tunnel
(`ssh -L 8080:127.0.0.1:8080 server`) or put it behind a reverse proxy with
HTTPS. Spotify only accepts HTTPS redirect URIs, or plain HTTP on 127.0.0.1.
With a proxy, set `GHOST_BASE_URL` to the public URL and register
`<GHOST_BASE_URL>/callback` in your Spotify app.

## Configuration

All settings are environment variables, read from `.env`.

| Variable | Default | Meaning |
| --- | --- | --- |
| `SPOTIFY_CLIENT_ID` | (required) | Client ID of your Spotify developer app. |
| `GHOST_ALLOWED_USERS` | (required) | Comma-separated Spotify user IDs allowed to sign in. |
| `GHOST_BASE_URL` | `http://127.0.0.1:8080` | Where the dashboard is reached. The redirect URI is this plus `/callback`. |
| `GHOST_LISTEN` | `127.0.0.1:8080` | Address the HTTP server binds to. |
| `GHOST_STATE_DIR` | `state` | Tokens, settings and the play log. Compose uses a volume at `/data`. |
| `GHOST_POLL_SECONDS` | `20` | How often to ask Spotify what is playing. 5 or more. |
| `SOLOIST_WS` | `ws://127.0.0.1:3679` | Soloist's control WebSocket. |
| `SOLOIST_DEVICE_NAME` | `ghostlistener` | Soloist's name in Spotify's device list. |

Playback settings (source, queue, shuffle, grace period, on/off) live in the
dashboard and are saved in the state directory.

## What it can play

In classic mode it plays a playlist, album, artist or Liked Songs on repeat,
with a queue of entries that play first, once each.

In pool mode it mixes several sources. Without the music connection it draws a
random source for each song. With it, every song in the pool goes into one
shuffled list.

The music connection is optional. You link it from the account menu with a
device code. It reads playlists the Web API won't return in Development Mode
(other people's playlists, for example), using Spotify's private client
protocol. That is a further step away from Spotify's terms, so leave it off if
you want to stay on the public API.

## Keeping Soloist working

Each Soloist build stops working 89 days after it was made, and Spotify doesn't
allow redistributing it, so there is no published Soloist image. Rebuild it
from Spotify's CDN about once a month:

```sh
docker compose build --pull --no-cache soloist && docker compose up -d
```

The ghostlistener image is published to `ghcr.io/baipoonnn/ghostlistener` for
each release.

## Without Docker

`deploy/` has a systemd user unit for the binary, a rootless Podman quadlet for
Soloist and a timer that rebuilds Soloist monthly. Each file says where it goes.

## Security

- Sign-in is Spotify OAuth (Authorization Code with PKCE). The first user in
  `GHOST_ALLOWED_USERS` to sign in becomes the linked account, and only that
  account gets in. Both checks run on every request.
- Logging out replaces the key that signs sessions, so every session ends,
  including copies of the cookie.
- Session cookies are HMAC-signed, `HttpOnly`, `SameSite=Lax`, and `Secure`
  when the base URL is HTTPS. Cross-site writes are refused.
- Tokens stay in the state directory (files are mode 600) and are never sent to
  the browser.
- Soloist's WebSocket API has no authentication. Keep it on 127.0.0.1, as the
  provided files do.

Report security problems privately via GitHub's "Report a vulnerability" on
this repository, not in a public issue.

## Limits

- Development Mode apps allow only a few users, and the app owner needs Premium.
- One linked account per instance.
- Spotify publishes no checksum or signature for Soloist builds, so the image
  trusts the HTTPS download from Spotify's CDN.
- Spotify's Web API can't set shuffle on a Soloist device. ghostlistener sets it
  through Soloist's own API instead.

## Building from source

The dashboard (SvelteKit, in `web/`) is embedded in the Go binary, so build it
first:

```sh
npm --prefix web ci
npm --prefix web run build
go build -o bin/ghostlistener ./cmd/ghostlistener
```

`go build` and `go test` fail with `pattern all:build: no matching files` until
the dashboard has been built once. For UI work, run the Go server and
`npm --prefix web run dev`. The dev server forwards `/api` and sign-in to Go on
port 8080.

Checks: `go vet ./...`, `go test ./...` and `npm --prefix web run check`. CI
runs these plus `govulncheck`.

## Contributing

Commits follow [Conventional Commits](https://www.conventionalcommits.org/).
Run `npm ci` after cloning to install commitlint and enable the commit hook.

## License

[MIT](LICENSE)

[Soloist]: https://developer.spotify.com/documentation/soloist
[Spotify developer dashboard]: https://developer.spotify.com/dashboard
