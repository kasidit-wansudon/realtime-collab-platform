package api

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/models"
	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/ws"
)

const noCode = "00000-00000-00000-00000"

// recovered is the answer to a recovery or to a new code.
type recovered struct {
	Error        string
	Token        string `json:"token"`
	RefreshToken string `json:"refresh_token"`
	User         models.User
	RecoveryCode string    `json:"recovery_code"`
	Created      time.Time `json:"recovery_code_at"`
}

func (u *user) recover(name, code, password string) (int, recovered) {
	u.s.t.Helper()
	var res recovered
	status := u.call("POST", "/api/auth/recover", gin.H{"email": name + "@example.com", "recovery_code": code, "new_password": password}, &res)
	if status == 200 {
		u.ID, u.Token, u.Refresh = res.User.ID, res.Token, res.RefreshToken
	}
	return status, res
}

func (u *user) newCode(password string) (int, recovered) {
	u.s.t.Helper()
	var res recovered
	status := u.call("POST", "/api/auth/recovery-code", gin.H{"current_password": password}, &res)
	return status, res
}

func TestRecovery(t *testing.T) {
	s := newServer(t)
	alice, bob := s.register("alice"), s.register("bob")
	require.Regexp(t, `^\w{5}-\w{5}-\w{5}-\w{5}$`, alice.Code)
	r, doc := alice.newRoom(false)
	bob.joinAs(alice, r.ID, "editor")
	own, other := alice.open(doc.ID), bob.open(doc.ID)
	require.Equal(t, "sync ", own.next())
	require.Equal(t, "sync ", other.next())

	// Refused requests change nothing.
	phone := s.browser("203.0.113.1")
	for name, try := range map[string]struct {
		status               int
		name, code, password string
	}{
		"wrong code":              {401, "alice", noCode, "a new password"},
		"code of another account": {401, "alice", bob.Code, "a new password"},
		"unknown address":         {401, "nobody", alice.Code, "a new password"},
		"incomplete code":         {400, "alice", alice.Code[:20], "a new password"},
		"short password":          {400, "alice", alice.Code, "short"},
		"password too long":       {400, "alice", alice.Code, strings.Repeat("a", 73)},
	} {
		status, res := phone.recover(try.name, try.code, try.password)
		assert.Equal(t, try.status, status, name)
		assert.NotEmpty(t, res.Error, name)
		assert.Empty(t, res.RecoveryCode, name)
		if status == 401 {
			assert.Equal(t, "wrong email or recovery code, or the code was already used", res.Error, name)
		}
	}
	require.Equal(t, 200, alice.call("GET", "/api/me", nil, nil))

	// As copied from paper.
	status, res := phone.recover("ALICE", strings.ToLower(strings.ReplaceAll(alice.Code, "-", " ")), "a new password")
	require.Equal(t, 200, status)
	assert.Equal(t, alice.ID, res.User.ID)
	assert.Regexp(t, `^\w{5}-\w{5}-\w{5}-\w{5}$`, res.RecoveryCode)
	assert.NotEqual(t, alice.Code, res.RecoveryCode)
	require.NotNil(t, res.User.RecoveryCodeAt)

	assert.Equal(t, ws.CloseUnauthorized, own.closed())
	assert.Equal(t, 401, alice.call("GET", "/api/me", nil, nil))
	assert.Equal(t, 401, alice.call("POST", "/api/auth/refresh", gin.H{"refresh_token": alice.Refresh}, nil))
	assert.Equal(t, ws.CloseUnauthorized, alice.open(doc.ID).closed())
	assert.Equal(t, 200, bob.call("GET", "/api/me", nil, nil))
	other.send(0, "still here")
	for msg := ""; msg != "stored"; {
		msg = other.next()
	}

	var me models.User
	require.Equal(t, 200, phone.call("GET", "/api/me", nil, &me))
	assert.Equal(t, res.User, me)
	assert.Equal(t, "sync still here", phone.open(doc.ID).next())
	assert.Equal(t, 401, s.browser("203.0.113.2").login("alice", "password-alice"))
	assert.Equal(t, 200, s.browser("203.0.113.2").login("alice", "a new password"))

	// The code worked once, the next one works.
	status, _ = s.browser("203.0.113.3").recover("alice", alice.Code, "password of eve")
	assert.Equal(t, 401, status)
	assert.Equal(t, 200, phone.call("GET", "/api/me", nil, nil))
	status, _ = s.browser("203.0.113.3").recover("alice", res.RecoveryCode, "another password")
	assert.Equal(t, 200, status)
}

