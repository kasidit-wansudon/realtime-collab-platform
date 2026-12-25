package api

import (
	"bytes"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/auth"
	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/crdt"
	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/limit"
	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/models"
	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/room"
	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/store"
	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/ws"
)

func init() {
	gin.SetMode(gin.TestMode)
	zerolog.SetGlobalLevel(zerolog.Disabled)
}

// server is the complete backend on a database file.
type server struct {
	t   *testing.T
	url string
	db  *sql.DB
	hub *ws.Hub
}

// start runs a server that believes the proxies in the list, for example "127.0.0.1".
func start(t *testing.T, path, trusted string) *server {
	t.Helper()
	db, err := store.Open(path)
	require.NoError(t, err)
	secret, err := store.Secret(db)
	require.NoError(t, err)
	authSvc, err := auth.NewService(db, secret, bcrypt.MinCost)
	require.NoError(t, err)
	proxies, err := limit.ParseProxies(trusted)
	require.NoError(t, err)
	rooms := room.NewService(db)
	hub := ws.NewHub(authSvc, rooms, crdt.NewLog(db))
	srv := httptest.NewServer(NewHandler(authSvc, rooms, hub, proxies).Router())
	t.Cleanup(func() {
		hub.Shutdown()
		srv.Close()
		_ = db.Close()
	})
	return &server{t: t, url: srv.URL, db: db, hub: hub}
}

func newServer(t *testing.T) *server {
	return start(t, filepath.Join(t.TempDir(), "test.db"), "127.0.0.1")
}

// user is a signed-in account in one browser.
type user struct {
	s       *server
	ID      string
	Token   string
	Refresh string
	Device  string // cookie
	Address string // as a proxy would tell it
	Code    string // recovery code
}

func (s *server) register(name string) *user {
	s.t.Helper()
	var res struct {
		Token        string `json:"token"`
		RefreshToken string `json:"refresh_token"`
		User         models.User
		RecoveryCode string `json:"recovery_code"`
	}
	u := &user{s: s}
	status := u.call("POST", "/api/auth/register", gin.H{"email": name + "@example.com", "password": "password-" + name, "name": name}, &res)
	require.Equal(s.t, http.StatusCreated, status)
	u.ID, u.Token, u.Refresh, u.Code = res.User.ID, res.Token, res.RefreshToken, res.RecoveryCode
	return u
}

func (u *user) call(method, path string, body, result any) int {
	u.s.t.Helper()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		require.NoError(u.s.t, err)
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, u.s.url+path, reader)
	require.NoError(u.s.t, err)
	if u.Token != "" {
		req.Header.Set("Authorization", "Bearer "+u.Token)
	}
	if u.Device != "" {
		req.AddCookie(&http.Cookie{Name: "device", Value: u.Device})
	}
	if u.Address != "" {
		req.Header.Set("X-Forwarded-For", u.Address)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(u.s.t, err)
	defer resp.Body.Close()
	for _, cookie := range resp.Cookies() {
		u.Device = cookie.Value
	}
	if result != nil {
		require.NoError(u.s.t, json.NewDecoder(resp.Body).Decode(result))
	}
	return resp.StatusCode
}

// newRoom creates a room and returns it with its first document.
func (u *user) newRoom(public bool) (models.Room, models.Document) {
	u.s.t.Helper()
	var r models.Room
	require.Equal(u.s.t, http.StatusCreated, u.call("POST", "/api/rooms", gin.H{"name": "Room", "is_public": public}, &r))
	var docs []models.Document
	require.Equal(u.s.t, http.StatusOK, u.call("GET", "/api/rooms/"+r.ID+"/documents", nil, &docs))
	require.Len(u.s.t, docs, 1)
	return r, docs[0]
}

func (u *user) joinAs(owner *user, roomID, role string) {
	u.s.t.Helper()
	var inv models.Invite
	require.Equal(u.s.t, http.StatusCreated, owner.call("POST", "/api/rooms/"+roomID+"/invites", gin.H{"role": role}, &inv))
	require.Equal(u.s.t, http.StatusOK, u.call("POST", "/api/invites/"+inv.Token+"/accept", nil, nil))
}

