// Package auth manages accounts, passwords and tokens.
package auth

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/models"
)

const (
	accessLifetime  = 24 * time.Hour
	refreshLifetime = 7 * 24 * time.Hour

	kindAccess  = "access"
	kindRefresh = "refresh"
)

var (
	// ErrEmailTaken is returned when an account with the address exists.
	ErrEmailTaken = errors.New("email is already registered")
	// ErrBadCredentials does not tell whether the address or the password is wrong.
	ErrBadCredentials = errors.New("wrong email or password")
	// ErrInvalidToken is returned for tokens that are forged, expired or of the wrong kind.
	ErrInvalidToken = errors.New("invalid or expired token")
)

// Claims is the content of a token. The subject is the user ID.
type Claims struct {
	Kind string `json:"kind"`
	jwt.RegisteredClaims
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
	return &Service{db: db, secret: []byte(secret), cost: cost, dummy: dummy}, nil
}

// Register creates an account.
func (s *Service) Register(email, password, name string) (*models.User, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), s.cost)
	if err != nil {
		return nil, err
	}
	user := &models.User{
		ID:        uuid.NewString(),
		Email:     strings.TrimSpace(email),
		Name:      strings.TrimSpace(name),
		CreatedAt: time.Now().UTC(),
	}
	res, err := s.db.Exec(`INSERT INTO users (id, email, name, password_hash, created_at)
		VALUES (?, ?, ?, ?, ?) ON CONFLICT (email) DO NOTHING`,
		user.ID, user.Email, user.Name, string(hash), user.CreatedAt)
	if err != nil {
		return nil, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return nil, err
	} else if n == 0 {
		return nil, ErrEmailTaken
	}
	return user, nil
}

// Login checks an address and password.
func (s *Service) Login(email, password string) (*models.User, error) {
	var id, hash string
	err := s.db.QueryRow(`SELECT id, password_hash FROM users WHERE email = ?`, strings.TrimSpace(email)).Scan(&id, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		_ = bcrypt.CompareHashAndPassword(s.dummy, []byte(password))
		return nil, ErrBadCredentials
	}
	if err != nil {
		return nil, err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return nil, ErrBadCredentials
	}
	return s.User(id)
}

// User returns the account with the given ID.
func (s *Service) User(id string) (*models.User, error) {
	u := &models.User{}
	err := s.db.QueryRow(`SELECT id, email, name, created_at FROM users WHERE id = ?`, id).
		Scan(&u.ID, &u.Email, &u.Name, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInvalidToken
	}
	return u, err
}

// IssueTokens signs an access and a refresh token for a user.
func (s *Service) IssueTokens(userID string) (*Tokens, error) {
	access, err := s.sign(userID, kindAccess, accessLifetime)
	if err != nil {
		return nil, err
	}
	refresh, err := s.sign(userID, kindRefresh, refreshLifetime)
	if err != nil {
		return nil, err
	}
	return &Tokens{Access: access, Refresh: refresh}, nil
}

func (s *Service) sign(userID, kind string, lifetime time.Duration) (string, error) {
	now := time.Now()
	return jwt.NewWithClaims(jwt.SigningMethodHS256, &Claims{
		Kind: kind,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(lifetime)),
		},
	}).SignedString(s.secret)
}

// ValidateAccess checks an access token and returns the user ID and the expiry.
func (s *Service) ValidateAccess(token string) (userID string, expires time.Time, err error) {
	return s.validate(token, kindAccess)
}

// ValidateRefresh checks a refresh token and returns the user ID.
func (s *Service) ValidateRefresh(token string) (string, error) {
	userID, _, err := s.validate(token, kindRefresh)
	return userID, err
}

func (s *Service) validate(token, kind string) (string, time.Time, error) {
	claims := &Claims{}
	_, err := jwt.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) { return s.secret, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
	if err != nil || claims.Kind != kind || claims.Subject == "" {
		return "", time.Time{}, ErrInvalidToken
	}
	return claims.Subject, claims.ExpiresAt.Time, nil
}

const userKey = "userID"

// Middleware lets only requests with a valid access token pass.
func (s *Service) Middleware(c *gin.Context) {
	scheme, token, _ := strings.Cut(c.GetHeader("Authorization"), " ")
	userID, _, err := s.ValidateAccess(token)
	if err != nil || !strings.EqualFold(scheme, "Bearer") {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": ErrInvalidToken.Error()})
		return
	}
	c.Set(userKey, userID)
}

// UserID returns the user that Middleware found.
func UserID(c *gin.Context) string {
	return c.GetString(userKey)
}
