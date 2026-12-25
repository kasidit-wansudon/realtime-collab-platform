// Package auth manages accounts, passwords and tokens.
package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"golang.org/x/crypto/bcrypt"

	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/models"
)

const (
	accessLifetime  = 24 * time.Hour
	refreshLifetime = 7 * 24 * time.Hour
	deviceLifetime  = 180 * 24 * time.Hour

	kindAccess  = "access"
	kindRefresh = "refresh"
	kindDevice  = "device"
)

var (
	// ErrEmailTaken is returned when an account with the address exists.
	ErrEmailTaken = errors.New("email is already registered")
	// ErrBadCredentials does not tell whether the address or the password is wrong.
	ErrBadCredentials = errors.New("wrong email or password")
	// ErrWrongPassword is returned when a signed-in user gives a wrong current password.
	ErrWrongPassword = errors.New("the current password is wrong")
	// ErrInvalidToken is returned for tokens that are forged, expired or of the wrong kind.
	ErrInvalidToken = errors.New("invalid or expired token")
)

// Claims is the content of a token. The subject is the user ID, the ID that of the
// session or device.
type Claims struct {
	Kind string `json:"kind"`
	jwt.RegisteredClaims
}

// Session is one signed-in browser.
type Session struct {
	ID      string
	UserID  string
	Expires time.Time // when the token that was shown expires
}

// Tokens is what a user gets after signing in.
type Tokens struct {
	Access  string `json:"token"`
	Refresh string `json:"refresh_token"`
}

// Service handles accounts and tokens.
type Service struct {
	db     *sql.DB
	secret []byte
	cost   int
	now    func() time.Time
	dummy  []byte // compared when the address is unknown, so that both cases take equally long
}

// NewService creates an auth service. cost is the bcrypt cost.
func NewService(db *sql.DB, secret string, cost int) (*Service, error) {
	if secret == "" {
		return nil, errors.New("the token secret must not be empty")
	}
	dummy, err := bcrypt.GenerateFromPassword([]byte("no such user"), cost)
	if err != nil {
		return nil, err
	}
	return &Service{db: db, secret: []byte(secret), cost: cost, now: time.Now, dummy: dummy}, nil
}

// Register creates an account and its recovery code, which cannot be read again later.
func (s *Service) Register(email, password, name string) (user *models.User, code string, err error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), s.cost)
	if err != nil {
		return nil, "", err
	}
	if code, err = newCode(); err != nil {
		return nil, "", err
	}
	now := s.now().UTC()
	user = &models.User{
		ID:             uuid.NewString(),
		Email:          strings.TrimSpace(email),
		Name:           strings.TrimSpace(name),
		CreatedAt:      now,
		RecoveryCodeAt: &now,
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = tx.Rollback() }()
	if err := changeOne(tx, ErrEmailTaken, `INSERT INTO users (id, email, name, password_hash, created_at)
		VALUES (?, ?, ?, ?, ?) ON CONFLICT (email) DO NOTHING`,
		user.ID, user.Email, user.Name, string(hash), now); err != nil {
		return nil, "", err
	}
	if _, err := tx.Exec(`INSERT INTO recovery_codes (user_id, code_hash, created_at) VALUES (?, ?, ?)`,
		user.ID, hashCode(code), now); err != nil {
		return nil, "", err
	}
	return user, code, tx.Commit()
}

// Login checks an address and password and starts a session.
func (s *Service) Login(email, password string) (*models.User, *Tokens, error) {
	var id, hash string
	err := s.db.QueryRow(`SELECT id, password_hash FROM users WHERE email = ?`, strings.TrimSpace(email)).Scan(&id, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		_ = bcrypt.CompareHashAndPassword(s.dummy, []byte(password))
		return nil, nil, ErrBadCredentials
	}
	if err != nil {
		return nil, nil, err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return nil, nil, ErrBadCredentials
	}
	// The password may have been changed since the hash was read. A session that starts
	// now would then survive the end of all sessions.
	tokens, err := s.newSession(id, hash)
	if errors.Is(err, ErrWrongPassword) {
		return nil, nil, ErrBadCredentials
	}
	if err != nil {
		return nil, nil, err
	}
	user, err := s.User(id)
	return user, tokens, err
}

