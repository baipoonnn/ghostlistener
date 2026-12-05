# Contributing

Bug reports and pull requests are welcome. For anything bigger than a small
fix, open an issue first so we can agree on the approach.

## Setup

```sh
git clone https://github.com/baipoonnn/ghostlistener.git
cd ghostlistener
npm ci                 # commitlint and the commit-msg hook
npm --prefix web ci
npm --prefix web run build
```

The dashboard (SvelteKit, in `web/`) is embedded in the Go binary, so build it
before `go build` or `go test`. Until then they fail with
`pattern all:build: no matching files`.

## Running it

Copy `.env.example` to `.env`, fill in your Spotify app and user ID, then:

```sh
go run ./cmd/ghostlistener
```

For UI work, also run `npm --prefix web run dev`. The dev server forwards
`/api` and sign-in to Go on port 4467, so leave `GHOST_PORT` unset.

## Checks

```sh
go vet ./...
go test ./...
npm --prefix web run check
npm run format:check
```

`npm run format` fixes formatting; Go code uses `gofmt`. CI runs these checks,
`govulncheck` and a build of both container images.

## Commits

Commits follow [Conventional Commits](https://www.conventionalcommits.org/),
for example `fix: keep playing when the queue runs dry`. The commit hook checks
them. Keep each commit to one change.

## Releases

Pushing a tag like `v1.2.3` runs the checks, publishes both images to GHCR as
`:1.2.3`, `:1.2` and `:latest`, then creates the GitHub release with generated
notes. A tag like `v1.3.0-rc1` becomes a pre-release and leaves `:latest` alone.
