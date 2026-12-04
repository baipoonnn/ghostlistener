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

## Contributing

Commits follow [Conventional Commits](https://www.conventionalcommits.org/).
Run `npm ci` after cloning to install commitlint and enable the commit hook.