// User returns the account with the given ID.
func (s *Service) User(id string) (*models.User, error) {
	u := &models.User{}
	err := s.db.QueryRow(`SELECT users.id, email, name, users.created_at, recovery_codes.created_at
		FROM users LEFT JOIN recovery_codes ON user_id = users.id WHERE users.id = ?`, id).
		Scan(&u.ID, &u.Email, &u.Name, &u.CreatedAt, &u.RecoveryCodeAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInvalidToken
	}
	return u, err
}

// execer is the database or a transaction.
type execer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

// changeOne runs a statement that changes one row, and returns refused if there was none.
func changeOne(db execer, refused error, query string, args ...any) error {
	res, err := db.Exec(query, args...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return refused
	}
	return nil
}

// StartSession signs a user in who has just signed up.
func (s *Service) StartSession(userID string) (*Tokens, error) {
	hash, err := s.passwordHash("id", userID)
	if err != nil {
		return nil, err
	}
	return s.newSession(userID, hash)
}

func (s *Service) newSession(userID, hash string) (*Tokens, error) {
	if _, err := s.db.Exec(`DELETE FROM sessions WHERE expires_at <= ?`, s.now().Unix()); err != nil {
		return nil, err
	}
	return s.startSession(s.db, userID, hash)
}

// startSession returns ErrWrongPassword when hash is no longer that of the password.
func (s *Service) startSession(db execer, userID, hash string) (*Tokens, error) {
	id := uuid.NewString()
	if err := changeOne(db, ErrWrongPassword, `INSERT INTO sessions (id, user_id, expires_at)
		SELECT ?, id, ? FROM users WHERE id = ? AND password_hash = ?`,
		id, s.now().Add(refreshLifetime).Unix(), userID, hash); err != nil {
		return nil, err
	}
	return s.issueTokens(id, userID)
}

// Refresh continues the session of a refresh token with new tokens.
func (s *Service) Refresh(token string) (*Tokens, *models.User, error) {
	session, err := s.validate(token, kindRefresh)
	if err != nil {
		return nil, nil, err
	}
	if err := changeOne(s.db, ErrInvalidToken, `UPDATE sessions SET expires_at = ? WHERE id = ?`,
		s.now().Add(refreshLifetime).Unix(), session.ID); err != nil {
		return nil, nil, err
	}
	user, err := s.User(session.UserID)
	if err != nil {
		return nil, nil, err
	}
	tokens, err := s.issueTokens(session.ID, session.UserID)
	return tokens, user, err
}

// ChangePassword sets a new password and ends all sessions of the user, also the one
// that asks: somebody else may have a copy of its tokens. It gets a new one.
func (s *Service) ChangePassword(userID, current, password string) (*Tokens, error) {
	old, err := s.checkPassword(userID, current)
	if err != nil {
		return nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), s.cost)
	if err != nil {
		return nil, err
	}
	return s.startOver(userID, string(hash), func(tx *sql.Tx) error {
		// Two changes at the same time: the second one no longer knows the current password.
		return changeOne(tx, ErrWrongPassword, `UPDATE users SET password_hash = ? WHERE id = ? AND password_hash = ?`,
			string(hash), userID, old)
	})
}

// startOver sets the password with change, which must result in the given hash, ends all
// sessions of the user and starts a new one. All of it happens or nothing.
func (s *Service) startOver(userID, hash string, change func(*sql.Tx) error) (*Tokens, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := change(tx); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`DELETE FROM sessions WHERE user_id = ?`, userID); err != nil {
		return nil, err
	}
	tokens, err := s.startSession(tx, userID, hash)
	if err != nil {
		return nil, err
	}
	return tokens, tx.Commit()
}

// checkPassword returns the hash that fits the current password of a user.
func (s *Service) checkPassword(userID, current string) (hash string, err error) {
	if hash, err = s.passwordHash("id", userID); err != nil {
		return "", err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(current)) != nil {
		return "", ErrWrongPassword
	}
	return hash, nil
}

