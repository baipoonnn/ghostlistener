# ghostlistener

Self-hosted app that keeps a Spotify playlist playing on a silent, headless
device while you are not listening. Start playing on your phone or desktop and
it steps aside; stop, and it picks up again after a grace period.

Status: early development. Nothing to install yet.

## Planned

- Low RAM, no sound output needed.
- Web dashboard: status, playlist picker, grace period, listening stats.
- Sign in with Spotify; access limited to allowed accounts.

## Requirements

- Spotify Premium.
- Your own Spotify developer app (Development Mode).

## Risk

Spotify's terms forbid artificially inflating streams. Running this can get an
account suspended. Use it on your own account and at your own risk.

## Building from source

The dashboard (SvelteKit, in `web/`) is built to static files and embedded in
the Go binary, so build it first:

```sh
npm --prefix web ci
npm --prefix web run build
go build -o bin/ghostlistener ./cmd/ghostlistener
```

`go build` and `go test` fail with `pattern all:build: no matching files`
until the dashboard has been built once. For UI work, run the Go server and
`npm --prefix web run dev`; the dev server forwards `/api` and sign-in to Go
on port 8080.

## Contributing

Commits follow [Conventional Commits](https://www.conventionalcommits.org/).
Run `npm ci` after cloning to install commitlint and enable the commit hook.
