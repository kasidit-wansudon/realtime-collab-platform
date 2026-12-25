package api

import (
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/ws"
)

// browser is somebody who is not signed in, at an address.
func (s *server) browser(address string) *user { return &user{s: s, Address: address} }

func (u *user) login(name, password string) int {
	u.s.t.Helper()
	return u.call("POST", "/api/auth/login", gin.H{"email": name + "@example.com", "password": password}, nil)
}

func TestGuessingOnePassword(t *testing.T) {
	s := newServer(t)
	alice := s.register("alice")
	s.register("bob")
	eve := s.browser("203.0.113.1")

	for range 5 {
		require.Equal(t, 401, eve.login("alice", "wrong"))
	}
	assert.Equal(t, 429, eve.login("alice", "wrong"))
	assert.Equal(t, 429, eve.login("ALICE", "wrong"), "another spelling of the address is the same account")
	assert.Equal(t, 429, eve.login("alice", "password-alice"), "a refused attempt must not tell that the password is right")
	var refused struct{ Error string }
	eve.call("POST", "/api/auth/login", gin.H{"email": "alice@example.com", "password": "x"}, &refused)
	assert.Regexp(t, `try again in [1-6]?\d seconds`, refused.Error)

	assert.Equal(t, 200, s.browser("203.0.113.2").login("alice", "password-alice"), "other addresses are not affected")
	assert.Equal(t, 200, s.browser("203.0.113.1").login("bob", "password-bob"), "other accounts are not affected")
	alice.Address = "203.0.113.1"
	assert.Equal(t, 200, alice.login("alice", "password-alice"), "a known browser at the same address is not affected")
	assert.Equal(t, 200, alice.call("GET", "/api/me", nil, nil))

	// The cookie of an account does not help against another one, and has a limit itself.
	mallory := s.register("mallory")
	mallory.Address = "203.0.113.1"
	assert.Equal(t, 429, mallory.login("alice", "wrong"))
	for range 5 {
		require.Equal(t, 401, alice.login("alice", "wrong"))
	}
	assert.Equal(t, 429, alice.login("alice", "wrong"))
}

func TestGuessingAtTheSameTime(t *testing.T) {
	s := newServer(t)
	s.register("alice")
	var checked atomic.Int32
	var wg sync.WaitGroup
	for range 30 {
		wg.Go(func() {
			if s.browser("203.0.113.1").login("alice", "wrong") == 401 {
				checked.Add(1)
			}
		})
	}
	wg.Wait()
	assert.Equal(t, int32(5), checked.Load())
}

func TestGuessingManyAccountsFromOneAddress(t *testing.T) {
	s := newServer(t)
	s.register("alice")
	eve := s.browser("203.0.113.1")
	for i := range 20 {
		require.Equal(t, 401, eve.login(fmt.Sprintf("user%d", i), "Password123"))
	}
	assert.Equal(t, 429, eve.login("alice", "password-alice"))
	assert.Equal(t, 200, s.browser("203.0.113.2").login("alice", "password-alice"))
}

func TestGuessingFromManyAddressesDoesNotLockTheOwnerOut(t *testing.T) {
	s := newServer(t)
	alice := s.register("alice")
	for i := range 100 {
		require.Equal(t, 401, s.browser(fmt.Sprintf("203.0.113.%d", i/5)).login("alice", "wrong"))
	}
	stranger := s.browser("198.51.100.1")
	assert.Equal(t, 429, stranger.login("alice", "wrong"))
	assert.Equal(t, 401, stranger.login("bob", "wrong"), "only this account is protected")

	alice.Address = "198.51.100.2"
	assert.Equal(t, 200, alice.login("alice", "password-alice"), "the owner's browser is let in")
}

func TestRightPasswordsDoNotCount(t *testing.T) {
	s := newServer(t)
	s.register("alice")
	for range 30 {
		require.Equal(t, 200, s.browser("203.0.113.1").login("alice", "password-alice"))
	}
}

func TestForwardedHeaderNeedsATrustedProxy(t *testing.T) {
	s := start(t, filepath.Join(t.TempDir(), "test.db"), "")
	for i := range 5 {
		require.Equal(t, 401, s.browser(fmt.Sprintf("203.0.113.%d", i)).login("alice", "wrong"))
	}
	assert.Equal(t, 429, s.browser("203.0.113.9").login("alice", "wrong"), "the header must not give new attempts")
}

