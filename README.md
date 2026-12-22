<p align="center">
  <img src="docs/images/banner.svg" alt="ghostlistener" width="640">
</p>

<h1 align="center">ghostlistener</h1>

<p align="center">
  Keeps Spotify playing on a silent player on your Linux server while you're away.
</p>

<p align="center">
  <a href="https://github.com/baipoonnn/ghostlistener/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/baipoonnn/ghostlistener?label=release"></a>
  <a href="https://github.com/baipoonnn/ghostlistener/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/baipoonnn/ghostlistener/actions/workflows/ci.yml/badge.svg"></a>
  <a href="LICENSE"><img alt="GPL-3.0 license" src="https://img.shields.io/github/license/baipoonnn/ghostlistener"></a>
</p>

<p align="center">
  <a href="https://ghostlistener.pages.dev/"><strong>Website</strong></a> •
  <a href="#install"><strong>Install</strong></a> •
  <a href="#troubleshooting"><strong>Troubleshooting</strong></a> •
  <a href="https://github.com/baipoonnn/ghostlistener/issues/new?labels=bug"><strong>Report a bug</strong></a> •
  <a href="CONTRIBUTING.md"><strong>Contribute</strong></a>
</p>

![The ghostlistener dashboard, with made-up music](docs/images/screenshot.png)

ghostlistener plays Spotify on your server while you're away from it. Press play
on your phone or computer and it pauses. Stop, and after a grace period it
starts again, so the idle hours still count in your listening history.

The player is Spotify Soloist, Spotify's own headless Connect client, with its
sound sent to a PulseAudio null sink. A small Go service with a web dashboard
tells it what to play. Both run as containers under Docker or rootless Podman
on Linux, `x86_64` or `arm64`, so a home server, a mini PC or a 64-bit
Raspberry Pi will do.

> [!WARNING]
> Spotify's terms forbid artificially inflating streams. Running this can get
> the account suspended. Use it on your own account, at your own risk.
> ghostlistener is not affiliated with or endorsed by Spotify.

<h2 id="features"><img src="docs/images/sections/features.svg" alt="Features" width="100%"></h2>

- 👻 Pauses as soon as another device plays, and takes over after a grace
  period you choose.
- 🔀 Mixes playlists, albums, artists and Liked Songs into one shuffled pool.
- 📊 A dashboard with what is playing, a queue, and stats that split your
  listening from ghost's. A short tour explains it on your first visit.
- 🎁 Your year so far, any day of the year: minutes listened, top songs, artists
  and albums, your biggest day, peak hour, streaks and newly found artists.
- 🔒 Sign-in with Spotify, limited to your own account.
- 🔄 Runs as two small containers. Soloist moves to Spotify's newest build on
  its own.

<h2 id="install"><img src="docs/images/sections/install.svg" alt="Install" width="100%"></h2>

### Requirements

