package models

import (
	"time"

	"github.com/google/uuid"
)

// User represents a platform user.
type User struct {
	ID        uuid.UUID `json:"id" db:"id"`
	Email     string    `json:"email" db:"email"`
	Name      string    `json:"name" db:"name"`
	AvatarURL string    `json:"avatar_url" db:"avatar_url"`
	Provider  string    `json:"provider" db:"provider"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
	UpdatedAt time.Time `json:"updated_at" db:"updated_at"`
}

// Room represents a collaborative workspace.
type Room struct {
	ID          uuid.UUID `json:"id" db:"id"`
	Name        string    `json:"name" db:"name"`
	Description string    `json:"description" db:"description"`
	OwnerID     uuid.UUID `json:"owner_id" db:"owner_id"`
	IsPublic    bool      `json:"is_public" db:"is_public"`
	CreatedAt   time.Time `json:"created_at" db:"created_at"`
	UpdatedAt   time.Time `json:"updated_at" db:"updated_at"`
}

// RoomMember represents a user's membership in a room.
type RoomMember struct {
	ID       uuid.UUID `json:"id" db:"id"`
	RoomID   uuid.UUID `json:"room_id" db:"room_id"`
	UserID   uuid.UUID `json:"user_id" db:"user_id"`
	Role     string    `json:"role" db:"role"` // "owner", "editor", "viewer"
	JoinedAt time.Time `json:"joined_at" db:"joined_at"`
}

// Invitation represents a room invitation.
type Invitation struct {
	ID        uuid.UUID `json:"id" db:"id"`
	RoomID    uuid.UUID `json:"room_id" db:"room_id"`
	Email     string    `json:"email" db:"email"`
	InviterID uuid.UUID `json:"inviter_id" db:"inviter_id"`
	Role      string    `json:"role" db:"role"`
	Token     string    `json:"token" db:"token"`
	ExpiresAt time.Time `json:"expires_at" db:"expires_at"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}

// Document represents a collaborative document within a room.
type Document struct {
	ID        uuid.UUID `json:"id" db:"id"`
	RoomID    uuid.UUID `json:"room_id" db:"room_id"`
	Title     string    `json:"title" db:"title"`
	Content   []byte    `json:"content" db:"content"` // Yjs encoded state
	Version   int64     `json:"version" db:"version"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
	UpdatedAt time.Time `json:"updated_at" db:"updated_at"`
}

// DocumentVersion stores a snapshot for version history.
type DocumentVersion struct {
	ID         uuid.UUID `json:"id" db:"id"`
	DocumentID uuid.UUID `json:"document_id" db:"document_id"`
	Content    []byte    `json:"content" db:"content"`
	Version    int64     `json:"version" db:"version"`
	CreatedBy  uuid.UUID `json:"created_by" db:"created_by"`
	CreatedAt  time.Time `json:"created_at" db:"created_at"`
}

// FileAttachment represents an uploaded file.
type FileAttachment struct {
	ID        uuid.UUID `json:"id" db:"id"`
	RoomID    uuid.UUID `json:"room_id" db:"room_id"`
	Name      string    `json:"name" db:"name"`
	Size      int64     `json:"size" db:"size"`
	MimeType  string    `json:"mime_type" db:"mime_type"`
	StorePath string    `json:"store_path" db:"store_path"`
	UploadBy  uuid.UUID `json:"upload_by" db:"upload_by"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}

// PresenceInfo tracks user presence in a room.
type PresenceInfo struct {
	UserID   uuid.UUID      `json:"user_id"`
	RoomID   uuid.UUID      `json:"room_id"`
	Name     string         `json:"name"`
	Avatar   string         `json:"avatar"`
	Cursor   *CursorPos     `json:"cursor,omitempty"`
	Color    string         `json:"color"`
	LastSeen time.Time      `json:"last_seen"`
}

// CursorPos represents a cursor position in the editor.
type CursorPos struct {
	Line   int `json:"line"`
	Column int `json:"column"`
}

// WSMessage is the generic WebSocket message envelope.
type WSMessage struct {
	Type    string      `json:"type"`
	RoomID  string      `json:"room_id,omitempty"`
	Payload interface{} `json:"payload,omitempty"`
}
