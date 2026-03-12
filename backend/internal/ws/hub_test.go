package ws

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewHub(t *testing.T) {
	hub := NewHub(nil)
	assert.NotNil(t, hub)
	assert.NotNil(t, hub.rooms)
	assert.NotNil(t, hub.register)
	assert.NotNil(t, hub.unregister)
	assert.NotNil(t, hub.broadcast)
}

func TestGetRoomClients_EmptyRoom(t *testing.T) {
	hub := NewHub(nil)
	count := hub.GetRoomClients("nonexistent-room")
	assert.Equal(t, 0, count)
}

func TestGetPresence_EmptyRoom(t *testing.T) {
	hub := NewHub(nil)
	presence := hub.GetPresence("nonexistent-room")
	assert.Empty(t, presence)
}

func TestHub_RegisterAndUnregister(t *testing.T) {
	hub := NewHub(nil)
	go hub.Run()
	defer hub.Shutdown()

	client := &Client{
		hub:    hub,
		send:   make(chan []byte, 256),
		roomID: "test-room",
		userID: "user-1",
		name:   "Test User",
	}

	hub.register <- client

	// Give goroutine time to process
	// Check room clients count
	// Note: In real tests we'd use synchronization primitives
	// This is a basic smoke test
	hub.unregister <- client
}

func TestHub_Broadcast(t *testing.T) {
	hub := NewHub(nil)

	// Manually add clients to test broadcast logic
	hub.mu.Lock()
	hub.rooms["test-room"] = make(map[*Client]bool)

	client1 := &Client{
		hub:    hub,
		send:   make(chan []byte, 256),
		roomID: "test-room",
		userID: "user-1",
		name:   "User 1",
	}
	client2 := &Client{
		hub:    hub,
		send:   make(chan []byte, 256),
		roomID: "test-room",
		userID: "user-2",
		name:   "User 2",
	}

	hub.rooms["test-room"][client1] = true
	hub.rooms["test-room"][client2] = true
	hub.mu.Unlock()

	assert.Equal(t, 2, hub.GetRoomClients("test-room"))

	presence := hub.GetPresence("test-room")
	assert.Len(t, presence, 2)
}