// socket is one browser with an open document.
type socket struct {
	t    *testing.T
	conn *websocket.Conn
}

func (u *user) open(docID string) *socket {
	u.s.t.Helper()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(u.s.url, "http")+"/ws", nil)
	require.NoError(u.s.t, err)
	u.s.t.Cleanup(func() { _ = conn.Close() })
	require.NoError(u.s.t, conn.WriteJSON(gin.H{"token": u.Token, "document": docID}))
	return &socket{t: u.s.t, conn: conn}
}

func (s *socket) send(kind byte, data string) {
	s.t.Helper()
	require.NoError(s.t, s.conn.WriteMessage(websocket.BinaryMessage, append([]byte{kind}, data...)))
}

// next returns the next message in readable form.
func (s *socket) next() string {
	s.t.Helper()
	_ = s.conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, msg, err := s.conn.ReadMessage()
	require.NoError(s.t, err)
	switch msg[0] {
	case 0:
		return "update " + string(msg[9:])
	case 1:
		return "awareness " + string(msg[1:])
	case 2:
		var updates []string
		for rest := msg[9:]; len(rest) > 0; {
			n := binary.BigEndian.Uint32(rest)
			updates = append(updates, string(rest[4:4+n]))
			rest = rest[4+n:]
		}
		return "sync " + strings.Join(updates, ",")
	case 3:
		return "stored"
	case 4:
		return "joined"
	}
	return fmt.Sprintf("unknown %d", msg[0])
}

// closed waits for the end of the connection and returns the close code.
func (s *socket) closed() int {
	s.t.Helper()
	_ = s.conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		if _, _, err := s.conn.ReadMessage(); err != nil {
			var closeErr *websocket.CloseError
			require.ErrorAs(s.t, err, &closeErr)
			return closeErr.Code
		}
	}
}

func TestAccounts(t *testing.T) {
	s := newServer(t)
	alice := s.register("alice")
	anyone := &user{s: s}

	login := func(email, password string) int {
		return anyone.call("POST", "/api/auth/login", gin.H{"email": email, "password": password}, nil)
	}
	assert.Equal(t, 200, login("Alice@Example.com", "password-alice"), "addresses are not case sensitive")
	assert.Equal(t, 401, login("alice@example.com", "wrong-password"))
	assert.Equal(t, 401, login("nobody@example.com", "password-alice"))

	again := gin.H{"email": "ALICE@example.com", "password": "another-password", "name": "x"}
	assert.Equal(t, 409, anyone.call("POST", "/api/auth/register", again, nil))
	short := gin.H{"email": "bob@example.com", "password": "short", "name": "Bob"}
	assert.Equal(t, 400, anyone.call("POST", "/api/auth/register", short, nil))

	assert.Equal(t, 401, anyone.call("GET", "/api/rooms", nil, nil))
	assert.Equal(t, 401, (&user{s: s, Token: "forged"}).call("GET", "/api/rooms", nil, nil))
	assert.Equal(t, 401, (&user{s: s, Token: alice.Refresh}).call("GET", "/api/rooms", nil, nil),
		"a refresh token must not work as an access token")

	assert.Equal(t, 401, anyone.call("POST", "/api/auth/refresh", gin.H{"refresh_token": alice.Token}, nil))
	var renewed struct{ Token string }
	assert.Equal(t, 200, anyone.call("POST", "/api/auth/refresh", gin.H{"refresh_token": alice.Refresh}, &renewed))
	var me models.User
	assert.Equal(t, 200, (&user{s: s, Token: renewed.Token}).call("GET", "/api/me", nil, &me))
	assert.Equal(t, "alice", me.Name)
}

