package room

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateRoom(t *testing.T) {
	svc := NewService()
	ownerID := uuid.New()

	r, err := svc.CreateRoom("Test Room", "A test room", ownerID, false)
	require.NoError(t, err)
	assert.Equal(t, "Test Room", r.Name)
	assert.Equal(t, "A test room", r.Description)
	assert.Equal(t, ownerID, r.OwnerID)
	assert.False(t, r.IsPublic)
	assert.NotEqual(t, uuid.Nil, r.ID)
}

func TestGetRoom(t *testing.T) {
	svc := NewService()
	ownerID := uuid.New()

	created, err := svc.CreateRoom("Test Room", "", ownerID, false)
	require.NoError(t, err)

	fetched, err := svc.GetRoom(created.ID)
	require.NoError(t, err)
	assert.Equal(t, created.ID, fetched.ID)
	assert.Equal(t, "Test Room", fetched.Name)
}

func TestGetRoom_NotFound(t *testing.T) {
	svc := NewService()

	_, err := svc.GetRoom(uuid.New())
	assert.Error(t, err)
}

func TestListRooms(t *testing.T) {
	svc := NewService()
	ownerID := uuid.New()
	otherID := uuid.New()

	_, err := svc.CreateRoom("Room 1", "", ownerID, false)
	require.NoError(t, err)
	_, err = svc.CreateRoom("Room 2", "", ownerID, false)
	require.NoError(t, err)
	_, err = svc.CreateRoom("Public Room", "", otherID, true)
	require.NoError(t, err)

	rooms, err := svc.ListRooms(ownerID)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(rooms), 3) // 2 owned + 1 public
}

func TestUpdateRoom(t *testing.T) {
	svc := NewService()
	ownerID := uuid.New()

	r, err := svc.CreateRoom("Original", "Desc", ownerID, false)
	require.NoError(t, err)

	updated, err := svc.UpdateRoom(r.ID, "Updated", "New Desc")
	require.NoError(t, err)
	assert.Equal(t, "Updated", updated.Name)
	assert.Equal(t, "New Desc", updated.Description)
}

func TestDeleteRoom(t *testing.T) {
	svc := NewService()
	ownerID := uuid.New()

	r, err := svc.CreateRoom("To Delete", "", ownerID, false)
	require.NoError(t, err)

	err = svc.DeleteRoom(r.ID)
	require.NoError(t, err)

	_, err = svc.GetRoom(r.ID)
	assert.Error(t, err)
}

func TestInviteUser(t *testing.T) {
	svc := NewService()
	ownerID := uuid.New()

	r, err := svc.CreateRoom("Test Room", "", ownerID, false)
	require.NoError(t, err)

	inv, err := svc.InviteUser(r.ID, "user@example.com", ownerID, "editor")
	require.NoError(t, err)
	assert.Equal(t, "user@example.com", inv.Email)
	assert.Equal(t, "editor", inv.Role)
	assert.NotEmpty(t, inv.Token)
}

func TestCreateAndListDocuments(t *testing.T) {
	svc := NewService()
	ownerID := uuid.New()

	r, err := svc.CreateRoom("Doc Room", "", ownerID, false)
	require.NoError(t, err)

	doc, err := svc.CreateDocument(r.ID, "My Document")
	require.NoError(t, err)
	assert.Equal(t, "My Document", doc.Title)
	assert.Equal(t, int64(1), doc.Version)

	docs, err := svc.ListDocuments(r.ID)
	require.NoError(t, err)
	assert.Len(t, docs, 1)
}

func TestCreateAndListVersions(t *testing.T) {
	svc := NewService()
	ownerID := uuid.New()

	r, err := svc.CreateRoom("Version Room", "", ownerID, false)
	require.NoError(t, err)

	doc, err := svc.CreateDocument(r.ID, "Versioned Doc")
	require.NoError(t, err)

	ver, err := svc.CreateVersion(doc.ID, []byte("content v1"), ownerID)
	require.NoError(t, err)
	assert.Equal(t, int64(1), ver.Version)

	ver2, err := svc.CreateVersion(doc.ID, []byte("content v2"), ownerID)
	require.NoError(t, err)
	assert.Equal(t, int64(2), ver2.Version)

	versions, err := svc.ListVersions(doc.ID)
	require.NoError(t, err)
	assert.Len(t, versions, 2)
}
