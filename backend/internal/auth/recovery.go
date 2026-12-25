package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/models"
)

// ErrWrongCode does not tell whether the address or the recovery code is wrong.
var ErrWrongCode = errors.New("wrong email or recovery code, or the code was already used")

// A recovery code opens an account without its password. The server sends no email, so
// the user keeps the code. It has 20 characters of 5 bits: 100 random bits cannot be
// guessed, so a plain hash is enough to store it.
const (
	codeAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	codeLength   = 20
)

// newCode returns a code in groups of five characters.
func newCode() (string, error) {
	raw := make([]byte, codeLength)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	var code strings.Builder
	for i, b := range raw {
		if i > 0 && i%5 == 0 {
			code.WriteByte('-')
		}
		code.WriteByte(codeAlphabet[b&31])
	}
	return code.String(), nil
}

// ReadCode understands a code as people copy it from paper: small letters, any spaces
// and dashes, O for 0, I or L for 1. ok is false for everything that cannot be a code.
func ReadCode(text string) (code string, ok bool) {
	code = strings.Map(func(r rune) rune {
		switch {
		case r == 'O':
			return '0'
		case r == 'I', r == 'L':
			return '1'
		case r >= '0' && r <= '9', r >= 'A' && r <= 'Z':
			return r
		}
		return -1
	}, strings.ToUpper(text))
	return code, len(code) == codeLength && strings.Trim(code, codeAlphabet) == ""
}

// hashCode gives the same hash for the written form and that of ReadCode.
func hashCode(code string) string {
	sum := sha256.Sum256([]byte("recovery:" + strings.ReplaceAll(code, "-", "")))
	return hex.EncodeToString(sum[:])
}

// Recover sets a new password for the account with the given address and recovery code.
// It ends all sessions of the user and starts one. The code works once; the user gets
// the next one.
func (s *Service) Recover(email, code, password string) (user *models.User, tokens *Tokens, next string, err error) {
	used := hashCode(code)
	var id string
	err = s.db.QueryRow(`SELECT users.id FROM users JOIN recovery_codes ON user_id = users.id
		WHERE email = ? AND code_hash = ?`, strings.TrimSpace(email), used).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, "", ErrWrongCode
	}
	if err != nil {
		return nil, nil, "", err
	}
	if user, err = s.User(id); err != nil {
		return nil, nil, "", err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), s.cost)
	if err != nil {
		return nil, nil, "", err
	}
	if next, err = newCode(); err != nil {
		return nil, nil, "", err
	}
	now := s.now().UTC()
	user.RecoveryCodeAt = &now
	tokens, err = s.startOver(id, string(hash), func(tx *sql.Tx) error {
		// Asks for the code again: of two requests at the same time only one may use it.
		if err := changeOne(tx, ErrWrongCode, `UPDATE recovery_codes SET code_hash = ?, created_at = ?
			WHERE user_id = ? AND code_hash = ?`, hashCode(next), now, id, used); err != nil {
			return err
		}
		return changeOne(tx, ErrWrongCode, `UPDATE users SET password_hash = ? WHERE id = ?`, string(hash), id)
	})
	if err != nil {
		return nil, nil, "", err
	}
	return user, tokens, next, nil
}

// NewRecoveryCode replaces the recovery code of a user, or makes the first one. It
// needs the current password: a session alone must not be enough to keep the account.
func (s *Service) NewRecoveryCode(userID, current string) (code string, created time.Time, err error) {
	hash, err := s.checkPassword(userID, current)
	if err != nil {
		return "", time.Time{}, err
	}
	if code, err = newCode(); err != nil {
		return "", time.Time{}, err
	}
	created = s.now().UTC()
	// The password may have been changed since it was checked, for example because the
	// owner is just throwing somebody out who must not get a code now.
	err = changeOne(s.db, ErrWrongPassword, `INSERT INTO recovery_codes (user_id, code_hash, created_at)
		SELECT id, ?, ? FROM users WHERE id = ? AND password_hash = ?
		ON CONFLICT (user_id) DO UPDATE SET code_hash = excluded.code_hash, created_at = excluded.created_at`,
		hashCode(code), created, userID, hash)
	return code, created, err
}
