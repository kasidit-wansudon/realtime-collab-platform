// Package api is the HTTP interface of the server.
package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"

	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/auth"
	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/models"
	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/room"
	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/ws"
)

const maxBody = 4 << 20

// Handler holds all HTTP handler dependencies.
type Handler struct {
	auth *auth.Service
	room *room.Service
	hub  *ws.Hub
}

// NewHandler creates a new API handler.
func NewHandler(authSvc *auth.Service, roomSvc *room.Service, hub *ws.Hub) *Handler {
	return &Handler{auth: authSvc, room: roomSvc, hub: hub}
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
	case errors.Is(err, room.ErrForbidden):
		status = http.StatusForbidden
	case errors.Is(err, auth.ErrEmailTaken):
		status = http.StatusConflict
	case errors.Is(err, auth.ErrBadCredentials), errors.Is(err, auth.ErrInvalidToken):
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

// bind reads the JSON body and answers with 400 if it is not valid.
func bind(c *gin.Context, req any) bool {
	if err := c.ShouldBindJSON(req); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid request: " + err.Error()})
		return false
	}
	return true
}

// --- Accounts ---

type session struct {
	*auth.Tokens
	User *models.User `json:"user"`
}

func (h *Handler) startSession(c *gin.Context, status int, user *models.User, err error) {
	if err != nil {
		fail(c, err)
		return
	}
	tokens, err := h.auth.IssueTokens(user.ID)
	answer(c, status, session{tokens, user}, err)
}

// Register creates a new user account.
func (h *Handler) Register(c *gin.Context) {
	var req struct {
		Email string `json:"email" binding:"required,email,max=200"`
		// bcrypt reads 72 bytes at most
		Password string `json:"password" binding:"required,min=8"`
		Name     string `json:"name" binding:"required,max=100"`
	}
	if !bind(c, &req) {
		return
	}
	if len(req.Password) > 72 || strings.TrimSpace(req.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "the name must not be empty and the password not longer than 72 bytes"})
		return
	}
	user, err := h.auth.Register(req.Email, req.Password, req.Name)
	h.startSession(c, http.StatusCreated, user, err)
}

// Login authenticates a user and returns tokens.
func (h *Handler) Login(c *gin.Context) {
	var req struct {
		Email    string `json:"email" binding:"required"`
		Password string `json:"password" binding:"required"`
	}
	if bind(c, &req) {
		user, err := h.auth.Login(req.Email, req.Password)
		h.startSession(c, http.StatusOK, user, err)
	}
}

// RefreshToken issues new tokens for a refresh token.
func (h *Handler) RefreshToken(c *gin.Context) {
	var req struct {
		RefreshToken string `json:"refresh_token" binding:"required"`
	}
	if !bind(c, &req) {
		return
	}
	userID, err := h.auth.ValidateRefresh(req.RefreshToken)
	if err != nil {
		fail(c, err)
		return
	}
	user, err := h.auth.User(userID)
	h.startSession(c, http.StatusOK, user, err)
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
