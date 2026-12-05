<p align="center">
  <img src="docs/images/banner.svg" alt="ghostlistener" width="640">
</p>

<p align="center">
  <a href="https://github.com/baipoonnn/ghostlistener/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/baipoonnn/ghostlistener?label=release"></a>
  <a href="https://github.com/baipoonnn/ghostlistener/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/baipoonnn/ghostlistener/actions/workflows/ci.yml/badge.svg"></a>
  <a href="LICENSE"><img alt="MIT license" src="https://img.shields.io/github/license/baipoonnn/ghostlistener"></a>
</p>

<p align="center">
  <a href="#install"><strong>Install</strong></a> •
  <a href="https://github.com/baipoonnn/ghostlistener/issues/new?labels=bug"><strong>Report a bug</strong></a> •
  <a href="CONTRIBUTING.md"><strong>Contribute</strong></a>
</p>

![The ghostlistener dashboard, with made-up music](docs/images/screenshot.png)

ghostlistener keeps Spotify playing on a silent player on your server while you
are away. Press play on your phone or computer and it steps aside. Stop, and it
takes over again after a few minutes.

> [!WARNING]
> Spotify's terms forbid artificially inflating streams. Running this can get
> the account suspended. Use it on your own account, at your own risk.

<h2 id="features"><img src="docs/images/sections/features.svg" alt="Features" width="100%"></h2>

- 👻 Steps aside as soon as another device plays, and takes over after a grace
  period you choose.
- 🔀 Mixes playlists, albums, artists and Liked Songs into one shuffled pool.
- 📊 A dashboard with what is playing, a queue, and stats that split your
  listening from ghost's.
- 🔒 Sign-in with Spotify, limited to your own account.
- 🔄 Runs as two small containers and updates itself: new releases are pulled
  automatically, and Soloist moves to Spotify's newest build on its own.

<h2 id="install"><img src="docs/images/sections/install.svg" alt="Install" width="100%"></h2>

You need Linux on x86_64 with Docker, Spotify Premium, and an app on the
[Spotify developer dashboard](https://developer.spotify.com/dashboard). In that
app, add `http://127.0.0.1:8080/callback` as a redirect URI, then note the
client ID and create a Soloist API key.

1. Make a folder and save this in it as `compose.yaml`:

   ```yaml
   services:
     ghostlistener:
       image: ghcr.io/baipoonnn/ghostlistener:latest
       network_mode: host
       environment:
         SPOTIFY_CLIENT_ID: your-spotify-app-client-id
         GHOST_ALLOWED_USERS: your-spotify-username
         # Set this when the dashboard is reached through a domain, and register
         # <GHOST_BASE_URL>/callback in your Spotify app.
         # GHOST_BASE_URL: https://ghost.example.com
         GHOST_STATE_DIR: /data
       volumes:
         - ghost-data:/data
         # Log plays in the host's time zone, not UTC.
         - /etc/localtime:/etc/localtime:ro
       labels:
         # Lets the wud service below install new releases.
         - wud.watch=true
         - wud.watch.digest=true
       depends_on:
         - soloist
       restart: unless-stopped

     soloist:
       # Holds no Spotify code. It downloads Soloist from Spotify's CDN on start
       # and moves to newer builds by itself.
       image: ghcr.io/baipoonnn/ghostlistener-soloist:latest
       network_mode: host
       environment:
         SOLOIST_DEVICE_NAME: ghostlistener
       volumes:
         - soloist-data:/data
       labels:
         # Lets the wud service below install new releases.
         - wud.watch=true
         - wud.watch.digest=true
       restart: unless-stopped

     # Installs new ghostlistener releases: it checks GHCR for newer images and
     # recreates the two services above. It touches nothing else on the host.
     wud:
       image: getwud/wud
       environment:
         WUD_WATCHER_LOCAL_WATCHBYDEFAULT: "false"
         WUD_TRIGGER_DOCKER_LOCAL_PRUNE: "true"
       volumes:
         - /var/run/docker.sock:/var/run/docker.sock
       restart: unless-stopped

   volumes:
     ghost-data:
     soloist-data:
   ```

2. Fill in `SPOTIFY_CLIENT_ID`, and set `GHOST_ALLOWED_USERS` to your Spotify
   user ID (the "Username" on your Spotify account page).
3. Store the Soloist API key. The command asks for it:

   ```sh
   docker compose run --rm soloist setup-key
   ```

4. Start it:

   ```sh
   docker compose up -d
   ```

5. In the Spotify app on a phone or computer on the same network, open the
   devices list and pick `ghostlistener` once. Soloist remembers the login.
6. Open `http://127.0.0.1:8080`, sign in with Spotify and choose what to play.

On a headless server, reach the dashboard through an SSH tunnel
(`ssh -L 8080:127.0.0.1:8080 your-server`), or put it behind an HTTPS reverse
proxy, set `GHOST_BASE_URL` and register `<GHOST_BASE_URL>/callback` in your
Spotify app.

Using Podman instead? [`deploy/`](deploy) has systemd quadlets for both
containers.

<h2 id="updates"><img src="docs/images/sections/updates.svg" alt="Updates" width="100%"></h2>

Updates install themselves. The `wud` service in the compose file
([WUD](https://getwud.app)) checks for new ghostlistener images, pulls them
and recreates the containers. It only touches containers labelled
`wud.watch=true`. Soloist also moves to Spotify's newest build on its own.

To update by hand instead, remove the `wud` service and run
`docker compose pull && docker compose up -d`. With Podman,
`systemctl --user enable --now podman-auto-update.timer` does the same.

<h2 id="configuration"><img src="docs/images/sections/configuration.svg" alt="Configuration" width="100%"></h2>

| Variable | Default | Meaning |
| --- | --- | --- |
| `SPOTIFY_CLIENT_ID` | (required) | Client ID of your Spotify developer app. |
| `GHOST_ALLOWED_USERS` | (required) | Spotify user IDs allowed to sign in, comma-separated. |
| `GHOST_BASE_URL` | `http://127.0.0.1:8080` | Where the dashboard is reached. |
| `GHOST_LISTEN` | `127.0.0.1:8080` | Address the dashboard listens on. |
| `GHOST_POLL_SECONDS` | `20` | How often to ask Spotify what is playing. |
| `SOLOIST_DEVICE_NAME` | `ghostlistener` | The player's name in Spotify's device list. Set it on both services. |

The optional music connection in the account menu reads playlists the Web API
won't return, such as other people's. It uses Spotify's private client
protocol, which is a further step away from Spotify's terms.

<h2 id="contributing"><img src="docs/images/sections/contributing.svg" alt="Contributing" width="100%"></h2>

See [CONTRIBUTING.md](CONTRIBUTING.md) to build and test it, and
[SECURITY.md](SECURITY.md) to report a vulnerability. ghostlistener is MIT
licensed.
