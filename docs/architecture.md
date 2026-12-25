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

All checks are in `internal/room`, used by the REST API and the WebSocket. When rights end (member removed, room made private or deleted) open connections are closed at once, and the page says why the document is gone. The others may still see the name of that person for up to 30 seconds, as after a lost connection. A page without an open document has no connection; it asks every five seconds. New and renamed documents of others appear within 15 seconds, because the page also asks while a document is open.

An invite link works for everybody who has it, for seven days. When the owner removes a member, all links of the room end, because the removed person knows one; new links can be made at once. Leaving a room does not end them.

## Accounts

Passwords are stored as bcrypt hashes. Signing in starts a session, a row in the database, and gives an access token (24 hours) and a refresh token (7 days, renewed with use). Both are signed with a key that is created on first start and kept in the database, or with `JWT_SECRET` if set, and both are only valid while the session exists.

Changing the password needs the current one. It ends all sessions of the user and closes their WebSockets, also those of the browser that asks, because somebody else may have copied its tokens. That browser gets a new session in the answer and connects again. "Sign out" only makes the browser forget its tokens.

### Recovery code

The way back in without the password, because no email is sent. A code has 100 random bits, written as 20 characters without I, L, O and U; small letters, spaces and O for 0 are understood. 100 bits cannot be guessed, so the table `recovery_codes` has a plain SHA-256 hash of it. The code itself is only in the answer that creates it, and the page does not store it.

| Request | needs | result |
|---|---|---|
| `POST /api/auth/register` | | the account and its first code |
| `POST /api/auth/recover` | email address, code, new password | new password, all sessions and WebSockets of the user end, a new session, the next code |
| `POST /api/auth/recovery-code` | a session and the current password | a new code, the one before stops working |

An unknown address, a wrong code and a used code get the same answer. The code is checked again in the transaction that replaces it, so only one of two requests at the same time can use it. A session, or a new code, is only created while the password that was checked is still the current one; somebody who knows the old password and is signing in during a recovery gets nothing.

Changing the password keeps the code. Somebody who knew the old password could have made one of their own, so the page then shows when the code was made and offers a new one.

### Attempts

Each limit allows some attempts at once and then one per interval. The wait for the next attempt is never longer than one interval, however many were refused before.

| | counted by | at once | then one per |
|---|---|---|---|
| Sign in, wrong passwords only | address | 20 | 30 seconds |
| | address and account | 5 | minute |
| | account, all unknown browsers together | 100 | 15 seconds |
| | known browser | 5 | minute |
| Sign up | address | 20 | 3 minutes |
| | email address | 5 | 15 seconds |
| Recovery code, wrong codes only | address | 20 | 30 seconds |
| | address and account | 5 | minute |
| | known browser | 5 | minute |
| Current password, to change it or for a new code | session | 5 | minute |

A limit per account alone would be a tool for locking people out: whoever sends enough wrong passwords for an email address uses up the attempts of its owner. Therefore a browser that has signed in to the account before is known by a cookie and has attempts of its own, which nobody else can use up. The cookie gives no access, and it is worth nothing after the password was changed. Sessions that exist are never affected.

Recovery codes are counted apart from passwords, because whoever needs one has often used up the attempts to sign in. They have no limit per account: it would not make a code of 100 random bits any safer, and could only keep the owner out.

What remains: while somebody tries passwords from many addresses at the same time, the owner may have to try several times to sign in with a browser that is new to the account. The same is true for a new browser that shares its address with the attacker.

An IPv6 address counts by its /64 network, because one customer gets at least that many. The counters are in memory and start again with the server. Which address counts behind a proxy is described in the [README](../README.md#behind-a-proxy).

## Limits

One server process. The hub is in memory and SQLite is a file next to it; running several servers would need a shared database and a message channel between them. A document can have 4 MB of text; the editor refuses to insert more, because a larger one could not be saved as a version. A single WebSocket message may have 16 MB, one with a cursor 16 KB.