func TestCodesAreOnlyStoredAsHash(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	s := start(t, path, "127.0.0.1")
	alice := s.register("alice")
	_, made := alice.newCode("password-alice")
	_, res := s.browser("203.0.113.1").recover("alice", made.RecoveryCode, "a new password")
	require.NotEmpty(t, res.RecoveryCode)

	for _, file := range []string{path, path + "-wal"} {
		data, err := os.ReadFile(file)
		require.NoError(t, err)
		for _, code := range []string{alice.Code, made.RecoveryCode, res.RecoveryCode} {
			assert.NotContains(t, string(data), code)
			assert.NotContains(t, string(data), strings.ReplaceAll(code, "-", ""))
		}
	}
}

func TestTwoRecoveriesAtTheSameTime(t *testing.T) {
	s := newServer(t)
	alice := s.register("alice")

	const n = 10
	var status [n]int
	var res [n]recovered
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			status[i], res[i] = s.browser(fmt.Sprintf("203.0.113.%d", i)).recover("alice", alice.Code, fmt.Sprintf("password %d", i))
		})
	}
	wg.Wait()

	winner := -1
	for i := range n {
		if status[i] == 200 {
			require.Equal(t, -1, winner, "the code worked twice")
			winner = i
		} else {
			assert.Equal(t, 401, status[i])
			assert.Empty(t, res[i].RecoveryCode)
		}
	}
	require.NotEqual(t, -1, winner)
	var sessions int
	require.NoError(t, s.db.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&sessions))
	assert.Equal(t, 1, sessions)
	for i := range n {
		want := 401
		if i == winner {
			want = 200
		}
		assert.Equal(t, want, s.browser(fmt.Sprintf("198.51.100.%d", i)).login("alice", fmt.Sprintf("password %d", i)))
	}
	code, _ := s.browser("198.51.100.99").recover("alice", res[winner].RecoveryCode, "a new password")
	assert.Equal(t, 200, code, "the code of the winner is the one that counts")
}

func TestGuessingARecoveryCode(t *testing.T) {
	s := newServer(t)
	alice := s.register("alice")
	try := func(u *user, name, code string) int {
		status, _ := u.recover(name, code, "a new password")
		return status
	}

	// Typing errors that cannot be a code, and forgotten passwords, are counted apart.
	owner := s.browser("203.0.113.1")
	for range 10 {
		require.Equal(t, 400, try(owner, "alice", "too short"))
	}
	for range 6 {
		owner.login("alice", "forgotten")
	}
	for range 5 {
		require.Equal(t, 401, try(owner, "alice", noCode))
	}
	assert.Equal(t, 429, try(owner, "alice", noCode))
	assert.Equal(t, 429, try(owner, "ALICE", noCode))
	assert.Equal(t, 429, try(owner, "alice", alice.Code), "a refused attempt must not tell that the code is right")
	assert.Equal(t, 200, alice.call("GET", "/api/me", nil, nil))

	// One address, many accounts.
	eve := s.browser("203.0.113.2")
	for i := range 20 {
		require.Equal(t, 401, try(eve, fmt.Sprintf("user%d", i), noCode))
	}
	assert.Equal(t, 429, try(eve, "alice", noCode))

	// Many addresses do not keep the owner out, and a known browser not even the same one.
	for i := range 120 {
		require.Equal(t, 401, try(s.browser(fmt.Sprintf("198.51.100.%d", i)), "alice", noCode))
	}
	alice.Address = "203.0.113.1"
	assert.Equal(t, 200, try(alice, "alice", alice.Code))
}

