<a id="readme-top"></a>

[![CI][ci-shield]][ci-url]
[![Issues][issues-shield]][issues-url]
[![Stars][stars-shield]][stars-url]
[![MIT License][license-shield]][license-url]

<br />
<div align="center">
  <a href="https://github.com/baipoonnn/ghostlistener">
    <img src="docs/images/logo.svg" alt="ghostlistener logo" width="96" height="96">
  </a>

  <h3 align="center">ghostlistener</h3>

  <p align="center">
    Keeps Spotify playing on a silent headless player while you are away, and
    steps aside the moment you press play somewhere else.
    <br />
    <br />
    <a href="https://github.com/baipoonnn/ghostlistener/issues/new?labels=bug">Report a bug</a>
    &middot;
    <a href="https://github.com/baipoonnn/ghostlistener/issues/new?labels=enhancement">Request a feature</a>
  </p>
</div>

<details>
  <summary>Table of contents</summary>
  <ol>
    <li>
      <a href="#about-the-project">About the project</a>
      <ul>
        <li><a href="#how-it-works">How it works</a></li>
        <li><a href="#built-with">Built with</a></li>
      </ul>
    </li>
    <li>
      <a href="#getting-started">Getting started</a>
      <ul>
        <li><a href="#prerequisites">Prerequisites</a></li>
        <li><a href="#installation">Installation</a></li>
      </ul>
    </li>
    <li>
      <a href="#usage">Usage</a>
      <ul>
        <li><a href="#what-it-can-play">What it can play</a></li>
        <li><a href="#configuration">Configuration</a></li>
        <li><a href="#keeping-soloist-working">Keeping Soloist working</a></li>
        <li><a href="#with-podman">With Podman</a></li>
      </ul>
    </li>
    <li><a href="#security">Security</a></li>
    <li><a href="#limits">Limits</a></li>
    <li><a href="#roadmap">Roadmap</a></li>
    <li><a href="#contributing">Contributing</a></li>
    <li><a href="#license">License</a></li>
    <li><a href="#contact">Contact</a></li>
    <li><a href="#acknowledgments">Acknowledgments</a></li>
  </ol>
</details>

## About the project

ghostlistener keeps Spotify playing on a silent, headless player while you are
away. When you start playing on your phone or computer, it steps aside. When
you stop, it waits out a grace period and takes over again. A small web
dashboard shows what it is doing and what it has played.

It is a self-hosted Go service that drives [Soloist], Spotify's own headless
Linux player. The container image is 18 MB and the service uses about 20 to
30 MB of RAM.

> [!WARNING]
> Spotify's terms forbid artificially inflating streams. Running this can get
> the account suspended. Use it on your own account, at your own risk.

### How it works

1. Every few seconds ghostlistener asks the Spotify Web API what is playing.
2. If another device is playing, you are listening, so it does nothing.
3. If nothing has played for the grace period, it makes Soloist the active
   device and plays your chosen source there. Audio goes to a null sink, so
   nothing is heard.
4. It checks that playback progress moves, because Spotify can report
   `is_playing` for a player that is stuck.
5. Finished plays go to a local log that feeds the dashboard's stats.

### Built with

* [![Go][Go-shield]][Go-url]
* [![Svelte][Svelte-shield]][Svelte-url]
* [![Tailwind CSS][Tailwind-shield]][Tailwind-url]
* [![Docker][Docker-shield]][Docker-url]

<p align="right">(<a href="#readme-top">back to top</a>)</p>

## Getting started

### Prerequisites

* Linux on x86_64. Soloist ships only for that, and both containers need host
  networking, which Docker Desktop on macOS or Windows can't provide.
* Docker with the Compose plugin.
* Spotify Premium.
* Your own app on the [Spotify developer dashboard], in Development Mode, and a
  Soloist API key from the same dashboard.

### Installation

1. In your Spotify developer app, add `http://127.0.0.1:8080/callback` as a
   redirect URI and copy the client ID.
