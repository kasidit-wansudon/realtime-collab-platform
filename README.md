<p align="center">
  <h1 align="center">Realtime Collab Platform</h1>
  <p align="center">
    A production-grade real-time collaborative document editing platform built with Go, Vue 3, and CRDTs.
  </p>
</p>

<p align="center">
  <a href="https://github.com/kasidit-wansudon/realtime-collab-platform/actions/workflows/ci.yml">
    <img src="https://github.com/kasidit-wansudon/realtime-collab-platform/actions/workflows/ci.yml/badge.svg" alt="CI">
  </a>
  <img src="https://img.shields.io/badge/Go-1.22-00ADD8?logo=go&logoColor=white" alt="Go 1.22">
  <img src="https://img.shields.io/badge/Vue-3.4-4FC08D?logo=vuedotjs&logoColor=white" alt="Vue 3">
  <img src="https://img.shields.io/badge/TypeScript-5.3-3178C6?logo=typescript&logoColor=white" alt="TypeScript">
  <img src="https://img.shields.io/badge/License-MIT-yellow.svg" alt="MIT License">
  <img src="https://img.shields.io/badge/Docker-Ready-2496ED?logo=docker&logoColor=white" alt="Docker">
</p>

---

## Architecture

```
┌─────────────────────────────────────────────────────────────────────┐
│                        Frontend (Vue 3 + TS)                        │
│                                                                     │
│   ┌──────────┐  ┌───────────┐  ┌──────────┐  ┌─────────────────┐  │
│   │  Editor   │  │ Presence  │  │ Sidebar  │  │ Markdown Preview│  │
│   └─────┬────┘  └─────┬─────┘  └────┬─────┘  └─────────────────┘  │
│         │              │              │                              │
│   ┌─────┴──────────────┴──────────────┴──────┐                      │
│   │          Pinia Store Layer               │                      │
│   │     (auth · room · editor stores)        │                      │
│   └─────────────────┬────────────────────────┘                      │
│                     │                                                │
│   ┌─────────────────┴────────────────────────┐                      │
│   │   WebSocket Client (auto-reconnect)      │                      │
│   │   + Yjs CRDT Provider                    │                      │
│   └─────────────────┬────────────────────────┘                      │
└─────────────────────┼───────────────────────────────────────────────┘
                      │  WebSocket + REST API
┌─────────────────────┼───────────────────────────────────────────────┐
│                     │        Backend (Go + Gin)                      │
│   ┌─────────────────┴────────────────────────┐                      │
│   │          WebSocket Hub                   │                      │
│   │   (goroutine per connection)             │                      │
│   └──┬──────────┬──────────┬─────────────────┘                      │
│      │          │          │                                         │
│   ┌──┴───┐  ┌──┴─────┐  ┌┴────────┐  ┌──────────┐                 │
│   │ Auth │  │  Room   │  │  CRDT   │  │ Storage  │                 │
│   │(JWT) │  │ Manager │  │ Engine  │  │  (S3)    │                 │
│   └──┬───┘  └──┬─────┘  └──┬──────┘  └──┬───────┘                 │
│      │         │            │             │                          │
└──────┼─────────┼────────────┼─────────────┼─────────────────────────┘
       │         │            │             │
┌──────┼─────────┼────────────┼─────────────┼─────────────────────────┐
│      │    ┌────┴─────┐ ┌───┴──────┐ ┌────┴──────┐                  │
│      │    │PostgreSQL│ │  Redis   │ │   MinIO   │                  │
│      │    │  (data)  │ │(pub/sub) │ │   (S3)    │                  │
│      │    └──────────┘ └──────────┘ └───────────┘                  │
│                       Infrastructure                                │
└─────────────────────────────────────────────────────────────────────┘
```

## Features

- [x] **Real-time Collaborative Editing** — CRDT-based (Yjs) conflict-free document synchronization
- [x] **WebSocket Hub** — Goroutine-per-connection pattern with read/write pumps
- [x] **Live Presence** — See who's online with colored avatars and cursor positions
- [x] **JWT Authentication** — Access tokens (24h) + refresh tokens (7d) with middleware protection
- [x] **Google OAuth2** — One-click sign-in with Google
- [x] **Room Management** — Create, join, and manage collaborative rooms with invitations
- [x] **Document Versioning** — Full version history with snapshot support
- [x] **Markdown Preview** — Live rendered markdown with syntax highlighting
- [x] **S3-Compatible Storage** — File attachments via MinIO (S3 API compatible)
- [x] **Redis Pub/Sub** — Horizontal scaling across multiple server instances
- [x] **Auto-Reconnect** — WebSocket client with exponential backoff reconnection
- [x] **Dockerized** — Full docker-compose stack with health checks
- [x] **CI/CD Pipeline** — GitHub Actions with build, test, vet, and type-check stages
- [x] **Graceful Shutdown** — Clean server shutdown with in-flight request completion

## Tech Stack

| Layer          | Technology                                     |
|----------------|-----------------------------------------------|
| **Frontend**   | Vue 3, TypeScript, Vite, Tailwind CSS, Pinia  |
| **Backend**    | Go 1.22, Gin, Gorilla WebSocket               |
| **CRDT**       | Yjs (frontend) + custom sync engine (backend) |
| **Auth**       | JWT (HMAC-SHA256), Google OAuth2               |
| **Database**   | PostgreSQL 16                                  |
| **Cache/PubSub** | Redis 7                                     |
| **Storage**    | MinIO (S3-compatible)                          |
| **Containers** | Docker, Docker Compose                         |
| **CI**         | GitHub Actions                                 |

## Quick Start

### Prerequisites

