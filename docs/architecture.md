# Architecture

```
Browser                                   Go server
┌───────────────────────────┐             ┌──────────────────────────────┐
│ Vue views, Pinia stores   │── REST ────►│ api    routes, answers       │
│                           │             │ auth   accounts, tokens      │
│ CodeMirror ◄─► Yjs text   │             │ room   rooms and rights      │
│                 │         │             │                              │
│          CollabProvider   │◄─ WebSocket►│ ws     one hub for all docs  │
└───────────────────────────┘             │ crdt   list of updates       │
                                          │ store  SQLite file           │
                                          └──────────────────────────────┘
```

## Editing

The text of a document is a [Yjs](https://yjs.dev) `Y.Text`. Every change produces a small binary update. Updates can be applied in any order, and twice, with the same result; that is what makes merging free of conflicts.

The server uses this property and never looks into an update. A document on the server is the list of its updates:

1. A browser connects to `/ws` and sends its access token and the document ID.
2. The server checks the rights and sends all stored updates.
3. The browser applies them, compares the result with its own copy and sends what the server lacks. This is how changes made offline get through.
4. From then on every change goes to the server, which stores it, confirms it ("Saved" in the page) and passes it to the other browsers.

The list would grow forever. So a browser that receives more than 200 updates sends back one update that contains them all, and the server replaces the old ones. Updates that arrive in the meantime have a higher number and stay.

Storing and sending happen under one lock. Therefore a browser gets each update either in the first list or as a message after it, never neither.

Cursors and names use the awareness protocol of Yjs. The server passes these messages on and does not store them. The names in them come from the browsers, so a member could show a false name next to a cursor; the authors of saved versions come from the server and cannot be faked.

The exact messages are described at the top of [`backend/internal/ws/hub.go`](../backend/internal/ws/hub.go).

## Rights

| | read | edit, documents, versions | rename or delete room, invite, remove members |
|---|---|---|---|
| Owner | yes | yes | yes |
| Editor | yes | yes | no |
| Viewer | yes | no | no |
| Visitor of a public room | yes, without the member list | no | no |
| Everyone else | the room looks as if it did not exist | no | no |

All checks are in `internal/room`, used by the REST API and the WebSocket. When rights end (member removed, room made private or deleted) open connections are closed at once.

## Accounts

Passwords are stored as bcrypt hashes. Signing in gives an access token (24 hours) and a refresh token (7 days), both signed with a key that is created on first start and kept in the database, or with `JWT_SECRET` if set. Tokens cannot be revoked one by one: changing the key signs everybody out.

## Limits

One server process. The hub is in memory and SQLite is a file next to it; running several servers would need a shared database and a message channel between them. A single WebSocket message may have 16 MB.