func TestSignUpLimits(t *testing.T) {
	s := newServer(t)
	signUp := func(address, name string) int {
		return s.browser(address).call("POST", "/api/auth/register",
			gin.H{"email": name + "@example.com", "password": "long enough", "name": name}, nil)
	}
	for i := range 20 {
		require.Equal(t, 201, signUp("203.0.113.1", fmt.Sprintf("user%d", i)))
	}
	assert.Equal(t, 429, signUp("203.0.113.1", "user20"))
	assert.Equal(t, 201, signUp("203.0.113.2", "user20"))

	for i := range 5 {
		require.Contains(t, []int{201, 409}, signUp(fmt.Sprintf("198.51.100.%d", i), "carol"))
	}
	assert.Equal(t, 429, signUp("198.51.100.9", "carol"))
	assert.Equal(t, 200, s.browser("198.51.100.9").login("carol", "long enough"), "signing in is counted apart")
}

func (u *user) changePassword(current, password string, result any) int {
	u.s.t.Helper()
	return u.call("POST", "/api/auth/password", gin.H{"current_password": current, "new_password": password}, result)
}

func TestChangePassword(t *testing.T) {
	s := newServer(t)
	alice, bob := s.register("alice"), s.register("bob")
	r, doc := alice.newRoom(false)
	bob.joinAs(alice, r.ID, "editor")

	// Somebody else is signed in to Alice's account.
	var tokens struct {
		Token        string `json:"token"`
		RefreshToken string `json:"refresh_token"`
	}
	thief := s.browser("203.0.113.1")
	require.Equal(t, 200, thief.call("POST", "/api/auth/login", gin.H{"email": "alice@example.com", "password": "password-alice"}, &tokens))
	thief.Token, thief.Refresh = tokens.Token, tokens.RefreshToken
	require.Equal(t, 200, thief.call("GET", "/api/me", nil, nil))

	own, stolen, other := alice.open(doc.ID), thief.open(doc.ID), bob.open(doc.ID)
	for _, sock := range []*socket{own, stolen, other} {
		require.Equal(t, "sync ", sock.next())
	}

	assert.Equal(t, 401, s.browser("").changePassword("password-alice", "a new password", nil))
	assert.Equal(t, 403, thief.changePassword("wrong", "a new password", nil))
	assert.Equal(t, 400, alice.changePassword("password-alice", "short", nil))
	assert.Equal(t, 200, thief.call("GET", "/api/me", nil, nil), "a refused change ends nothing")

	old := *alice
	require.Equal(t, 200, alice.changePassword("password-alice", "a new password", &tokens))
	alice.Token, alice.Refresh = tokens.Token, tokens.RefreshToken

	assert.Equal(t, ws.CloseUnauthorized, stolen.closed())
	assert.Equal(t, ws.CloseUnauthorized, own.closed(), "the old session of this browser ends too")
	other.send(0, "still here")
	for msg := ""; msg != "stored"; {
		msg = other.next()
	}

	for name, u := range map[string]*user{"thief": thief, "copy of the old tokens": &old} {
		assert.Equal(t, 401, u.call("GET", "/api/me", nil, nil), name)
		assert.Equal(t, 401, u.call("POST", "/api/auth/refresh", gin.H{"refresh_token": u.Refresh}, nil), name)
		assert.Equal(t, ws.CloseUnauthorized, u.open(doc.ID).closed(), name)
	}
	assert.Equal(t, 200, alice.call("GET", "/api/me", nil, nil))
	assert.Equal(t, 200, alice.call("POST", "/api/auth/refresh", gin.H{"refresh_token": alice.Refresh}, nil))
	assert.Equal(t, "sync still here", alice.open(doc.ID).next())

	assert.Equal(t, 401, s.browser("203.0.113.2").login("alice", "password-alice"))
	assert.Equal(t, 200, s.browser("203.0.113.2").login("alice", "a new password"))

	// The thief's browser has signed in before, but with the old password.
	for range 5 {
		require.Equal(t, 401, thief.login("alice", "guess"))
	}
	assert.Equal(t, 429, s.browser(thief.Address).login("alice", "guess"), "so it counts like every unknown browser")
}

func TestGuessingTheCurrentPassword(t *testing.T) {
	s := newServer(t)
	alice := s.register("alice")
	for range 5 {
		require.Equal(t, 403, alice.changePassword("wrong", "a new password", nil))
	}
	assert.Equal(t, 429, alice.changePassword("password-alice", "a new password", nil))

	// The owner signs in again and is not held up by somebody with a stolen session.
	owner := s.browser("")
	var tokens struct{ Token string }
	require.Equal(t, 200, owner.call("POST", "/api/auth/login", gin.H{"email": "alice@example.com", "password": "password-alice"}, &tokens))
	owner.Token = tokens.Token
	assert.Equal(t, 200, owner.changePassword("password-alice", "a new password", nil))
}
