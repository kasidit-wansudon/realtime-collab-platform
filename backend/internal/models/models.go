// Package models holds the types that the API sends to the browser.
package models

import "time"

// Roles of a room member, from most to least rights.
const (
	RoleOwner  = "owner"
	RoleEditor = "editor"
	RoleViewer = "viewer"
)

// CanEdit reports whether a role may change documents.
func CanEdit(role string) bool {
	return role == RoleOwner || role == RoleEditor
}

// User represents a platform user.
type User struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	// RecoveryCodeAt is when the recovery code was made. Accounts from before there were
	// recovery codes have none.
	RecoveryCodeAt *time.Time `json:"recovery_code_at"`
}

// Room represents a collaborative workspace. Role and IsMember are those of the user
// who asks; visitors of a public room are viewers without being members.
type Room struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	OwnerID     string    `json:"owner_id"`
	IsPublic    bool      `json:"is_public"`
	Role        string    `json:"role"`
	IsMember    bool      `json:"is_member"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// RoomMember represents a user's membership in a room.
type RoomMember struct {
	UserID   string    `json:"user_id"`
	Name     string    `json:"name"`
	Email    string    `json:"email"`
	Role     string    `json:"role"`
	JoinedAt time.Time `json:"joined_at"`
}

// Invite lets everyone who has the token join a room until it expires.
type Invite struct {
	Token     string    `json:"token"`
	RoomID    string    `json:"room_id"`
	Role      string    `json:"role"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Document represents a collaborative document within a room. Its text is not part
// of it; the browser gets that through the WebSocket.
type Document struct {
	ID        string    `json:"id"`
	RoomID    string    `json:"room_id"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
}

// DocumentVersion is a saved copy of the text of a document.
type DocumentVersion struct {
	ID         string    `json:"id"`
	DocumentID string    `json:"document_id"`
	Version    int64     `json:"version"`
	Content    string    `json:"content"`
	AuthorName string    `json:"author_name"`
	CreatedAt  time.Time `json:"created_at"`
}