func TestWrongInputIsExplained(t *testing.T) {
	s := newServer(t)
	alice := s.register("alice")
	r, doc := alice.newRoom(false)
	account := func(email, password, name string) gin.H {
		return gin.H{"email": email, "password": password, "name": name}
	}
	long := strings.Repeat("ก", 201)
	for _, c := range []struct {
		path   string
		body   any
		status int
		want   string
	}{
		{"/api/auth/register", account("a@b", "password", "A"), 400, "Please enter a complete email address, for example name@example.com."},
		{"/api/auth/register", account("a@example.com", "short", "A"), 400, "The password must have at least 8 characters."},
		{"/api/auth/register", account("a@example.com", "password", ""), 400, "The name must not be empty."},
		{"/api/rooms/" + r.ID + "/documents", gin.H{"title": long}, 400, "The title must not be longer than 200 characters."},
		{"/api/rooms/" + r.ID + "/documents", gin.H{"title": 5}, 400, "invalid request"},
		{"/api/rooms/" + r.ID + "/invites", gin.H{"role": "owner"}, 400, "invalid request"},
		{"/api/documents/" + doc.ID + "/versions", gin.H{"content": strings.Repeat("x", 5<<20)}, 413, "This is too large to be saved."},
	} {
		var got struct{ Error string }
		assert.Equal(t, c.status, alice.call("POST", c.path, c.body, &got), c.want)
		assert.Equal(t, c.want, got.Error)
	}
}

func TestPrivateRoomIsInvisibleToOthers(t *testing.T) {
	s := newServer(t)
	alice, eve := s.register("alice"), s.register("eve")
	r, doc := alice.newRoom(false)

	var rooms []models.Room
	assert.Equal(t, 200, eve.call("GET", "/api/rooms", nil, &rooms))
	assert.Empty(t, rooms)

	for _, c := range []struct{ method, path string }{
		{"GET", "/api/rooms/" + r.ID},
		{"DELETE", "/api/rooms/" + r.ID},
		{"GET", "/api/rooms/" + r.ID + "/members"},
		{"GET", "/api/rooms/" + r.ID + "/documents"},
		{"GET", "/api/documents/" + doc.ID + "/versions"},
		{"DELETE", "/api/documents/" + doc.ID},
	} {
		assert.Equal(t, 404, eve.call(c.method, c.path, nil, nil), "%s %s", c.method, c.path)
	}
	assert.Equal(t, 404, eve.call("PUT", "/api/rooms/"+r.ID, gin.H{"name": "mine"}, nil))
	assert.Equal(t, 404, eve.call("POST", "/api/rooms/"+r.ID+"/invites", gin.H{"role": "editor"}, nil))
	assert.Equal(t, ws.CloseNotFound, eve.open(doc.ID).closed())
}

func TestRolesInRoom(t *testing.T) {
	s := newServer(t)
	alice, ed, vic := s.register("alice"), s.register("ed"), s.register("vic")
	r, doc := alice.newRoom(false)
	ed.joinAs(alice, r.ID, "editor")
	vic.joinAs(alice, r.ID, "viewer")
	docs, versions := "/api/rooms/"+r.ID+"/documents", "/api/documents/"+doc.ID+"/versions"

	var members []models.RoomMember
	assert.Equal(t, 200, vic.call("GET", "/api/rooms/"+r.ID+"/members", nil, &members))
	require.Len(t, members, 3)
	assert.Equal(t, []string{"owner", "editor", "viewer"}, []string{members[0].Role, members[1].Role, members[2].Role})

	assert.Equal(t, 201, ed.call("POST", docs, gin.H{"title": "Notes"}, nil))
	assert.Equal(t, 201, ed.call("POST", versions, gin.H{"content": "first"}, nil))
	assert.Equal(t, 201, ed.call("POST", versions, gin.H{"content": ""}, nil), "an empty document can be saved")
	assert.Equal(t, 403, vic.call("POST", docs, gin.H{"title": "Notes"}, nil))
	assert.Equal(t, 403, vic.call("POST", versions, gin.H{"content": "x"}, nil))
	assert.Equal(t, 403, vic.call("DELETE", "/api/documents/"+doc.ID, nil, nil))
	var saved []models.DocumentVersion
	assert.Equal(t, 200, vic.call("GET", versions, nil, &saved))
	require.Len(t, saved, 2)
	assert.Equal(t, int64(2), saved[0].Version)
	assert.Equal(t, "first", saved[1].Content)
	assert.Equal(t, "ed", saved[1].AuthorName)

	assert.Equal(t, 403, ed.call("DELETE", "/api/rooms/"+r.ID, nil, nil))
	assert.Equal(t, 403, ed.call("POST", "/api/rooms/"+r.ID+"/invites", gin.H{"role": "editor"}, nil))
	assert.Equal(t, 403, ed.call("DELETE", "/api/rooms/"+r.ID+"/members/"+vic.ID, nil, nil))
	assert.Equal(t, 403, alice.call("DELETE", "/api/rooms/"+r.ID+"/members/"+alice.ID, nil, nil), "a room keeps its owner")
	assert.Equal(t, 200, ed.call("DELETE", "/api/rooms/"+r.ID+"/members/"+ed.ID, nil, nil), "members may leave")
	assert.Equal(t, 404, ed.call("GET", "/api/rooms/"+r.ID, nil, nil))
}

