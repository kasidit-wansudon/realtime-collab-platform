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

	user, _, err := s.Register("alice@example.com", "password", "Alice")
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
	user, _, err := s.Register("alice@example.com", "old password", "Alice")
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

func TestReadCode(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		code, err := newCode()
		require.NoError(t, err)
		require.Regexp(t, `^([0-9A-HJKMNP-TV-Z]{5}-){3}[0-9A-HJKMNP-TV-Z]{5}$`, code)
		require.False(t, seen[code])
		seen[code] = true
		read, ok := ReadCode(code)
		require.True(t, ok)
		require.Equal(t, hashCode(code), hashCode(read))
	}
	for text, want := range map[string]string{
		"01234-56789-ABCDE-FGHJK":          "0123456789ABCDEFGHJK",
		" 0123456789abcdefghjk\n":          "0123456789ABCDEFGHJK",
		"o1234 56789 – abcde – fghjk":      "0123456789ABCDEFGHJK",
		"0I234-56789-ABCDE-FGHJK":          "0123456789ABCDEFGHJK",
		"0l234-56789-ABCDE-FGHJK":          "0123456789ABCDEFGHJK",
		"":                                 "",
		"01234-56789-ABCDE-FGHJ":           "",
		"01234-56789-ABCDE-FGHJK-M":        "",
		"01234-56789-ABCDE-FGHJU":          "", // no U in a code
		"01234-56789-ABCDE-FGH\U0001F600J": "",
	} {
		code, ok := ReadCode(text)
		assert.Equal(t, want != "", ok, text)
		if ok {
			assert.Equal(t, want, code, text)
		}
	}
}

// newService has the usual cost, which makes the check of a password long enough to be
// overtaken.
func newService(t *testing.T) (s *Service, sessions func() int) {
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	s, err = NewService(db, "secret", bcrypt.DefaultCost)
	require.NoError(t, err)
	return s, func() (n int) {
		require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&n))
		return n
	}
}

func TestSignInDuringARecovery(t *testing.T) {
	s, sessions := newService(t)
	user, code, err := s.Register("alice@example.com", "old password", "Alice")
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
	recovered, tokens, _, err := s.Recover("alice@example.com", code, "new password")
	require.NoError(t, err)
	stopped.Wait()

	assert.Equal(t, 1, sessions(), "only the session of the browser with the recovery code is left")
	session, err := s.ValidateAccess(tokens.Access)
	require.NoError(t, err)
	assert.Equal(t, user.ID, session.UserID)
	assert.Equal(t, user.ID, recovered.ID)
}

func TestNewCodeDuringARecovery(t *testing.T) {
	s, _ := newService(t)
	user, code, err := s.Register("alice@example.com", "old password", "Alice")
	require.NoError(t, err)

	// Somebody who knows the old password asks for a code of their own. The clock is read
	// after the password was found right, and there the owner is faster.
	var next string
	s.now = func() time.Time {
		s.now = time.Now
		_, _, next, err = s.Recover("alice@example.com", code, "new password")
		require.NoError(t, err)
		return time.Now()
	}
	stolen, _, err := s.NewRecoveryCode(user.ID, "old password")
	require.NotEmpty(t, next)
	assert.ErrorIs(t, err, ErrWrongPassword)

	_, _, _, err = s.Recover("alice@example.com", stolen, "password of eve")
	assert.ErrorIs(t, err, ErrWrongCode)
	_, _, _, err = s.Recover("alice@example.com", next, "newer password")
	assert.NoError(t, err, "the owner's next code still works")
}
