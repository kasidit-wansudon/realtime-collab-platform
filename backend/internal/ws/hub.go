// Package ws synchronises documents between browsers over WebSockets.
//
// A browser opens /ws and sends one text message {"token": "...", "document": "..."}.
// After that all messages are binary, the first byte is the kind:
//
//	browser to server                       server to browser
//	0 update                                0 number, update (from another browser)
//	1 awareness (cursors, names)            1 awareness of another browser
//	2 number, state that replaces           2 number of the last update, then all stored
//	  all updates up to that number           updates, each with its length before it
//	                                        3 number: your update is stored
//	                                        4 somebody joined: send your awareness again
//	                                        5 nothing, sent every 30 seconds: a browser that
//	                                          hears nothing knows that the line is dead
//
// Numbers are 8 bytes, lengths 4 bytes, big endian.
package ws

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/rs/zerolog/log"

	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/auth"
	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/crdt"
	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/models"
	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/room"
)

const (
	writeWait      = 10 * time.Second
	helloWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	maxMessageSize = 16 << 20
	maxAwareness   = 16 << 10 // a name, a colour and a cursor need a few hundred bytes
	sendBuffer     = 256
)

var pingPeriod = 30 * time.Second // shorter in tests

// Kinds of binary messages.
const (
	msgUpdate    = 0
	msgAwareness = 1
	msgSnapshot  = 2 // from the browser
	msgSync      = 2 // to the browser
	msgStored    = 3
	msgJoined    = 4
	msgAlive     = 5
)

// Close codes that tell the browser not to try again with the same data.
const (
	CloseUnauthorized = 4401
	CloseForbidden    = 4403
	CloseNotFound     = 4404
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	// A page of another site can open this socket but cannot do anything with it:
	// access comes from the token in the first message, not from a cookie.
	CheckOrigin: func(*http.Request) bool { return true },
}

// client is one open document in one browser.
type client struct {
	conn    *websocket.Conn
	send    chan []byte
	done    chan struct{}
	once    sync.Once
	code    int
	reason  string
	session string
	userID  string
	docID   string
	roomID  string
	canEdit bool
	expires time.Time
}

// close ends the connection; the first reason given is the one sent.
func (c *client) close(code int, reason string) {
	c.once.Do(func() {
		c.code, c.reason = code, reason
		close(c.done)
	})
}

// enqueue never blocks. A browser that cannot keep up is disconnected; it gets the
// complete document when it connects again.
func (c *client) enqueue(msg []byte) {
	select {
	case c.send <- msg:
	default:
		c.close(websocket.CloseTryAgainLater, "too slow")
	}
}

// offer is enqueue for messages that a browser can do without. They take at most half of
// the queue, so that nobody is disconnected because of the cursors of others.
func (c *client) offer(msg []byte) {
	if len(c.send) < cap(c.send)/2 {
		c.enqueue(msg)
	}
}

// Hub knows all connected browsers.
type Hub struct {
	auth  *auth.Service
	rooms *room.Service
	log   *crdt.Log

	// mu also orders storing and sending, so that every browser gets each update
	// exactly once: in the first sync or as a message after it.
	mu     sync.Mutex
	docs   map[string]map[*client]struct{}
	closed bool
}

// NewHub creates a new Hub instance.
func NewHub(authSvc *auth.Service, rooms *room.Service, updates *crdt.Log) *Hub {
	return &Hub{auth: authSvc, rooms: rooms, log: updates, docs: make(map[string]map[*client]struct{})}
}

// Online returns the number of browsers that have a document open.
func (h *Hub) Online(docID string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.docs[docID])
}

// Disconnect closes connections whose rights ended. Empty arguments match everything.
func (h *Hub) Disconnect(roomID, docID, userID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, clients := range h.docs {
		for c := range clients {
			if (roomID == "" || c.roomID == roomID) && (docID == "" || c.docID == docID) && (userID == "" || c.userID == userID) {
				c.close(CloseNotFound, "access ended")
			}
		}
	}
}

