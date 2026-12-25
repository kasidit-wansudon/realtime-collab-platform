// Package room manages rooms, their members and documents, and decides who may do
// what.
package room

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/models"
)

const inviteLifetime = 7 * 24 * time.Hour

var (
	// ErrNotFound is also returned when the thing exists but the user may not see it.
	ErrNotFound = errors.New("not found")
	// ErrForbidden is returned when the user may see something but not change it.
	ErrForbidden = errors.New("you do not have the right to do this")
)

// Service manages room operations. Every method takes the acting user and checks
// that user's rights.
type Service struct {
	db *sql.DB
}

// NewService creates a new room service.
func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

// roomColumns reads a room together with the role of the user given as the first
// parameter. Users who are not members read public rooms as viewers.
const roomColumns = `SELECT r.id, r.name, r.description, r.owner_id, r.is_public,
	COALESCE(m.role, 'viewer'), m.user_id IS NOT NULL, r.created_at, r.updated_at
	FROM rooms r LEFT JOIN members m ON m.room_id = r.id AND m.user_id = ?
	WHERE (m.user_id IS NOT NULL OR r.is_public)`

func scanRoom(row interface{ Scan(...any) error }) (*models.Room, error) {
	r := &models.Room{}
	err := row.Scan(&r.ID, &r.Name, &r.Description, &r.OwnerID, &r.IsPublic, &r.Role, &r.IsMember, &r.CreatedAt, &r.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return r, err
}

// Get returns a room that the user may see.
func (s *Service) Get(userID, roomID string) (*models.Room, error) {
	return scanRoom(s.db.QueryRow(roomColumns+` AND r.id = ?`, userID, roomID))
}

// List returns the user's rooms and all public rooms, the user's own first.
func (s *Service) List(userID string) ([]*models.Room, error) {
	rows, err := s.db.Query(roomColumns+` ORDER BY m.user_id IS NULL, r.created_at`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rooms := []*models.Room{}
	for rows.Next() {
		r, err := scanRoom(rows)
		if err != nil {
			return nil, err
		}
		rooms = append(rooms, r)
	}
	return rooms, rows.Err()
}

// Create creates a room with one empty document. The user becomes its owner.
func (s *Service) Create(userID, name, description string, isPublic bool) (*models.Room, error) {
	now := time.Now().UTC()
	r := &models.Room{
		ID: uuid.NewString(), Name: name, Description: description, OwnerID: userID,
		IsPublic: isPublic, Role: models.RoleOwner, IsMember: true, CreatedAt: now, UpdatedAt: now,
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`INSERT INTO rooms (id, name, description, owner_id, is_public, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, r.ID, name, description, userID, isPublic, now, now); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`INSERT INTO members (room_id, user_id, role, joined_at) VALUES (?, ?, ?, ?)`,
		r.ID, userID, models.RoleOwner, now); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`INSERT INTO documents (id, room_id, title, created_at) VALUES (?, ?, ?, ?)`,
		uuid.NewString(), r.ID, "Untitled", now); err != nil {
		return nil, err
	}
	return r, tx.Commit()
}

// require returns the room if the user has one of the roles in it.
func (s *Service) require(userID, roomID string, allowed func(role string) bool) (*models.Room, error) {
	r, err := s.Get(userID, roomID)
	if err != nil {
		return nil, err
	}
	if !allowed(r.Role) {
		return nil, ErrForbidden
	}
	return r, nil
}

func isOwner(role string) bool { return role == models.RoleOwner }

// Update changes a room. Only its owner may do that.
func (s *Service) Update(userID, roomID, name, description string, isPublic bool) (*models.Room, error) {
	r, err := s.require(userID, roomID, isOwner)
	if err != nil {
		return nil, err
	}
	r.Name, r.Description, r.IsPublic, r.UpdatedAt = name, description, isPublic, time.Now().UTC()
	_, err = s.db.Exec(`UPDATE rooms SET name = ?, description = ?, is_public = ?, updated_at = ? WHERE id = ?`,
		r.Name, r.Description, r.IsPublic, r.UpdatedAt, roomID)
	return r, err
}

// Delete removes a room with everything in it. Only its owner may do that.
func (s *Service) Delete(userID, roomID string) error {
	if _, err := s.require(userID, roomID, isOwner); err != nil {
		return err
	}
	_, err := s.db.Exec(`DELETE FROM rooms WHERE id = ?`, roomID)
	return err
}

// Members returns the members of a room. Visitors of a public room do not see them.
func (s *Service) Members(userID, roomID string) ([]models.RoomMember, error) {
	rows, err := s.db.Query(`SELECT u.id, u.name, u.email, m.role, m.joined_at
		FROM members m JOIN users u ON u.id = m.user_id
		WHERE m.room_id = ? AND EXISTS (SELECT 1 FROM members WHERE room_id = m.room_id AND user_id = ?)
		ORDER BY m.joined_at`, roomID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var members []models.RoomMember
	for rows.Next() {
		var m models.RoomMember
		if err := rows.Scan(&m.UserID, &m.Name, &m.Email, &m.Role, &m.JoinedAt); err != nil {
			return nil, err
		}
		members = append(members, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if members == nil {
		return nil, ErrNotFound
	}
	return members, nil
}

// RemoveMember takes a member out of a room. The owner may remove others, everyone
// else may leave. Removing somebody also ends the invite links of the room, because the
// removed member knows one of them.
func (s *Service) RemoveMember(userID, roomID, memberID string) error {
	r, err := s.Get(userID, roomID)
	if err != nil {
		return err
	}
	if memberID == r.OwnerID || (userID != memberID && r.Role != models.RoleOwner) {
		return ErrForbidden
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.Exec(`DELETE FROM members WHERE room_id = ? AND user_id = ?`, roomID, memberID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	if userID != memberID {
		if _, err := tx.Exec(`DELETE FROM invites WHERE room_id = ?`, roomID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Invite creates a link token for new editors or viewers. Only the owner may do that.
func (s *Service) Invite(userID, roomID, role string) (*models.Invite, error) {
	if _, err := s.require(userID, roomID, isOwner); err != nil {
		return nil, err
	}
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	inv := &models.Invite{
		Token: base64.RawURLEncoding.EncodeToString(raw), RoomID: roomID, Role: role,
		ExpiresAt: time.Now().UTC().Add(inviteLifetime),
	}
	_, err := s.db.Exec(`INSERT INTO invites (token, room_id, role, expires_at) VALUES (?, ?, ?, ?)`,
		inv.Token, inv.RoomID, inv.Role, inv.ExpiresAt)
	return inv, err
}

// Accept makes the user a member of the room that a token belongs to. A viewer can
// become an editor this way; nobody loses rights.
func (s *Service) Accept(userID, token string) (*models.Room, error) {
	inv := models.Invite{}
	err := s.db.QueryRow(`SELECT room_id, role, expires_at FROM invites WHERE token = ?`, token).
		Scan(&inv.RoomID, &inv.Role, &inv.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && time.Now().After(inv.ExpiresAt)) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if _, err := s.db.Exec(`INSERT INTO members (room_id, user_id, role, joined_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (room_id, user_id) DO UPDATE SET role = excluded.role
		WHERE members.role = 'viewer'`, inv.RoomID, userID, inv.Role, time.Now().UTC()); err != nil {
		return nil, err
	}
	return s.Get(userID, inv.RoomID)
}

// Documents returns the documents of a room.
func (s *Service) Documents(userID, roomID string) ([]models.Document, error) {
	if _, err := s.Get(userID, roomID); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(`SELECT id, room_id, title, created_at FROM documents WHERE room_id = ? ORDER BY created_at`, roomID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	docs := []models.Document{}
	for rows.Next() {
		var d models.Document
		if err := rows.Scan(&d.ID, &d.RoomID, &d.Title, &d.CreatedAt); err != nil {
			return nil, err
		}
		docs = append(docs, d)
	}
	return docs, rows.Err()
}

// Document returns a document that the user may see and the user's role in its room.
func (s *Service) Document(userID, docID string) (*models.Document, string, error) {
	d := &models.Document{}
	err := s.db.QueryRow(`SELECT id, room_id, title, created_at FROM documents WHERE id = ?`, docID).
		Scan(&d.ID, &d.RoomID, &d.Title, &d.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", ErrNotFound
	}
	if err != nil {
		return nil, "", err
	}
	r, err := s.Get(userID, d.RoomID)
	if err != nil {
		return nil, "", err
	}
	return d, r.Role, nil
}

func (s *Service) editableDocument(userID, docID string) (*models.Document, error) {
	d, role, err := s.Document(userID, docID)
	if err != nil {
		return nil, err
	}
	if !models.CanEdit(role) {
		return nil, ErrForbidden
	}
	return d, nil
}

// CreateDocument creates an empty document.
func (s *Service) CreateDocument(userID, roomID, title string) (*models.Document, error) {
	if _, err := s.require(userID, roomID, models.CanEdit); err != nil {
		return nil, err
	}
	d := &models.Document{ID: uuid.NewString(), RoomID: roomID, Title: title, CreatedAt: time.Now().UTC()}
	_, err := s.db.Exec(`INSERT INTO documents (id, room_id, title, created_at) VALUES (?, ?, ?, ?)`,
		d.ID, d.RoomID, d.Title, d.CreatedAt)
	return d, err
}

// RenameDocument changes the title of a document.
func (s *Service) RenameDocument(userID, docID, title string) (*models.Document, error) {
	d, err := s.editableDocument(userID, docID)
	if err != nil {
		return nil, err
	}
	d.Title = title
	_, err = s.db.Exec(`UPDATE documents SET title = ? WHERE id = ?`, title, docID)
	return d, err
}

// DeleteDocument removes a document with its text and versions.
func (s *Service) DeleteDocument(userID, docID string) error {
	if _, err := s.editableDocument(userID, docID); err != nil {
		return err
	}
	_, err := s.db.Exec(`DELETE FROM documents WHERE id = ?`, docID)
	return err
}

const versionColumns = `SELECT v.id, v.document_id, v.version, v.content, u.name, v.created_at
	FROM versions v JOIN users u ON u.id = v.created_by`

// CreateVersion saves a copy of the text of a document.
func (s *Service) CreateVersion(userID, docID, content string) (*models.DocumentVersion, error) {
	if _, err := s.editableDocument(userID, docID); err != nil {
		return nil, err
	}
	id := uuid.NewString()
	if _, err := s.db.Exec(`INSERT INTO versions (id, document_id, version, content, created_by, created_at)
		SELECT ?, ?, COALESCE(MAX(version), 0) + 1, ?, ?, ? FROM versions WHERE document_id = ?`,
		id, docID, content, userID, time.Now().UTC(), docID); err != nil {
		return nil, err
	}
	v := &models.DocumentVersion{}
	err := s.db.QueryRow(versionColumns+` WHERE v.id = ?`, id).
		Scan(&v.ID, &v.DocumentID, &v.Version, &v.Content, &v.AuthorName, &v.CreatedAt)
	return v, err
}

// Versions returns the saved versions of a document, newest first.
func (s *Service) Versions(userID, docID string) ([]models.DocumentVersion, error) {
	if _, _, err := s.Document(userID, docID); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(versionColumns+` WHERE v.document_id = ? ORDER BY v.version DESC`, docID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	versions := []models.DocumentVersion{}
	for rows.Next() {
		var v models.DocumentVersion
		if err := rows.Scan(&v.ID, &v.DocumentID, &v.Version, &v.Content, &v.AuthorName, &v.CreatedAt); err != nil {
			return nil, err
		}
		versions = append(versions, v)
	}
	return versions, rows.Err()
}
