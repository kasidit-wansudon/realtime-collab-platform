package ws

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/auth"
	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/crdt"
	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/room"
	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/store"
)

// The password may change between the check of the token and the entry in the hub.
func TestSessionEndsWhileJoining(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	defer db.Close()
	authSvc, err := auth.NewService(db, "secret", bcrypt.MinCost)
	require.NoError(t, err)
	rooms := room.NewService(db)
	hub := NewHub(authSvc, rooms, crdt.NewLog(db))

	user, _, err := authSvc.Register("alice@example.com", "password", "Alice")
	require.NoError(t, err)
	r, err := rooms.Create(user.ID, "Room", "", false)
	require.NoError(t, err)
	docs, err := rooms.Documents(user.ID, r.ID)
	require.NoError(t, err)
	tokens, err := authSvc.StartSession(user.ID)
	require.NoError(t, err)

	checked := func() *client {
		session, err := authSvc.ValidateAccess(tokens.Access)
		require.NoError(t, err)
		return &client{send: make(chan []byte, 1), done: make(chan struct{}), session: session.ID, userID: user.ID, docID: docs[0].ID}
	}
	before, after := checked(), checked()
	assert.True(t, hub.join(before))

	_, err = authSvc.ChangePassword(user.ID, "password", "a new password")
	require.NoError(t, err)
	hub.SignOut(user.ID)
	assert.Equal(t, CloseUnauthorized, before.code)
	assert.False(t, hub.join(after))
	assert.Equal(t, CloseUnauthorized, after.code)
	assert.Equal(t, 1, hub.Online(docs[0].ID))
}

// A reader of a public room may send cursors as fast as he likes.
func TestCursorsDoNotDisconnectSlowBrowsers(t *testing.T) {
	newClient := func() *client {
		return &client{send: make(chan []byte, sendBuffer), done: make(chan struct{}), docID: "d", canEdit: true}
	}
	slow, sender := newClient(), newClient()
	hub := NewHub(nil, nil, nil)
	hub.docs["d"] = map[*client]struct{}{slow: {}, sender: {}}

	for range 2 * sendBuffer {
		assert.True(t, hub.handle(sender, []byte{msgAwareness, 'x'}))
	}
	assert.Zero(t, slow.code, "still connected")
	assert.Len(t, slow.send, sendBuffer/2, "the other half is left for changes of the text")
}

func TestQuietConnectionShowsThatItIsAlive(t *testing.T) {
	defer func(before time.Duration) { pingPeriod = before }(pingPeriod)
	pingPeriod = 20 * time.Millisecond

	ended := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(ended)
		conn, err := upgrader.Upgrade(w, r, nil)
		if assert.NoError(t, err) {
			(&client{conn: conn, done: make(chan struct{}), expires: time.Now().Add(time.Minute)}).writeLoop()
		}
	}))
	defer srv.Close()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	require.NoError(t, err)
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(3*time.Second)))
	for range 2 {
		_, msg, err := conn.ReadMessage()
		require.NoError(t, err)
		assert.Equal(t, []byte{msgAlive}, msg)
	}
	require.NoError(t, conn.Close())
	<-ended
}
