// Package api is the HTTP interface of the server.
package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/rs/zerolog/log"

	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/auth"
	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/limit"
	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/models"
	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/room"
	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/ws"
)

const maxBody = 4 << 20

// Handler holds all HTTP handler dependencies.
type Handler struct {
	auth     *auth.Service
	room     *room.Service
	hub      *ws.Hub
	proxies  limit.Proxies
	attempts *attempts
}

// NewHandler creates a new API handler. proxies are believed when they tell the address
// of a client.
func NewHandler(authSvc *auth.Service, roomSvc *room.Service, hub *ws.Hub, proxies limit.Proxies) *Handler {
	return &Handler{auth: authSvc, room: roomSvc, hub: hub, proxies: proxies, attempts: newAttempts()}
}

// Router returns all routes of the server.
func (h *Handler) Router() *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery(), requestLogger, func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBody)
	})

	r.GET("/health", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) })
	r.GET("/ws", gin.WrapH(h.hub))

	public := r.Group("/api/auth")
	public.POST("/register", h.Register)
	public.POST("/login", h.Login)
	public.POST("/refresh", h.RefreshToken)
	public.POST("/recover", h.Recover)
	public.POST("/password", h.auth.Middleware, h.ChangePassword)
	public.POST("/recovery-code", h.auth.Middleware, h.NewRecoveryCode)

	p := r.Group("/api", h.auth.Middleware)
	p.GET("/me", h.GetCurrentUser)

	p.GET("/rooms", h.ListRooms)
	p.POST("/rooms", h.CreateRoom)
	p.GET("/rooms/:id", h.GetRoom)
	p.PUT("/rooms/:id", h.UpdateRoom)
	p.DELETE("/rooms/:id", h.DeleteRoom)
	p.GET("/rooms/:id/members", h.ListMembers)
	p.DELETE("/rooms/:id/members/:userID", h.RemoveMember)
	p.POST("/rooms/:id/invites", h.CreateInvite)
	p.POST("/invites/:token/accept", h.AcceptInvite)

	p.GET("/rooms/:id/documents", h.ListDocuments)
	p.POST("/rooms/:id/documents", h.CreateDocument)
	p.PUT("/documents/:id", h.RenameDocument)
	p.DELETE("/documents/:id", h.DeleteDocument)
	p.GET("/documents/:id/versions", h.ListVersions)
	p.POST("/documents/:id/versions", h.CreateVersion)
	return r
}

func requestLogger(c *gin.Context) {
	start := time.Now()
	c.Next()
	// The route, not the path: invite tokens do not belong in logs.
	log.Info().
		Str("method", c.Request.Method).
		Str("route", c.FullPath()).
		Int("status", c.Writer.Status()).
		Dur("latency", time.Since(start)).
		Msg("request")
}

// fail maps an error to an answer. Unknown errors are logged, not shown.
func fail(c *gin.Context, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, room.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, room.ErrForbidden), errors.Is(err, auth.ErrWrongPassword):
		status = http.StatusForbidden
	case errors.Is(err, auth.ErrEmailTaken):
		status = http.StatusConflict
	case errors.Is(err, auth.ErrBadCredentials), errors.Is(err, auth.ErrWrongCode), errors.Is(err, auth.ErrInvalidToken):
		status = http.StatusUnauthorized
	default:
		log.Error().Err(err).Str("route", c.FullPath()).Msg("request failed")
		err = errors.New("internal error")
	}
	c.AbortWithStatusJSON(status, gin.H{"error": err.Error()})
}

// answer sends a result or the error.
func answer(c *gin.Context, status int, result any, err error) {
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(status, result)
}

// bind reads the JSON body and answers with an error if it is not valid.
func bind(c *gin.Context, req any) bool {
	err := c.ShouldBindJSON(req)
	if err == nil {
		return true
	}
	status, text := http.StatusBadRequest, "invalid request"
	var fields validator.ValidationErrors
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &fields):
		text = explain(fields[0])
	case errors.As(err, &tooLarge):
		status, text = http.StatusRequestEntityTooLarge, "This is too large to be saved."
	}
	c.AbortWithStatusJSON(status, gin.H{"error": text})
	return false
}

