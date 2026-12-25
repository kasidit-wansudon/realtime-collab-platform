# Realtime Collab Platform

[![CI](https://github.com/kasidit-wansudon/realtime-collab-platform/actions/workflows/ci.yml/badge.svg)](https://github.com/kasidit-wansudon/realtime-collab-platform/actions/workflows/ci.yml)

Write Markdown documents together in the browser. Go server, Vue 3 page, [Yjs](https://yjs.dev) for merging.

![The editor with two people in one document](docs/screenshots/editor.png)

Portfolio project, started in March 2026 and completed in December 2026. It works and is tested, but there is no public installation.

## What it does

- Several people edit one document at the same time and see each other's cursors
- If the connection breaks, everyone keeps writing; the changes are merged when it is back. Until then they are only in the open page, which asks before you leave it
- Rooms with several documents; invite others with a link, as editor or as reader
- Public rooms that everyone with an account can read
- Live Markdown preview, saved versions that can be restored
- Repeated attempts to sign in are slowed down; changing the password signs out all other browsers
- A recovery code, shown once after signing up, opens the account again when the password is forgotten
- Works on phones and computers

## Run it

With Docker:

```bash
docker compose -f deployments/docker-compose.yml up --build -d
```

Then open http://localhost:3000. The data is in the volume `collab_data`.

Without Docker (Go 1.26 and Node 20.19 or newer; Go 1.21 or newer downloads 1.26 by itself):

```bash
cd backend && go run ./cmd/server          # terminal 1

cd frontend && npm ci && npm run dev       # terminal 2, http://localhost:5173
```

To see it work, open a room in one browser window, click "Share", and open the link in a private window with a second account.

| Variable     | Default          |                                                                  |
|--------------|------------------|------------------------------------------------------------------|
| `PORT`       | `8080`           | port of the server                                               |
| `DB_PATH`    | `data/collab.db` | SQLite file, created on first start (in Docker `/data/collab.db`) |
| `JWT_SECRET` | random, kept in the database | key for signing tokens                               |
| `TRUSTED_PROXIES` | nobody      | addresses or networks of the proxies in front, separated by commas, see below |
| `ENV`        |                  | `production` writes logs as JSON                                 |

## Forgotten password

The server sends no email. Instead everybody gets a recovery code of 20 letters and numbers after signing up. "Forgot your password?" on the sign-in page takes the email address, this code and a new password. It signs out all other browsers and shows the next code, because each code works once.

The code is shown only at that moment; the server keeps just a hash. "Account" in the menu makes a new one, which needs the current password. Accounts from before there were codes get a hint to make one. Whoever has neither password nor code cannot be let in again.

## Behind a proxy

Attempts to sign in are counted by address, so the server has to know the address of the visitor. By default it takes the one that connects and ignores the `X-Forwarded-For` header, because every visitor can send one.

- With Docker nothing is to do: nginx sets the header, and the backend believes the private networks that Docker uses. (Docker Desktop on a Mac or on Windows shows all visitors under one address, so they share the attempts. That is enough for trying it out.)
- If you put another proxy in front of that nginx, for example for HTTPS, tell nginx to believe it with `set_real_ip_from` and `real_ip_header X-Forwarded-For` in `deployments/nginx.conf`. Without that all visitors have the same address and share the same few attempts.
- If a proxy talks to the Go server directly, put its address into `TRUSTED_PROXIES`, and only that one.

## Test

```bash
make test
```

The Go tests start the complete server and check accounts, recovery codes, the limits for attempts, rights, invite links and editing over real WebSockets, including a restart. The frontend tests check the synchronisation (offline changes on both sides, dead connections, compaction, expired tokens), undo, the preview, the question before unsaved text is lost, changing the password, the pages for the recovery code, and what a page shows when somebody else changes or deletes a document or the room.

## Where things are

```
backend/cmd/server        start and shutdown
backend/internal/api      REST routes
backend/internal/auth     accounts, tokens, recovery codes
backend/internal/limit    limits for attempts, address of the visitor
backend/internal/room     rooms, documents, versions and who may do what
backend/internal/ws       WebSocket hub, description of the messages
backend/internal/crdt     stored updates
backend/internal/store    SQLite tables
frontend/src/collab       the other end of the WebSocket
frontend/src/components   editor, preview, dialogs
deployments/              Docker files
```

[docs/architecture.md](docs/architecture.md) explains how editing works and what each role may do.

## What it does not do

- One server process only, see [Limits](docs/architecture.md#limits)
- A document can have at most 4 MB of text
- The server sends no email: addresses are not verified, and a forgotten password can only be replaced with the recovery code
- No HTTPS of its own. Put a proxy with HTTPS in front before opening it to the internet
- Attempts are only limited for signing in, signing up, recovery codes and the current password, not for other requests
- No file uploads, no comments, no sign-in with Google

## License

[MIT](LICENSE)
