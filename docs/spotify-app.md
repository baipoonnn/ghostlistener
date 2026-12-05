# Setting up your Spotify developer app

ghostlistener runs on your own Spotify developer app, so it never shares an app
or a key with anyone else's install. You need two things from
[Spotify for Developers](https://developer.spotify.com/dashboard):

- the **Client ID** of an app you create, for signing in and reading what is
  playing, and
- a **Soloist API key**, for the silent player.

Both need a Spotify Premium account. Sign in to the dashboard with the account
ghostlistener will play on.

## Create the app

1. Open the [dashboard](https://developer.spotify.com/dashboard) and click
   **Create app**.
2. Fill in the form:

   | Field           | What to enter                                                                                    |
   | --------------- | ------------------------------------------------------------------------------------------------ |
   | App name        | Anything, such as `ghostlistener`. Spotify shows it on the sign-in screen.                       |
   | App description | Anything, such as `Keeps my Spotify playing while I'm away`.                                     |
   | Website         | Leave it empty, or link your fork.                                                               |
   | Redirect URIs   | `http://127.0.0.1:4467/callback`, then click **Add**. See [the redirect URI](#the-redirect-uri). |
   | APIs used       | Tick **Web API**.                                                                                |

3. Accept the Developer Terms of Service and click **Save**.
4. On the app's page, open **Settings** and copy the **Client ID** into
   `SPOTIFY_CLIENT_ID`. ghostlistener signs in with PKCE, so it doesn't need
   the client secret. Leave the secret where it is.

## The redirect URI

Spotify sends you back to this address after you sign in, and it refuses any
address that isn't listed in the app exactly as ghostlistener sends it. The
startup log prints the one ghostlistener uses (`redirect_uri=...`).

| How you reach the dashboard                    | Redirect URI to add                                                       |
| ---------------------------------------------- | ------------------------------------------------------------------------- |
| On the server itself, or through an SSH tunnel | `http://127.0.0.1:4467/callback`                                          |
| With `GHOST_PORT` set to another port          | `http://127.0.0.1:<that port>/callback`                                   |
| Through a domain, with `GHOST_BASE_URL` set    | `<GHOST_BASE_URL>/callback`, such as `https://ghost.example.com/callback` |

Spotify's rules for redirect URIs:

- `http://` only works for the loopback address `127.0.0.1` (or `[::1]`).
  Anything else needs `https://`.
- `localhost` is not allowed. Use `127.0.0.1`.
- The port and path must match exactly. You can list several URIs if you reach
  the dashboard more than one way.

## Create the Soloist API key

1. Open [Spotify Soloist API Key](https://developer.spotify.com/dashboard/soloist)
   in the same dashboard.
2. Accept Spotify's terms if it asks.
3. Generate a key and copy it into `SOLOIST_API_KEY` on the `soloist` service.

The key belongs to the account that made it. Don't share it, and treat files and
screenshots that contain it as private.

## Find your username

`GHOST_ALLOWED_USERS` takes your Spotify user ID, which Spotify calls
**Username**. You'll find it on your
[account page](https://www.spotify.com/account/profile/). It is usually a mix of
letters and numbers, not your display name.

## Other people

A new app runs in Development mode. The account that created the app can sign in
straight away. Anyone else needs two steps:

1. In the app's **User Management** page, add their name and the email address
   of their Spotify account. Spotify limits how many people a Development mode
   app can have.
2. Add their username to `GHOST_ALLOWED_USERS`, comma-separated.

ghostlistener currently plays for one account at a time, so this is mostly
useful for letting someone else see the dashboard.

## If something goes wrong

| What you see                                        | What to check                                                                                           |
| --------------------------------------------------- | ------------------------------------------------------------------------------------------------------- |
| Spotify says `INVALID_CLIENT: Invalid redirect URI` | The redirect URI in the app doesn't match the one in ghostlistener's startup log. Copy it from the log. |
| Spotify says `INVALID_CLIENT: Invalid client`       | `SPOTIFY_CLIENT_ID` has a typo, or the app was deleted.                                                 |
| ghostlistener refuses your account after sign-in    | Your username isn't in `GHOST_ALLOWED_USERS`, or another account is in it. The error page says which.   |
| The `soloist` container stops right after starting  | `SOLOIST_API_KEY` is missing or still the example value. `docker compose logs soloist` says which.      |