func TestGuessingARecoveryCodeAtTheSameTime(t *testing.T) {
	s := newServer(t)
	s.register("alice")
	var wg sync.WaitGroup
	var status [30]int
	for i := range status {
		wg.Go(func() { status[i], _ = s.browser("203.0.113.1").recover("alice", noCode, "a new password") })
	}
	wg.Wait()
	checked := 0
	for _, code := range status {
		if code == 401 {
			checked++
		}
	}
	assert.Equal(t, 5, checked)
}

func TestNewRecoveryCode(t *testing.T) {
	s := newServer(t)
	alice := s.register("alice")

	status, _ := s.browser("").newCode("password-alice")
	assert.Equal(t, 401, status, "not signed in")
	status, res := alice.newCode("wrong")
	assert.Equal(t, 403, status)
	assert.Empty(t, res.RecoveryCode)

	status, res = alice.newCode("password-alice")
	require.Equal(t, 201, status)
	var me models.User
	require.Equal(t, 200, alice.call("GET", "/api/me", nil, &me), "the session goes on")
	require.NotNil(t, me.RecoveryCodeAt)
	assert.True(t, res.Created.Equal(*me.RecoveryCodeAt))

	status, _ = s.browser("203.0.113.1").recover("alice", alice.Code, "a new password")
	assert.Equal(t, 401, status, "the code before no longer works")
	status, _ = s.browser("203.0.113.1").recover("alice", res.RecoveryCode, "a new password")
	assert.Equal(t, 200, status)

	// Asking for a code gives no more attempts at the password than changing it.
	eve := s.browser("203.0.113.2")
	var tokens struct{ Token string }
	require.Equal(t, 200, eve.call("POST", "/api/auth/login", gin.H{"email": "alice@example.com", "password": "a new password"}, &tokens))
	eve.Token = tokens.Token
	for i := range 5 {
		if i%2 == 0 {
			status, _ = eve.newCode("wrong")
			require.Equal(t, 403, status)
		} else {
			require.Equal(t, 403, eve.changePassword("wrong", "a new password", nil))
		}
	}
	status, _ = eve.newCode("a new password")
	assert.Equal(t, 429, status)
}

// A database from before there were recovery codes.
func TestAccountFromBefore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	db, err := sql.Open("sqlite", "file:"+path)
	require.NoError(t, err)
	hash, err := bcrypt.GenerateFromPassword([]byte("password-alice"), bcrypt.MinCost)
	require.NoError(t, err)
	_, err = db.Exec(`
		CREATE TABLE users (id TEXT PRIMARY KEY, email TEXT NOT NULL UNIQUE COLLATE NOCASE, name TEXT NOT NULL,
			password_hash TEXT NOT NULL, created_at TIMESTAMP NOT NULL);
		INSERT INTO users VALUES ('old', 'alice@example.com', 'Alice', ?, '2026-12-01 10:00:00+00:00');`, string(hash))
	require.NoError(t, err)
	require.NoError(t, db.Close())

	s := start(t, path, "127.0.0.1")
	alice := s.browser("")
	var res recovered
	require.Equal(t, 200, alice.call("POST", "/api/auth/login", gin.H{"email": "alice@example.com", "password": "password-alice"}, &res))
	alice.Token = res.Token
	assert.Nil(t, res.User.RecoveryCodeAt, "the page shows a hint")
	status, _ := s.browser("").recover("alice", noCode, "a new password")
	assert.Equal(t, 401, status)

	status, made := alice.newCode("password-alice")
	require.Equal(t, 201, status)
	status, _ = s.browser("").recover("alice", made.RecoveryCode, "a new password")
	assert.Equal(t, 200, status)
}
