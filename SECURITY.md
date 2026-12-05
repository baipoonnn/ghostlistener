# Security

## Reporting a problem

Report security problems privately through the "Report a vulnerability" button
on the repository's Security tab, not in a public issue. Include what you found
and how to reproduce it.

## How ghostlistener protects your account

- Sign-in is Spotify OAuth (Authorization Code with PKCE). The first user in
  `GHOST_ALLOWED_USERS` to sign in becomes the linked account, and only that
  account gets in. Both checks run on every request. Removing the linked
  account from `GHOST_ALLOWED_USERS` stops ghost playing for it. Another
  account never takes over the same data: its history, settings and Soloist's
  login stay with the first account, so a new owner starts with fresh data
  folders for both containers.
- Session cookies are HMAC-signed, `HttpOnly`, `SameSite=Lax`, and `Secure`
  when the base URL is HTTPS. Cross-site writes are refused.
- Logging out replaces the key that signs sessions, so every session ends,
  including copies of the cookie.
- Tokens stay in the state directory (files are mode 600) and are never sent to
  the browser.
- The ghostlistener image is distroless and runs as a non-root user.

## Things to know when you deploy it

- Soloist's WebSocket API has no authentication. Keep it on 127.0.0.1, as the
  provided files do.
- Keep `GHOST_LISTEN` on 127.0.0.1 and put a reverse proxy with HTTPS in front
  if the dashboard is reached from other machines.
- Spotify publishes no checksum or signature for Soloist builds, so the Soloist
  container trusts the HTTPS download from Spotify's CDN.