// fieldNames has the words that the page uses for the fields people fill in.
var fieldNames = map[string]string{
	"Email": "email address", "Password": "password", "Current": "current password", "Name": "name",
	"Description": "description", "Title": "title", "Code": "recovery code",
}

// explain says in words for people what is wrong with a field.
func explain(field validator.FieldError) string {
	name, ok := fieldNames[field.Field()]
	if !ok {
		return "invalid request"
	}
	switch field.Tag() {
	case "required":
		return "The " + name + " must not be empty."
	case "email":
		return "Please enter a complete email address, for example name@example.com."
	case "min":
		return "The " + name + " must have at least " + field.Param() + " characters."
	case "max":
		return "The " + name + " must not be longer than " + field.Param() + " characters."
	}
	return "invalid request"
}

// --- Accounts ---

type session struct {
	*auth.Tokens
	User *models.User `json:"user"`
	// RecoveryCode is only sent when it was made just now.
	RecoveryCode string `json:"recovery_code,omitempty"`
}

// deviceCookie marks a browser that has signed in before. It gives no access, see
// auth.KnownDevice, so it may also be used without HTTPS.
const deviceCookie = "device"

// device returns the ID of this browser if it is known for the account, or "".
func (h *Handler) device(c *gin.Context, email string) string {
	cookie, err := c.Cookie(deviceCookie)
	if err != nil {
		return ""
	}
	id, _ := h.auth.KnownDevice(cookie, email)
	return id
}

// sendSession answers with a new session after signing in or up, or with the error.
// code is the new recovery code, if there is one.
func (h *Handler) sendSession(c *gin.Context, status int, tokens *auth.Tokens, user *models.User, code string, err error) {
	if err != nil {
		fail(c, err)
		return
	}
	device, lifetime, err := h.auth.DeviceToken(user.ID)
	if err != nil {
		fail(c, err)
		return
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name: deviceCookie, Value: device, Path: "/api/auth", MaxAge: int(lifetime.Seconds()),
		HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
	c.JSON(status, session{tokens, user, code})
}

// tooLong answers with 400 if bcrypt cannot use the whole password.
func tooLong(c *gin.Context, password string) bool {
	if len(password) <= 72 {
		return false
	}
	c.JSON(http.StatusBadRequest, gin.H{"error": "the password must not be longer than 72 bytes"})
	return true
}

// Register creates a new user account.
func (h *Handler) Register(c *gin.Context) {
	var req struct {
		Email    string `json:"email" binding:"required,email,max=200"`
		Password string `json:"password" binding:"required,min=8"`
		Name     string `json:"name" binding:"required,max=100"`
	}
	if !bind(c, &req) || tooLong(c, req.Password) {
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "the name must not be empty"})
		return
	}
	if !allowed(c, h.attempts.signUp(h.proxies.Client(c.Request), req.Email)) {
		return
	}
	user, code, err := h.auth.Register(req.Email, req.Password, req.Name)
	if err != nil {
		fail(c, err)
		return
	}
	tokens, err := h.auth.StartSession(user.ID)
	h.sendSession(c, http.StatusCreated, tokens, user, code, err)
}

// Login authenticates a user and returns tokens.
func (h *Handler) Login(c *gin.Context) {
	var req struct {
		Email    string `json:"email" binding:"required,max=200"`
		Password string `json:"password" binding:"required"`
	}
	if !bind(c, &req) {
		return
	}
	uses := h.attempts.signIn(h.proxies.Client(c.Request), req.Email, h.device(c, req.Email))
	if !allowed(c, uses) {
		return
	}
	user, tokens, err := h.auth.Login(req.Email, req.Password)
	if !errors.Is(err, auth.ErrBadCredentials) {
		limit.ReturnAll(uses...)
	}
	h.sendSession(c, http.StatusOK, tokens, user, "", err)
}

// RefreshToken issues new tokens for a refresh token.
func (h *Handler) RefreshToken(c *gin.Context) {
	var req struct {
		RefreshToken string `json:"refresh_token" binding:"required"`
	}
	if bind(c, &req) {
		tokens, user, err := h.auth.Refresh(req.RefreshToken)
		answer(c, http.StatusOK, session{Tokens: tokens, User: user}, err)
	}
}

