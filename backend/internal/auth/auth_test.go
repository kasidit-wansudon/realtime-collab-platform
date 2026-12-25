package auth

import (
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/store"
)

func TestSessionLifetime(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	defer db.Close()
	s, err := NewService(db, "secret", bcrypt.MinCost)
	require.NoError(t, err)
	now := time.Now()
	s.now = func() time.Time { return now }
	sessions := func() (n int) {
		require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&n))
		return n
	}

	user, err := s.Register("alice@example.com", "password", "Alice")
	require.NoError(t, err)
	tokens, err := s.StartSession(user.ID)
	require.NoError(t, err)

	// Used every six days, a session goes on for longer than one refresh token.
	for range 3 {
		now = now.Add(6 * 24 * time.Hour)
		_, err = s.ValidateAccess(tokens.Access)
		assert.ErrorIs(t, err, ErrInvalidToken)
		tokens, _, err = s.Refresh(tokens.Refresh)
		require.NoError(t, err)
		_, err = s.ValidateAccess(tokens.Access)
		require.NoError(t, err)
		_, err = s.StartSession(user.ID) // cleans up
		require.NoError(t, err)
	}

	now = now.Add(8 * 24 * time.Hour)
	_, _, err = s.Refresh(tokens.Refresh)
	assert.ErrorIs(t, err, ErrInvalidToken)
	_, err = s.StartSession(user.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, sessions(), "expired sessions are deleted")
}

func TestSignInDuringAPasswordChange(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	defer db.Close()
	// The usual cost makes the check of the password long enough to be overtaken.
	s, err := NewService(db, "secret", bcrypt.DefaultCost)
	require.NoError(t, err)
	user, err := s.Register("alice@example.com", "old password", "Alice")
	require.NoError(t, err)

	// Somebody who knows the old password signs in again and again.
	var signedIn, stopped sync.WaitGroup
	for range 4 {
		signedIn.Add(1)
		stopped.Go(func() {
			_, _, err := s.Login("alice@example.com", "old password")
			signedIn.Done()
			for err == nil {
				_, _, err = s.Login("alice@example.com", "old password")
			}
			assert.ErrorIs(t, err, ErrBadCredentials)
		})
	}
	signedIn.Wait()
	_, err = s.ChangePassword(user.ID, "old password", "new password")
	require.NoError(t, err)
	stopped.Wait()

	var sessions int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&sessions))
	assert.Equal(t, 1, sessions, "only the session of the browser that changed the password is left")
}