func TestInvites(t *testing.T) {
	s := newServer(t)
	alice, bob := s.register("alice"), s.register("bob")
	r, _ := alice.newRoom(false)

	assert.Equal(t, 400, alice.call("POST", "/api/rooms/"+r.ID+"/invites", gin.H{"role": "owner"}, nil))
	assert.Equal(t, 404, bob.call("POST", "/api/invites/guessed/accept", nil, nil))

	bob.joinAs(alice, r.ID, "editor")
	bob.joinAs(alice, r.ID, "viewer")
	alice.joinAs(alice, r.ID, "viewer")
	for u, want := range map[*user]string{alice: "owner", bob: "editor"} {
		var got models.Room
		u.call("GET", "/api/rooms/"+r.ID, nil, &got)
		assert.Equal(t, want, got.Role, "an invitation must not take rights away")
	}

	var inv models.Invite
	alice.call("POST", "/api/rooms/"+r.ID+"/invites", gin.H{"role": "editor"}, &inv)
	_, err := s.db.Exec(`UPDATE invites SET expires_at = ? WHERE token = ?`, time.Now().Add(-time.Minute), inv.Token)
	require.NoError(t, err)
	assert.Equal(t, 404, s.register("late").call("POST", "/api/invites/"+inv.Token+"/accept", nil, nil))
}

func TestRemovedMemberCannotUseTheOldInvite(t *testing.T) {
	s := newServer(t)
	alice, bob, eve := s.register("alice"), s.register("bob"), s.register("eve")
	r, _ := alice.newRoom(false)
	var inv models.Invite
	require.Equal(t, 201, alice.call("POST", "/api/rooms/"+r.ID+"/invites", gin.H{"role": "editor"}, &inv))
	accept := "/api/invites/" + inv.Token + "/accept"
	require.Equal(t, 200, bob.call("POST", accept, nil, nil))
	require.Equal(t, 200, eve.call("POST", accept, nil, nil))

	assert.Equal(t, 200, bob.call("DELETE", "/api/rooms/"+r.ID+"/members/"+bob.ID, nil, nil))
	assert.Equal(t, 200, bob.call("POST", accept, nil, nil), "who left by himself may come back")

	assert.Equal(t, 200, alice.call("DELETE", "/api/rooms/"+r.ID+"/members/"+eve.ID, nil, nil))
	assert.Equal(t, 404, eve.call("POST", accept, nil, nil))
	assert.Equal(t, 404, eve.call("GET", "/api/rooms/"+r.ID, nil, nil))
	assert.Equal(t, 200, bob.call("GET", "/api/rooms/"+r.ID, nil, nil), "the others stay")
	eve.joinAs(alice, r.ID, "viewer")
}

func TestPublicRoomIsReadOnlyForVisitors(t *testing.T) {
	s := newServer(t)
	alice, guest := s.register("alice"), s.register("guest")
	r, doc := alice.newRoom(true)

	var got models.Room
	assert.Equal(t, 200, guest.call("GET", "/api/rooms/"+r.ID, nil, &got))
	assert.Equal(t, "viewer", got.Role)
	assert.False(t, got.IsMember)
	assert.Equal(t, 404, guest.call("GET", "/api/rooms/"+r.ID+"/members", nil, nil), "addresses of members stay private")

	sock := guest.open(doc.ID)
	assert.Equal(t, "sync ", sock.next())
	sock.send(0, "vandalism")
	assert.Equal(t, ws.CloseForbidden, sock.closed())
	fresh := alice.open(doc.ID)
	assert.Equal(t, "sync ", fresh.next())

	reader := guest.open(doc.ID)
	assert.Equal(t, "sync ", reader.next())
	alice.call("PUT", "/api/rooms/"+r.ID, gin.H{"name": "Room", "is_public": false}, nil)
	assert.Equal(t, websocket.CloseServiceRestart, reader.closed())
	assert.Equal(t, ws.CloseNotFound, guest.open(doc.ID).closed())
}