// ChangePassword sets a new password, ends all sessions of the user with their
// WebSockets and gives this browser a new session.
func (h *Handler) ChangePassword(c *gin.Context) {
	var req struct {
		Current  string `json:"current_password" binding:"required"`
		Password string `json:"new_password" binding:"required,min=8"`
	}
	if !bind(c, &req) || tooLong(c, req.Password) {
		return
	}
	current := auth.Current(c)
	uses := h.attempts.currentPassword(current.ID)
	if !allowed(c, uses) {
		return
	}
	tokens, err := h.auth.ChangePassword(current.UserID, req.Current, req.Password)
	if !errors.Is(err, auth.ErrWrongPassword) {
		limit.ReturnAll(uses...)
	}
	if err != nil {
		fail(c, err)
		return
	}
	h.hub.SignOut(current.UserID)
	user, err := h.auth.User(current.UserID)
	h.sendSession(c, http.StatusOK, tokens, user, "", err)
}

// Recover sets a new password with the recovery code, ends all sessions of the user with
// their WebSockets and signs this browser in. The answer has the next code.
func (h *Handler) Recover(c *gin.Context) {
	var req struct {
		Email    string `json:"email" binding:"required,max=200"`
		Code     string `json:"recovery_code" binding:"required,max=100"`
		Password string `json:"new_password" binding:"required,min=8"`
	}
	if !bind(c, &req) || tooLong(c, req.Password) {
		return
	}
	code, ok := auth.ReadCode(req.Code)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "A recovery code has 20 letters and numbers. Please check that it is complete."})
		return
	}
	uses := h.attempts.recovery(h.proxies.Client(c.Request), req.Email, h.device(c, req.Email))
	if !allowed(c, uses) {
		return
	}
	user, tokens, next, err := h.auth.Recover(req.Email, code, req.Password)
	if !errors.Is(err, auth.ErrWrongCode) {
		limit.ReturnAll(uses...)
	}
	if err == nil {
		h.hub.SignOut(user.ID)
	}
	h.sendSession(c, http.StatusOK, tokens, user, next, err)
}

// NewRecoveryCode makes a new recovery code; the one before stops working.
func (h *Handler) NewRecoveryCode(c *gin.Context) {
	var req struct {
		Current string `json:"current_password" binding:"required"`
	}
	if !bind(c, &req) {
		return
	}
	current := auth.Current(c)
	uses := h.attempts.currentPassword(current.ID)
	if !allowed(c, uses) {
		return
	}
	code, created, err := h.auth.NewRecoveryCode(current.UserID, req.Current)
	if !errors.Is(err, auth.ErrWrongPassword) {
		limit.ReturnAll(uses...)
	}
	answer(c, http.StatusCreated, gin.H{"recovery_code": code, "recovery_code_at": created}, err)
}

// GetCurrentUser returns the signed-in user.
func (h *Handler) GetCurrentUser(c *gin.Context) {
	user, err := h.auth.User(auth.UserID(c))
	answer(c, http.StatusOK, user, err)
}

// --- Rooms ---

type roomRequest struct {
	Name        string `json:"name" binding:"required,max=100"`
	Description string `json:"description" binding:"max=1000"`
	IsPublic    bool   `json:"is_public"`
}

// ListRooms returns all rooms the user may see.
func (h *Handler) ListRooms(c *gin.Context) {
	rooms, err := h.room.List(auth.UserID(c))
	answer(c, http.StatusOK, rooms, err)
}

// CreateRoom creates a new room.
func (h *Handler) CreateRoom(c *gin.Context) {
	var req roomRequest
	if bind(c, &req) {
		r, err := h.room.Create(auth.UserID(c), req.Name, req.Description, req.IsPublic)
		answer(c, http.StatusCreated, r, err)
	}
}

// GetRoom returns a single room.
func (h *Handler) GetRoom(c *gin.Context) {
	r, err := h.room.Get(auth.UserID(c), c.Param("id"))
	answer(c, http.StatusOK, r, err)
}