// SignOut closes all connections of a user whose sessions ended. A browser that has a
// new session connects again.
func (h *Hub) SignOut(userID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, clients := range h.docs {
		for c := range clients {
			if c.userID == userID {
				c.close(CloseUnauthorized, "session ended")
			}
		}
	}
}

// Recheck makes all browsers in a room connect again, which checks their rights.
func (h *Hub) Recheck(roomID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, clients := range h.docs {
		for c := range clients {
			if c.roomID == roomID {
				c.close(websocket.CloseServiceRestart, "rights changed")
			}
		}
	}
}

// Shutdown closes all connections.
func (h *Hub) Shutdown() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for _, clients := range h.docs {
		for c := range clients {
			c.close(websocket.CloseGoingAway, "server is restarting")
		}
	}
}

// ServeHTTP upgrades a request to a WebSocket and serves it until it closes.
func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return // the upgrader has answered
	}
	conn.SetReadLimit(maxMessageSize)

	c := h.hello(conn)
	go c.writeLoop()
	if h.join(c) {
		h.readLoop(c)
		h.leave(c)
	}
	c.close(websocket.CloseNormalClosure, "")
}

// hello reads the first message and checks the token. A client without a valid token
// is returned already closed.
func (h *Hub) hello(conn *websocket.Conn) *client {
	c := &client{conn: conn, send: make(chan []byte, sendBuffer), done: make(chan struct{}), expires: time.Now().Add(helloWait)}

	var hello struct {
		Token    string `json:"token"`
		Document string `json:"document"`
	}
	_ = conn.SetReadDeadline(time.Now().Add(helloWait))
	_, data, err := conn.ReadMessage()
	if err != nil || json.Unmarshal(data, &hello) != nil {
		c.close(CloseUnauthorized, "expected a token")
		return c
	}
	session, err := h.auth.ValidateAccess(hello.Token)
	if err != nil {
		h.refuse(c, err)
		return c
	}
	c.session, c.userID, c.docID, c.expires = session.ID, session.UserID, hello.Document, session.Expires
	return c
}

// refuse closes a connection whose session cannot be used.
func (h *Hub) refuse(c *client, err error) {
	if errors.Is(err, auth.ErrInvalidToken) {
		c.close(CloseUnauthorized, "session ended")
		return
	}
	log.Error().Err(err).Msg("cannot check the session")
	c.close(websocket.CloseInternalServerErr, "cannot check the session")
}

// join checks the rights of the user, sends the stored document and registers the
// client for everything after it.
func (h *Hub) join(c *client) bool {
	select {
	case <-c.done:
		return false
	default:
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		c.close(websocket.CloseGoingAway, "server is restarting")
		return false
	}

	// Checked under the lock: sessions and rights that end after this are seen by
	// SignOut and Disconnect.
	if err := h.auth.Active(c.session); err != nil {
		h.refuse(c, err)
		return false
	}
	doc, role, err := h.rooms.Document(c.userID, c.docID)
	if errors.Is(err, room.ErrNotFound) {
		c.close(CloseNotFound, "no such document")
		return false
	}
	if err != nil {
		log.Error().Err(err).Str("document", c.docID).Msg("cannot check rights")
		c.close(websocket.CloseInternalServerErr, "cannot load the document")
		return false
	}
	c.roomID, c.canEdit = doc.RoomID, models.CanEdit(role)

	updates, last, err := h.log.Load(c.docID)
	if err != nil {
		log.Error().Err(err).Str("document", c.docID).Msg("cannot load document")
		c.close(websocket.CloseInternalServerErr, "cannot load the document")
		return false
	}
	msg := numbered(msgSync, last, nil)
	for _, u := range updates {
		msg = binary.BigEndian.AppendUint32(msg, uint32(len(u)))
		msg = append(msg, u...)
	}
	c.enqueue(msg)

	if h.docs[c.docID] == nil {
		h.docs[c.docID] = make(map[*client]struct{})
	}
	h.docs[c.docID][c] = struct{}{}
	h.relay(c, []byte{msgJoined}, (*client).enqueue)
	return true
}