func TestReaderCannotSendLargeAwareness(t *testing.T) {
	s := newServer(t)
	alice, guest := s.register("alice"), s.register("guest")
	_, doc := alice.newRoom(true)
	a := alice.open(doc.ID)
	assert.Equal(t, "sync ", a.next())
	reader := guest.open(doc.ID)
	assert.Equal(t, "sync ", reader.next())
	assert.Equal(t, "joined", a.next())

	reader.send(1, "cursor")
	assert.Equal(t, "awareness cursor", a.next())
	reader.send(1, strings.Repeat("x", 1<<20))
	assert.Equal(t, websocket.CloseMessageTooBig, reader.closed())
	a.send(0, "u1")
	assert.Equal(t, "stored", a.next(), "the editor gets nothing of it and stays connected")
}

func TestEditingTogether(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	s := start(t, path, "")
	alice, bob := s.register("alice"), s.register("bob")
	r, doc := alice.newRoom(false)
	bob.joinAs(alice, r.ID, "editor")

	a := alice.open(doc.ID)
	assert.Equal(t, "sync ", a.next())
	a.send(0, "u1")
	assert.Equal(t, "stored", a.next())

	b := bob.open(doc.ID)
	assert.Equal(t, "sync u1", b.next(), "a browser that comes later gets the document")
	assert.Equal(t, "joined", a.next())

	b.send(0, "u2")
	assert.Equal(t, "stored", b.next())
	assert.Equal(t, "update u2", a.next())
	a.send(1, "cursor")
	assert.Equal(t, "awareness cursor", b.next())

	// Compact, then restart the server: nothing is lost.
	var last int64
	require.NoError(t, s.db.QueryRow(`SELECT MAX(seq) FROM updates`).Scan(&last))
	a.send(2, string(binary.BigEndian.AppendUint64(nil, uint64(last)))+"u1+u2")
	a.send(0, "u3")
	assert.Equal(t, "stored", a.next())
	s.hub.Shutdown()
	assert.Equal(t, websocket.CloseGoingAway, a.closed())
	require.NoError(t, s.db.Close())

	s2 := start(t, path, "")
	again := &user{s: s2, Token: alice.Token}
	assert.Equal(t, "sync u1+u2,u3", again.open(doc.ID).next())
}

func TestAccessEndsAtOnce(t *testing.T) {
	s := newServer(t)
	alice, bob := s.register("alice"), s.register("bob")
	r, doc := alice.newRoom(false)
	bob.joinAs(alice, r.ID, "editor")

	b := bob.open(doc.ID)
	b.next()
	alice.call("DELETE", "/api/rooms/"+r.ID+"/members/"+bob.ID, nil, nil)
	assert.Equal(t, ws.CloseNotFound, b.closed())

	a := alice.open(doc.ID)
	a.next()
	assert.Equal(t, 200, alice.call("DELETE", "/api/rooms/"+r.ID, nil, nil))
	assert.Equal(t, ws.CloseNotFound, a.closed())
	assert.Eventually(t, func() bool { return s.hub.Online(doc.ID) == 0 }, time.Second, 10*time.Millisecond)

	var left int
	require.NoError(t, s.db.QueryRow(`SELECT (SELECT COUNT(*) FROM documents) + (SELECT COUNT(*) FROM members) + (SELECT COUNT(*) FROM invites)`).Scan(&left))
	assert.Zero(t, left, "deleting a room leaves nothing behind")
}

func TestSocketNeedsValidToken(t *testing.T) {
	s := newServer(t)
	alice := s.register("alice")
	_, doc := alice.newRoom(true)
	assert.Equal(t, ws.CloseUnauthorized, (&user{s: s, Token: "forged"}).open(doc.ID).closed())
	assert.Equal(t, ws.CloseUnauthorized, (&user{s: s, Token: alice.Refresh}).open(doc.ID).closed())
}