// UpdateRoom changes a room.
func (h *Handler) UpdateRoom(c *gin.Context) {
	var req roomRequest
	if !bind(c, &req) {
		return
	}
	r, err := h.room.Update(auth.UserID(c), c.Param("id"), req.Name, req.Description, req.IsPublic)
	if err == nil && !r.IsPublic {
		// Visitors lose access; members reconnect by themselves.
		h.hub.Recheck(r.ID)
	}
	answer(c, http.StatusOK, r, err)
}

// DeleteRoom removes a room.
func (h *Handler) DeleteRoom(c *gin.Context) {
	err := h.room.Delete(auth.UserID(c), c.Param("id"))
	if err == nil {
		h.hub.Disconnect(c.Param("id"), "", "")
	}
	answer(c, http.StatusOK, gin.H{"message": "room deleted"}, err)
}

// ListMembers returns room members.
func (h *Handler) ListMembers(c *gin.Context) {
	members, err := h.room.Members(auth.UserID(c), c.Param("id"))
	answer(c, http.StatusOK, members, err)
}

// RemoveMember removes a member or lets the user leave.
func (h *Handler) RemoveMember(c *gin.Context) {
	err := h.room.RemoveMember(auth.UserID(c), c.Param("id"), c.Param("userID"))
	if err == nil {
		h.hub.Disconnect(c.Param("id"), "", c.Param("userID"))
	}
	answer(c, http.StatusOK, gin.H{"message": "member removed"}, err)
}

// CreateInvite creates a token that lets others join the room.
func (h *Handler) CreateInvite(c *gin.Context) {
	var req struct {
		Role string `json:"role" binding:"required,oneof=editor viewer"`
	}
	if bind(c, &req) {
		inv, err := h.room.Invite(auth.UserID(c), c.Param("id"), req.Role)
		answer(c, http.StatusCreated, inv, err)
	}
}

// AcceptInvite makes the user a member of the room.
func (h *Handler) AcceptInvite(c *gin.Context) {
	r, err := h.room.Accept(auth.UserID(c), c.Param("token"))
	answer(c, http.StatusOK, r, err)
}

// --- Documents ---

type documentRequest struct {
	Title string `json:"title" binding:"required,max=200"`
}

// ListDocuments returns all documents in a room.
func (h *Handler) ListDocuments(c *gin.Context) {
	docs, err := h.room.Documents(auth.UserID(c), c.Param("id"))
	answer(c, http.StatusOK, docs, err)
}

// CreateDocument creates a new document.
func (h *Handler) CreateDocument(c *gin.Context) {
	var req documentRequest
	if bind(c, &req) {
		doc, err := h.room.CreateDocument(auth.UserID(c), c.Param("id"), req.Title)
		answer(c, http.StatusCreated, doc, err)
	}
}

// RenameDocument changes the title of a document.
func (h *Handler) RenameDocument(c *gin.Context) {
	var req documentRequest
	if bind(c, &req) {
		doc, err := h.room.RenameDocument(auth.UserID(c), c.Param("id"), req.Title)
		answer(c, http.StatusOK, doc, err)
	}
}

// DeleteDocument removes a document.
func (h *Handler) DeleteDocument(c *gin.Context) {
	err := h.room.DeleteDocument(auth.UserID(c), c.Param("id"))
	if err == nil {
		h.hub.Disconnect("", c.Param("id"), "")
	}
	answer(c, http.StatusOK, gin.H{"message": "document deleted"}, err)
}

// ListVersions returns the saved versions of a document.
func (h *Handler) ListVersions(c *gin.Context) {
	versions, err := h.room.Versions(auth.UserID(c), c.Param("id"))
	answer(c, http.StatusOK, versions, err)
}

// CreateVersion saves a version of a document.
func (h *Handler) CreateVersion(c *gin.Context) {
	var req struct {
		Content *string `json:"content" binding:"required"`
	}
	if bind(c, &req) {
		v, err := h.room.CreateVersion(auth.UserID(c), c.Param("id"), *req.Content)
		answer(c, http.StatusCreated, v, err)
	}
}