You need Linux (`x86_64` or `arm64`, including a Raspberry Pi on a 64-bit OS)
with Docker or Podman, and Spotify Premium. From the
[Spotify developer dashboard](https://developer.spotify.com/dashboard) you need
an app's client ID, with `http://127.0.0.1:4467/callback` as a redirect URI, and
a Soloist API key. [Setting up your Spotify developer app](docs/spotify-app.md)
walks through both.

> [!NOTE]
> Windows and macOS won't work. Docker Desktop runs containers in a VM whose
> host networking passes TCP and UDP ports through but drops mDNS multicast,
> which is how Spotify finds the player on your network.

1. Make a folder and save this in it as `compose.yaml`:

   ```yaml
   services:
     ghostlistener:
       image: ghcr.io/baipoonnn/ghostlistener:latest
       network_mode: host
       environment:
         SPOTIFY_CLIENT_ID: your-spotify-app-client-id
         GHOST_ALLOWED_USERS: your-spotify-username
         # The dashboard's port. If you change it, register
         # http://127.0.0.1:<port>/callback in your Spotify app instead.
         # GHOST_PORT: 4467
         # Set this when the dashboard is reached through a domain, and register
         # <GHOST_BASE_URL>/callback in your Spotify app.
         # GHOST_BASE_URL: https://ghost.example.com
         GHOST_STATE_DIR: /data
       volumes:
         - ghost-data:/data
         # Log plays in the host's time zone, not UTC.
         - /etc/localtime:/etc/localtime:ro
       depends_on:
         - soloist
       restart: unless-stopped

     soloist:
       # Holds no Spotify code. It downloads Soloist from Spotify's CDN on start
       # and moves to newer builds by itself.
       image: ghcr.io/baipoonnn/ghostlistener-soloist:latest
       network_mode: host
       environment:
         # Generate one at developer.spotify.com/dashboard/soloist.
         SOLOIST_API_KEY: your-soloist-api-key
         SOLOIST_DEVICE_NAME: ghostlistener
       volumes:
         - soloist-data:/data
       restart: unless-stopped

   volumes:
     ghost-data:
     soloist-data:
   ```

2. Fill in `SPOTIFY_CLIENT_ID` and `SOLOIST_API_KEY`, and set
   `GHOST_ALLOWED_USERS` to your Spotify user ID (the "Username" on your
   Spotify account page). [The setup guide](docs/spotify-app.md) shows where to
   find each one.
3. Start it:

   ```sh
   docker compose up -d
   ```

4. In the Spotify app on a phone or computer on the same Wi-Fi, start any song,
   open the devices list and pick `ghostlistener` once. Soloist remembers the
   login. To use another name, set `SOLOIST_DEVICE_NAME` on the `soloist`
   service first.
5. Open `http://127.0.0.1:4467`, sign in with Spotify, choose what to play and
   switch ghost on. A new install starts with it off.

On a headless server, reach the dashboard through an SSH tunnel
(`ssh -L 4467:127.0.0.1:4467 your-server`), or put it behind an HTTPS reverse
proxy, set `GHOST_BASE_URL` and register `<GHOST_BASE_URL>/callback` in your
Spotify app.

Using Podman instead? [`deploy/`](deploy) has systemd quadlets for both
containers.

### Troubleshooting

| Problem                                     | What to do                                                                                                                                                                             |
| ------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Running on Windows or macOS                 | Spotify can't see the player through Docker Desktop (see the note above). Use a Linux machine: a mini PC, a Raspberry Pi on a 64-bit OS, or a Linux VM with a bridged network adapter. |
| The player isn't in Spotify's devices list  | Pair from a phone or computer on the same Wi-Fi as the Linux server, not a guest network. Both containers need `network_mode: host`, and a firewall must allow mDNS (UDP port 5353).   |
| The dashboard says "Can't reach the player" | Run `docker compose logs soloist`. Check that `SOLOIST_API_KEY` is set, that the host is Linux `x86_64` or `arm64`, and that both containers use host networking.                      |
| A container stops right after it starts     | Run `docker compose logs`. It names the wrong setting and how to fix it.                                                                                                               |
| Sign-in fails                               | The error page says why and what to do. The startup log prints the redirect URI your Spotify app must list.                                                                            |

<h2 id="updates"><img src="docs/images/sections/updates.svg" alt="Updates" width="100%"></h2>

To update ghostlistener, run this in the folder with `compose.yaml`:

```sh
docker compose pull && docker compose up -d
```

Soloist moves to Spotify's newest build on its own, so it needs no update for
that. With Podman, `systemctl --user enable --now podman-auto-update.timer`
installs new releases automatically.

<h2 id="configuration"><img src="docs/images/sections/configuration.svg" alt="Configuration" width="100%"></h2>

| Variable              | Default                         | Meaning                                                                                                              |
| --------------------- | ------------------------------- | -------------------------------------------------------------------------------------------------------------------- |
| `SPOTIFY_CLIENT_ID`   | (required)                      | Client ID of your Spotify developer app.                                                                             |
| `GHOST_ALLOWED_USERS` | (required)                      | Spotify user IDs allowed to sign in, comma-separated.                                                                |
| `GHOST_PORT`          | `4467`                          | The dashboard's port. Register `http://127.0.0.1:<port>/callback` in your Spotify app when you change it.            |
| `GHOST_BASE_URL`      | `http://127.0.0.1:<GHOST_PORT>` | Where the dashboard is reached.                                                                                      |
| `GHOST_LISTEN`        | `127.0.0.1:<GHOST_PORT>`        | Address the dashboard listens on.                                                                                    |
| `GHOST_POLL_SECONDS`  | `20`                            | How often to ask Spotify what is playing.                                                                            |
| `SOLOIST_DEVICE_NAME` | `ghostlistener`                 | The player's name in Spotify's device list. Set it on the `soloist` service; ghostlistener reads it from the player. |
| `GHOST_UPDATE_CHECK`  | `true`                          | While the dashboard is open, check GitHub for a newer release and show it there.                                     |

The optional music connection in the account menu reads playlists the Web API
won't return, such as other people's. It uses Spotify's private client
protocol, which is a further step away from Spotify's terms.

<h2 id="contributing"><img src="docs/images/sections/contributing.svg" alt="Contributing" width="100%"></h2>

See [CONTRIBUTING.md](CONTRIBUTING.md) to build and test it, and
[SECURITY.md](SECURITY.md) to report a vulnerability. ghostlistener is licensed
under the GPL-3.0, because it builds in
[go-librespot](https://github.com/devgianlu/go-librespot), which is GPL-3.0.