func (h *Hub) leave(c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.docs[c.docID], c)
	if len(h.docs[c.docID]) == 0 {
		delete(h.docs, c.docID)
	}
}

// relay sends a message to all other browsers with the same document. h.mu is held.
func (h *Hub) relay(from *client, msg []byte, send func(*client, []byte)) {
	for other := range h.docs[from.docID] {
		if other != from {
			send(other, msg)
		}
	}
}

func (h *Hub) readLoop(c *client) {
	extend := func(string) error { return c.conn.SetReadDeadline(time.Now().Add(pongWait)) }
	_ = extend("")
	c.conn.SetPongHandler(extend)

	for {
		kind, data, err := c.conn.ReadMessage()
		if err != nil {
			return
		}
		if kind != websocket.BinaryMessage || len(data) < 2 {
			c.close(websocket.CloseUnsupportedData, "unexpected message")
			return
		}
		if !h.handle(c, data) {
			return
		}
	}
}

// handle processes one message and reports whether the connection may go on.
func (h *Hub) handle(c *client, data []byte) bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	// The rights may have ended while the message was on its way.
	select {
	case <-c.done:
		return false
	default:
	}

	if data[0] == msgAwareness {
		// Readers may send these too, so they must not be able to fill the queues.
		if len(data) > maxAwareness {
			c.close(websocket.CloseMessageTooBig, "too large")
			return false
		}
		h.relay(c, data, (*client).offer)
		return true
	}
	if !c.canEdit {
		c.close(CloseForbidden, "read only")
		return false
	}

	switch data[0] {
	case msgUpdate:
		seq, err := h.log.Append(c.docID, data[1:])
		if err != nil {
			log.Error().Err(err).Str("document", c.docID).Msg("cannot store update")
			c.close(websocket.CloseInternalServerErr, "cannot store the change")
			return false
		}
		c.enqueue(numbered(msgStored, seq, nil))
		h.relay(c, numbered(msgUpdate, seq, data[1:]), (*client).enqueue)
	case msgSnapshot:
		if len(data) <= 9 {
			c.close(websocket.CloseUnsupportedData, "unexpected message")
			return false
		}
		upTo := int64(binary.BigEndian.Uint64(data[1:9]))
		if err := h.log.Compact(c.docID, upTo, data[9:]); err != nil {
			log.Error().Err(err).Str("document", c.docID).Msg("cannot compact document")
		}
	default:
		c.close(websocket.CloseUnsupportedData, "unexpected message")
		return false
	}
	return true
}

func numbered(kind byte, seq int64, data []byte) []byte {
	msg := make([]byte, 0, 9+len(data))
	msg = append(msg, kind)
	msg = binary.BigEndian.AppendUint64(msg, uint64(seq))
	return append(msg, data...)
}

// writeLoop is the only place that writes to the connection.
func (c *client) writeLoop() {
	ping := time.NewTicker(pingPeriod)
	expired := time.NewTimer(time.Until(c.expires))
	defer func() {
		ping.Stop()
		expired.Stop()
		_ = c.conn.Close()
	}()

	for {
		var err error
		select {
		case msg := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			err = c.conn.WriteMessage(websocket.BinaryMessage, msg)
		case <-ping.C:
			// The ping tells the server that the browser is there; scripts cannot see it.
			// The message tells the browser the same about the server.
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err = c.conn.WriteMessage(websocket.BinaryMessage, []byte{msgAlive}); err == nil {
				err = c.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(writeWait))
			}
		case <-expired.C:
			c.close(CloseUnauthorized, "token expired")
		case <-c.done:
			_ = c.conn.WriteControl(websocket.CloseMessage,
				websocket.FormatCloseMessage(c.code, c.reason), time.Now().Add(writeWait))
			return
		}
		if err != nil {
			return
		}
	}
}
