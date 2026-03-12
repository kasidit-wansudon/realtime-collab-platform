package room

import (
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/models"
)

// Service manages room operations.
// In production, this would be backed by PostgreSQL.
type Service struct {
	rooms       map[uuid.UUID]*models.Room
	members     map[uuid.UUID][]models.RoomMember
	invitations map[uuid.UUID][]models.Invitation
	documents   map[uuid.UUID][]models.Document
	versions    map[uuid.UUID][]models.DocumentVersion
	mu          sync.RWMutex
}

// NewService creates a new room service.
func NewService() *Service {
	return &Service{
		rooms:       make(map[uuid.UUID]*models.Room),
		members:     make(map[uuid.UUID][]models.RoomMember),
		invitations: make(map[uuid.UUID][]models.Invitation),
		documents:   make(map[uuid.UUID][]models.Document),
		versions:    make(map[uuid.UUID][]models.DocumentVersion),
	}
}

// CreateRoom creates a new collaborative room.
func (s *Service) CreateRoom(name, description string, ownerID uuid.UUID, isPublic bool) (*models.Room, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	room := &models.Room{
		ID:          uuid.New(),
		Name:        name,
		Description: description,
		OwnerID:     ownerID,
		IsPublic:    isPublic,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	s.rooms[room.ID] = room

	// Add owner as a member
	s.members[room.ID] = []models.RoomMember{
		{
			ID:       uuid.New(),
			RoomID:   room.ID,
			UserID:   ownerID,
			Role:     "owner",
			JoinedAt: time.Now(),
		},
	}

	return room, nil
}

// GetRoom returns a room by ID.
func (s *Service) GetRoom(id uuid.UUID) (*models.Room, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	room, ok := s.rooms[id]
	if !ok {
		return nil, fmt.Errorf("room not found")
	}
	return room, nil
}

// ListRooms returns all rooms a user has access to.
func (s *Service) ListRooms(userID uuid.UUID) ([]*models.Room, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var result []*models.Room
	for roomID, members := range s.members {
		for _, m := range members {
			if m.UserID == userID {
				if room, ok := s.rooms[roomID]; ok {
					result = append(result, room)
				}
				break
			}
		}
	}

	// Also include public rooms
	for _, room := range s.rooms {
		if room.IsPublic {
			found := false
			for _, r := range result {
				if r.ID == room.ID {
					found = true
					break
				}
			}
			if !found {
				result = append(result, room)
			}
		}
	}

	return result, nil
}

// UpdateRoom updates room details.
func (s *Service) UpdateRoom(id uuid.UUID, name, description string) (*models.Room, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	room, ok := s.rooms[id]
	if !ok {
		return nil, fmt.Errorf("room not found")
	}

	if name != "" {
		room.Name = name
	}
	if description != "" {
		room.Description = description
	}
	room.UpdatedAt = time.Now()

	return room, nil
}

// DeleteRoom removes a room.
func (s *Service) DeleteRoom(id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.rooms[id]; !ok {
		return fmt.Errorf("room not found")
	}

	delete(s.rooms, id)
	delete(s.members, id)
	delete(s.invitations, id)
	delete(s.documents, id)
	return nil
}

// GetMembers returns all members of a room.
func (s *Service) GetMembers(roomID uuid.UUID) ([]models.RoomMember, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	members, ok := s.members[roomID]
	if !ok {
		return nil, fmt.Errorf("room not found")
	}
	return members, nil
}

// InviteUser creates an invitation for a room.
func (s *Service) InviteUser(roomID uuid.UUID, email string, inviterID uuid.UUID, role string) (*models.Invitation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.rooms[roomID]; !ok {
		return nil, fmt.Errorf("room not found")
	}

	inv := models.Invitation{
		ID:        uuid.New(),
		RoomID:    roomID,
		Email:     email,
		InviterID: inviterID,
		Role:      role,
		Token:     uuid.New().String(),
		ExpiresAt: time.Now().Add(7 * 24 * time.Hour),
		CreatedAt: time.Now(),
	}

	s.invitations[roomID] = append(s.invitations[roomID], inv)
	return &inv, nil
}

// CreateDocument creates a new document in a room.
func (s *Service) CreateDocument(roomID uuid.UUID, title string) (*models.Document, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.rooms[roomID]; !ok {
		return nil, fmt.Errorf("room not found")
	}

	doc := models.Document{
		ID:        uuid.New(),
		RoomID:    roomID,
		Title:     title,
		Content:   []byte{},
		Version:   1,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	s.documents[roomID] = append(s.documents[roomID], doc)
	return &doc, nil
}

// ListDocuments returns all documents in a room.
func (s *Service) ListDocuments(roomID uuid.UUID) ([]models.Document, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	docs, ok := s.documents[roomID]
	if !ok {
		return []models.Document{}, nil
	}
	return docs, nil
}

// CreateVersion saves a document version snapshot.
func (s *Service) CreateVersion(docID uuid.UUID, content []byte, userID uuid.UUID) (*models.DocumentVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	ver := models.DocumentVersion{
		ID:         uuid.New(),
		DocumentID: docID,
		Content:    content,
		Version:    int64(len(s.versions[docID]) + 1),
		CreatedBy:  userID,
		CreatedAt:  time.Now(),
	}

	s.versions[docID] = append(s.versions[docID], ver)
	return &ver, nil
}

// ListVersions returns all versions of a document.
func (s *Service) ListVersions(docID uuid.UUID) ([]models.DocumentVersion, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	versions := s.versions[docID]
	if versions == nil {
		return []models.DocumentVersion{}, nil
	}
	return versions, nil
}