// passwordHash finds the hash by "id" or "email".
func (s *Service) passwordHash(column, value string) (hash string, err error) {
	err = s.db.QueryRow(`SELECT password_hash FROM users WHERE `+column+` = ?`, value).Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrInvalidToken
	}
	return hash, err
}

func (s *Service) issueTokens(sessionID, userID string) (*Tokens, error) {
	access, err := s.sign(s.secret, kindAccess, sessionID, userID, accessLifetime)
	if err != nil {
		return nil, err
	}
	refresh, err := s.sign(s.secret, kindRefresh, sessionID, userID, refreshLifetime)
	if err != nil {
		return nil, err
	}
	return &Tokens{Access: access, Refresh: refresh}, nil
}

func (s *Service) sign(key []byte, kind, id, userID string, lifetime time.Duration) (string, error) {
	now := s.now()
	return jwt.NewWithClaims(jwt.SigningMethodHS256, &Claims{
		Kind: kind,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        id,
			Subject:   userID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(lifetime)),
		},
	}).SignedString(key)
}

// ValidateAccess checks an access token and that its session has not ended.
func (s *Service) ValidateAccess(token string) (*Session, error) {
	session, err := s.validate(token, kindAccess)
	if err != nil {
		return nil, err
	}
	return session, s.Active(session.ID)
}

// Active returns ErrInvalidToken when a session has ended.
func (s *Service) Active(sessionID string) error {
	var found int
	err := s.db.QueryRow(`SELECT 1 FROM sessions WHERE id = ?`, sessionID).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidToken
	}
	return err
}

func (s *Service) validate(token, kind string) (*Session, error) {
	claims, err := s.parse(s.secret, token, kind)
	if err != nil {
		return nil, err
	}
	return &Session{ID: claims.ID, UserID: claims.Subject, Expires: claims.ExpiresAt.Time}, nil
}

func (s *Service) parse(key []byte, token, kind string) (*Claims, error) {
	claims := &Claims{}
	_, err := jwt.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) { return key, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired(), jwt.WithTimeFunc(s.now))
	if err != nil || claims.Kind != kind || claims.Subject == "" || claims.ID == "" {
		return nil, ErrInvalidToken
	}
	return claims, nil
}

// --- Known devices ---
//
// A browser that has signed in to an account keeps a device token for it. It gives no
// access. It only shows that the owner has used this browser, so that wrong passwords
// tried elsewhere do not keep the owner out. The password hash is part of the key:
// changing the password makes all browsers unknown again.

func (s *Service) deviceKey(hash string) []byte {
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(kindDevice + hash))
	return mac.Sum(nil)
}

// DeviceToken makes a token for the browser in which a user has just signed in.
func (s *Service) DeviceToken(userID string) (token string, lifetime time.Duration, err error) {
	hash, err := s.passwordHash("id", userID)
	if err != nil {
		return "", 0, err
	}
	token, err = s.sign(s.deviceKey(hash), kindDevice, uuid.NewString(), userID, deviceLifetime)
	return token, deviceLifetime, err
}

// KnownDevice returns the ID of a device token if it belongs to the account with the
// given address.
func (s *Service) KnownDevice(token, email string) (id string, ok bool) {
	hash, err := s.passwordHash("email", strings.TrimSpace(email))
	if err != nil {
		return "", false
	}
	claims, err := s.parse(s.deviceKey(hash), token, kindDevice)
	if err != nil {
		return "", false
	}
	return claims.ID, true
}

const sessionKey = "session"

// Middleware lets only requests with a valid access token pass.
func (s *Service) Middleware(c *gin.Context) {
	scheme, token, _ := strings.Cut(c.GetHeader("Authorization"), " ")
	session, err := s.ValidateAccess(token)
	if err != nil && !errors.Is(err, ErrInvalidToken) {
		log.Error().Err(err).Msg("cannot check the session")
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	if err != nil || !strings.EqualFold(scheme, "Bearer") {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": ErrInvalidToken.Error()})
		return
	}
	c.Set(sessionKey, session)
}

// Current returns the session that Middleware found.
func Current(c *gin.Context) *Session {
	return c.MustGet(sessionKey).(*Session)
}

// UserID returns the user that Middleware found.
func UserID(c *gin.Context) string {
	return Current(c).UserID
}
