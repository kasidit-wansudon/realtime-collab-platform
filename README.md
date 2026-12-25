# Realtime Collab Platform

[![CI](https://github.com/kasidit-wansudon/realtime-collab-platform/actions/workflows/ci.yml/badge.svg)](https://github.com/kasidit-wansudon/realtime-collab-platform/actions/workflows/ci.yml)

Write Markdown documents together in the browser. Go server, Vue 3 page, [Yjs](https://yjs.dev) for merging.

![The editor with two people in one document](docs/screenshots/editor.png)

Portfolio project, started in March 2026 and completed in December 2026. It works and is tested, but there is no public installation.

## What it does

- Several people edit one document at the same time and see each other's cursors
- If the connection breaks, everyone keeps writing; the changes are merged when it is back
- Rooms with several documents; invite others with a link, as editor or as reader
- Public rooms that everyone with an account can read
- Live Markdown preview, saved versions that can be restored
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
| `ENV`        |                  | `production` writes logs as JSON                                 |

## Test

```bash
make test
```

The Go tests start the complete server and check accounts, rights and editing over real WebSockets, including a restart. The frontend tests check the synchronisation: offline changes on both sides, compaction, expired tokens.

## Where things are

```
backend/cmd/server        start and shutdown
backend/internal/api      REST routes
backend/internal/auth     accounts and tokens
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
- Email addresses are not verified, forgotten passwords cannot be reset, and there is no limit on sign-in attempts. Put it behind HTTPS and a rate limit before opening it to the internet
- No file uploads, no comments, no sign-in with Google

## License

[MIT](LICENSE)