2. Clone the repo and create your config:

   ```sh
   git clone https://github.com/baipoonnn/ghostlistener.git
   cd ghostlistener
   cp .env.example .env
   ```

3. In `.env`, set `SPOTIFY_CLIENT_ID`, and set `GHOST_ALLOWED_USERS` to your
   Spotify user ID (the "Username" on your Spotify account page).
4. Build Soloist and store its API key in its volume. It asks for the key:

   ```sh
   docker compose build soloist
   docker compose run --rm -it soloist soloist setup-api-key --data-dir /data
   ```

5. Start both services:

   ```sh
   docker compose up -d
   ```

6. Pair Soloist once: open Spotify on a phone or computer on the same network,
   open the devices list and pick `ghostlistener`. The login is kept in the
   volume.
7. Open `http://127.0.0.1:8080` on the server, sign in with Spotify and pick
   what to play.

On a headless server, reach the dashboard through an SSH tunnel
(`ssh -L 8080:127.0.0.1:8080 server`) or put it behind a reverse proxy with
HTTPS. Spotify only accepts HTTPS redirect URIs, or plain HTTP on 127.0.0.1.
With a proxy, set `GHOST_BASE_URL` to the public URL and register
`<GHOST_BASE_URL>/callback` in your Spotify app.

<p align="right">(<a href="#readme-top">back to top</a>)</p>

## Usage

Playback settings (source, queue, shuffle, grace period, on/off) live in the
dashboard and are saved in the state directory. The dashboard also shows what
is playing, the countdown before ghost takes over, and stats on what ghost and
you have played.

### What it can play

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

### Configuration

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

### Keeping Soloist working

Each Soloist build stops working 89 days after it was made, and Spotify doesn't
allow redistributing it, so there is no published Soloist image. Rebuild it
from Spotify's CDN about once a month:

```sh
docker compose build --pull --no-cache soloist && docker compose up -d
```

The ghostlistener image is published to `ghcr.io/baipoonnn/ghostlistener` for
each release.

### With Podman

`deploy/` has rootless Podman quadlets for ghostlistener and Soloist, so systemd
starts and restarts both containers, and a timer that rebuilds Soloist monthly.
Each file says where it goes and how to build its image.

To build the binary yourself, build the dashboard first, because it is embedded
in the Go binary:

```sh
npm --prefix web ci
npm --prefix web run build
go build -o bin/ghostlistener ./cmd/ghostlistener
```

<p align="right">(<a href="#readme-top">back to top</a>)</p>

## Security

* Sign-in is Spotify OAuth (Authorization Code with PKCE). The first user in
  `GHOST_ALLOWED_USERS` to sign in becomes the linked account, and only that
  account gets in. Both checks run on every request.
* Logging out replaces the key that signs sessions, so every session ends,
  including copies of the cookie.
* Session cookies are HMAC-signed, `HttpOnly`, `SameSite=Lax`, and `Secure`
  when the base URL is HTTPS. Cross-site writes are refused.
* Tokens stay in the state directory (files are mode 600) and are never sent to
  the browser.
* Soloist's WebSocket API has no authentication. Keep it on 127.0.0.1, as the
  provided files do.

Report security problems privately through GitHub's "Report a vulnerability"
button on this repository, not in a public issue.

<p align="right">(<a href="#readme-top">back to top</a>)</p>

## Limits

* Development Mode apps allow only a few users, and the app owner needs Premium.
* One linked account per instance.
* Spotify's Web API can't set shuffle on a Soloist device, so ghostlistener sets
  it through Soloist's own API.
* Spotify publishes no checksum or signature for Soloist builds, so the image
  trusts the HTTPS download from Spotify's CDN.

<p align="right">(<a href="#readme-top">back to top</a>)</p>

## Roadmap

- [x] Take over playback after a grace period and step aside for other devices
- [x] Dashboard with status, settings and listening stats
- [x] Classic mode with a queue, and pool mode
- [x] Docker image and Compose setup
- [ ] Pairing guide on the dashboard for the first run
- [ ] Quiet hours
- [ ] Several linked accounts, each with its own Soloist, settings and stats