- [Docker](https://docs.docker.com/get-docker/) and [Docker Compose](https://docs.docker.com/compose/install/)

### Run with Docker Compose

```bash
# Clone the repository
git clone https://github.com/kasidit-wansudon/realtime-collab-platform.git
cd realtime-collab-platform

# Start all services
make docker-up

# Or directly with docker-compose
docker-compose -f deployments/docker-compose.yml up --build -d
```

The application will be available at:

| Service    | URL                          |
|------------|------------------------------|
| Frontend   | http://localhost:3000        |
| Backend API| http://localhost:8080        |
| MinIO Console | http://localhost:9001    |

### Local Development

```bash
# Backend
cd backend
go run ./cmd/server

# Frontend (separate terminal)
cd frontend
npm ci
npm run dev
```

### Environment Variables

| Variable        | Default                          | Description                  |
|-----------------|----------------------------------|------------------------------|
| `PORT`          | `8080`                           | Backend server port          |
| `ENV`           | `development`                    | Environment mode             |
| `JWT_SECRET`    | `change-me-in-production`        | JWT signing secret           |
| `REDIS_URL`     | `localhost:6379`                 | Redis connection URL         |
| `DATABASE_URL`  | `postgres://...`                 | PostgreSQL connection string |
| `CORS_ORIGIN`   | `http://localhost:5173`          | Allowed CORS origin          |
| `S3_ENDPOINT`   | `localhost:9000`                 | S3/MinIO endpoint            |
| `S3_ACCESS_KEY` | `minioadmin`                     | S3 access key                |
| `S3_SECRET_KEY` | `minioadmin`                     | S3 secret key                |
| `S3_BUCKET`     | `collab-files`                   | S3 bucket name               |

## Project Structure

```
.
├── backend/
│   ├── cmd/server/          # Application entry point
│   │   └── main.go          # Server bootstrap, graceful shutdown
│   ├── internal/
│   │   ├── api/             # REST API handlers
│   │   ├── auth/            # JWT + OAuth2 authentication
│   │   ├── crdt/            # CRDT sync engine (Yjs protocol)
│   │   ├── models/          # Domain models
│   │   ├── room/            # Room management service
│   │   ├── storage/         # S3-compatible file storage
│   │   └── ws/              # WebSocket hub & client management
│   ├── go.mod
│   └── go.sum
├── frontend/
│   ├── src/
│   │   ├── components/      # Vue components (Editor, Sidebar, etc.)
│   │   ├── composables/     # Composition API hooks
│   │   ├── stores/          # Pinia state stores
│   │   ├── views/           # Page views
│   │   ├── websocket/       # WebSocket client
│   │   ├── types/           # TypeScript type definitions
│   │   └── router/          # Vue Router config
│   ├── package.json
│   └── vite.config.ts
├── deployments/
│   ├── docker-compose.yml   # Full stack orchestration
│   ├── Dockerfile.backend   # Multi-stage Go build
│   └── Dockerfile.frontend  # Multi-stage Vue build + Nginx
├── docs/
│   └── architecture.md      # Detailed architecture documentation
├── .github/workflows/
│   └── ci.yml               # GitHub Actions CI pipeline
├── Makefile                 # Build, test, and run commands
└── README.md
```

## API Endpoints

### Authentication
| Method | Path                      | Description           |
|--------|---------------------------|-----------------------|
| POST   | `/api/auth/register`      | Register new user     |
| POST   | `/api/auth/login`         | Login with credentials|
| POST   | `/api/auth/google`        | Google OAuth2 login   |
| GET    | `/api/auth/google/callback` | OAuth2 callback     |
| POST   | `/api/auth/refresh`       | Refresh access token  |

### Rooms (Protected)
| Method | Path                                  | Description            |
|--------|---------------------------------------|------------------------|
| GET    | `/api/rooms`                          | List all rooms         |
| POST   | `/api/rooms`                          | Create a room          |
| GET    | `/api/rooms/:id`                      | Get room details       |
| PUT    | `/api/rooms/:id`                      | Update room            |
| DELETE | `/api/rooms/:id`                      | Delete room            |
| GET    | `/api/rooms/:id/members`              | List room members      |
| POST   | `/api/rooms/:id/invite`               | Invite user to room    |
| GET    | `/api/rooms/:id/documents`            | List room documents    |
| POST   | `/api/rooms/:id/documents`            | Create document        |
| GET    | `/api/rooms/:id/documents/:docId/versions` | List doc versions |
| POST   | `/api/rooms/:id/documents/:docId/versions` | Create doc version |
| POST   | `/api/rooms/:id/files`                | Upload file            |
| GET    | `/api/rooms/:id/files/:fileId`        | Download file          |

### WebSocket
| Path  | Description                                      |
|-------|--------------------------------------------------|
| `/ws` | WebSocket endpoint (token auth via query param)  |

## Screenshots

> Screenshots will be added after the first release.

<p align="center">
  <img src="docs/screenshots/editor.png" alt="Editor View" width="800">
  <br>
  <em>Collaborative editor with live presence and markdown preview</em>
</p>

## Testing

```bash
# Run backend tests
make test-backend

# Run backend tests with coverage
make test-backend-coverage

# Lint backend code
make lint-backend
```

## Contributing

Contributions are welcome! Please follow these steps:

1. Fork the repository
2. Create a feature branch (`git checkout -b feature/amazing-feature`)
3. Commit your changes (`git commit -m 'Add amazing feature'`)
4. Push to the branch (`git push origin feature/amazing-feature`)
5. Open a Pull Request

Please make sure to:
- Write tests for new functionality
- Run `make lint` before submitting
- Follow the existing code style

## License

This project is licensed under the MIT License — see the [LICENSE](LICENSE) file for details.
