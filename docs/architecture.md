# Architecture

## System Overview

The Realtime Collab Platform is a full-stack application enabling real-time collaborative document editing. It uses WebSocket connections for low-latency communication and CRDTs (Conflict-free Replicated Data Types) via Yjs for conflict-free data synchronization.

## Architecture Diagram

```
┌─────────────────────────────────────────────────────────────────┐
│                        Frontend (Vue 3)                        │
│  ┌─────────┐  ┌──────────┐  ┌───────────┐  ┌───────────────┐  │
│  │ Editor  │  │ Presence │  │  Sidebar  │  │ MD Preview    │  │
│  └────┬────┘  └────┬─────┘  └─────┬─────┘  └───────────────┘  │
│       │            │              │                              │
│  ┌────┴────────────┴──────────────┴─────┐                      │
│  │           Pinia Store Layer          │                      │
│  │  (auth, room, editor)               │                      │
│  └────────────────┬─────────────────────┘                      │
│                   │                                             │
│  ┌────────────────┴─────────────────────┐                      │
│  │  WebSocket Client (auto-reconnect)   │                      │
│  │  + Yjs CRDT Provider                 │                      │
│  └────────────────┬─────────────────────┘                      │
└───────────────────┼─────────────────────────────────────────────┘
                    │ WebSocket / HTTP
┌───────────────────┼─────────────────────────────────────────────┐
│                   │       Backend (Go + Gin)                    │
│  ┌────────────────┴─────────────────────┐                      │
│  │       WebSocket Hub                  │                      │
│  │  (goroutine per connection)          │                      │
│  └──┬───────────┬───────────┬───────────┘                      │
│     │           │           │                                   │
│  ┌──┴──┐  ┌────┴────┐  ┌──┴──────┐  ┌──────────┐             │
│  │Auth │  │  Room   │  │  CRDT   │  │ Storage  │             │
│  │(JWT)│  │ Manager │  │ Engine  │  │  (S3)    │             │
│  └──┬──┘  └────┬────┘  └────┬────┘  └────┬─────┘             │
│     │          │             │             │                    │
└─────┼──────────┼─────────────┼─────────────┼────────────────────┘
      │          │             │             │
┌─────┼──────────┼─────────────┼─────────────┼────────────────────┐
│     │     ┌────┴────┐  ┌────┴────┐  ┌─────┴─────┐             │
│     │     │ Postgres│  │  Redis  │  │   MinIO   │             │
│     │     │  (data) │  │(pub/sub)│  │   (S3)    │             │
│     │     └─────────┘  └─────────┘  └───────────┘             │
│                    Infrastructure                               │
└─────────────────────────────────────────────────────────────────┘
```

## Key Design Decisions

### CRDT-based Conflict Resolution
We use Yjs, a CRDT implementation, to handle concurrent edits. This means:
- No server-side operational transformation needed
- Offline editing support (changes merge when reconnected)
- Guaranteed convergence across all clients

### WebSocket Hub Pattern
The Go backend uses a hub-and-spoke pattern for WebSocket management:
- One goroutine per connection (read + write pumps)
- Central hub manages room subscriptions
- Redis pub/sub enables horizontal scaling across multiple server instances

### State Management
- **Frontend**: Pinia stores provide reactive state for auth, rooms, and editor content
- **Backend**: In-memory maps for development, PostgreSQL for persistence

### Authentication Flow
1. User authenticates via email/password or Google OAuth2
2. Server issues JWT access token (24h) + refresh token (7d)
3. WebSocket connections authenticated via query parameter token
4. JWT middleware protects all REST API endpoints

## Data Flow

### Document Edit Flow
1. User types in editor → local Yjs document updated
2. Yjs generates update → sent via WebSocket to server
3. Server broadcasts update to all room clients via Hub
4. Server publishes to Redis for cross-instance delivery
5. Other clients apply update to their local Yjs document
6. Periodic snapshots saved to PostgreSQL for persistence

### Presence Flow
1. Client connects → server adds to room client list
2. Server broadcasts updated presence to all room clients
3. Cursor movements sent as lightweight WebSocket messages
4. Client disconnect → presence removed, broadcast updated