See the [open issues][issues-url] for proposed features and known bugs.

<p align="right">(<a href="#readme-top">back to top</a>)</p>

## Contributing

Bug reports and pull requests are welcome. For anything bigger than a small
fix, open an issue first so we can agree on the approach.

1. Fork the project.
2. Run `npm ci` once. It installs commitlint and turns on the commit hook.
3. Create a branch (`git checkout -b fix/short-name`).
4. Commit using [Conventional Commits](https://www.conventionalcommits.org/)
   (`git commit -m "fix: explain the fix"`).
5. Run the checks: `go vet ./...`, `go test ./...` and
   `npm --prefix web run check`. CI runs these plus `govulncheck`.
6. Push the branch and open a pull request.

`go build` and `go test` fail with `pattern all:build: no matching files` until
the dashboard has been built once. For UI work, run the Go server and
`npm --prefix web run dev`, which forwards `/api` and sign-in to Go on port
8080.

<p align="right">(<a href="#readme-top">back to top</a>)</p>

## License

Distributed under the MIT License. See [`LICENSE`](LICENSE) for the full text.

<p align="right">(<a href="#readme-top">back to top</a>)</p>

## Contact

baipoonnn on GitHub: [@baipoonnn](https://github.com/baipoonnn)

Project link: [https://github.com/baipoonnn/ghostlistener](https://github.com/baipoonnn/ghostlistener)

<p align="right">(<a href="#readme-top">back to top</a>)</p>

## Acknowledgments

* [Soloist], Spotify's headless player, which does the playback
* [go-librespot](https://github.com/devgianlu/go-librespot), used for the
  music connection
* [coder/websocket](https://github.com/coder/websocket) for the Soloist
  connection
* [shadcn-svelte](https://www.shadcn-svelte.com/) and
  [Lucide](https://lucide.dev/) for dashboard components and icons
* [Best-README-Template](https://github.com/othneildrew/Best-README-Template)
  for the layout of this README

<p align="right">(<a href="#readme-top">back to top</a>)</p>

[ci-shield]: https://img.shields.io/github/actions/workflow/status/baipoonnn/ghostlistener/ci.yml?branch=main&style=for-the-badge&label=CI
[ci-url]: https://github.com/baipoonnn/ghostlistener/actions/workflows/ci.yml
[issues-shield]: https://img.shields.io/github/issues/baipoonnn/ghostlistener.svg?style=for-the-badge
[issues-url]: https://github.com/baipoonnn/ghostlistener/issues
[stars-shield]: https://img.shields.io/github/stars/baipoonnn/ghostlistener.svg?style=for-the-badge
[stars-url]: https://github.com/baipoonnn/ghostlistener/stargazers
[license-shield]: https://img.shields.io/github/license/baipoonnn/ghostlistener.svg?style=for-the-badge
[license-url]: https://github.com/baipoonnn/ghostlistener/blob/main/LICENSE
[Go-shield]: https://img.shields.io/badge/Go-00ADD8?style=for-the-badge&logo=go&logoColor=white
[Go-url]: https://go.dev/
[Svelte-shield]: https://img.shields.io/badge/Svelte-4A4A55?style=for-the-badge&logo=svelte&logoColor=FF3E00
[Svelte-url]: https://svelte.dev/
[Tailwind-shield]: https://img.shields.io/badge/Tailwind_CSS-0F172A?style=for-the-badge&logo=tailwindcss&logoColor=38BDF8
[Tailwind-url]: https://tailwindcss.com/
[Docker-shield]: https://img.shields.io/badge/Docker-1D63ED?style=for-the-badge&logo=docker&logoColor=white
[Docker-url]: https://www.docker.com/
[Soloist]: https://developer.spotify.com/documentation/soloist
[Spotify developer dashboard]: https://developer.spotify.com/dashboard
