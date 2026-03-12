package ws

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/gorilla/websocket"
	"github.com/rs/zerolog/log"

	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/models"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (pongWait * 9) / 10
	maxMessageSize = 1 << 20 // 1 MB
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true // Configure in production
	},
}

// Client represents a single WebSocket connection.
type Client struct {
	hub    *Hub
	conn   *websocket.Conn
	send   chan []byte
	roomID string
	userID string
	name   string
}

// Hub manages all WebSocket connections and room subscriptions.
type Hub struct {
	rooms      map[string]map[*Client]bool
	register   chan *Client
	unregister chan *Client
	broadcast  chan *RoomMessage
	rdb        *redis.Client
	mu         sync.RWMutex
	done       chan struct{}
}

// RoomMessage is a message targeted to a specific room.
type RoomMessage struct {
	RoomID  string
	Data    []byte
	Sender  *Client
}

// NewHub creates a new Hub instance.
func NewHub(rdb *redis.Client) *Hub {
	return &Hub{
		rooms:      make(map[string]map[*Client]bool),
		register:   make(chan *Client),
		unregister: make(chan *Client),
		broadcast:  make(chan *RoomMessage, 256),
		rdb:        rdb,
		done:       make(chan struct{}),
	}
}

// Run starts the hub's main event loop.
func (h *Hub) Run() {
	// Subscribe to Redis pub/sub for cross-instance messaging
	if h.rdb != nil {
		go h.subscribeRedis()
	}

	for {
		select {
		case client := <-h.register:
			h.mu.Lock()
			if _, ok := h.rooms[client.roomID]; !ok {
				h.rooms[client.roomID] = make(map[*Client]bool)
			}
			h.rooms[client.roomID][client] = true
			h.mu.Unlock()

			log.Info().
				Str("room", client.roomID).
				Str("user", client.userID).
				Msg("Client joined room")

			// Broadcast presence update
			h.broadcastPresence(client.roomID)

		case client := <-h.unregister:
			h.mu.Lock()
			if clients, ok := h.rooms[client.roomID]; ok {
				if _, exists := clients[client]; exists {
					delete(clients, client)
					close(client.send)
					if len(clients) == 0 {
						delete(h.rooms, client.roomID)
					}
				}
			}
			h.mu.Unlock()

			log.Info().
				Str("room", client.roomID).
				Str("user", client.userID).
				Msg("Client left room")

			h.broadcastPresence(client.roomID)

		case msg := <-h.broadcast:
			h.mu.RLock()
			if clients, ok := h.rooms[msg.RoomID]; ok {
				for client := range clients {
					if client != msg.Sender {
						select {
						case client.send <- msg.Data:
						default:
							close(client.send)
							delete(clients, client)
						}
					}
				}
			}
			h.mu.RUnlock()

			// Publish to Redis for cross-instance broadcast
			if h.rdb != nil {
				h.rdb.Publish(context.Background(), "room:"+msg.RoomID, msg.Data)
			}

		case <-h.done:
			return
		}
	}
}

// Shutdown gracefully stops the hub.
func (h *Hub) Shutdown() {
	close(h.done)
	h.mu.Lock()
	defer h.mu.Unlock()
	for roomID, clients := range h.rooms {
		for client := range clients {
			close(client.send)
		}
		delete(h.rooms, roomID)
	}
}

// HandleWebSocket upgrades an HTTP connection to WebSocket.
func (h *Hub) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Error().Err(err).Msg("WebSocket upgrade failed")
		return
	}

	roomID := r.URL.Query().Get("room")
	userID := r.URL.Query().Get("user")
	name := r.URL.Query().Get("name")

	if roomID == "" || userID == "" {
		conn.WriteMessage(websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseNormalClosure, "room and user required"))
		conn.Close()
		return
	}

	client := &Client{
		hub:    h,
		conn:   conn,
		send:   make(chan []byte, 256),
		roomID: roomID,
		userID: userID,
		name:   name,
	}

	h.register <- client

	go client.writePump()
	go client.readPump()
}

// GetRoomClients returns the number of clients in a room.
func (h *Hub) GetRoomClients(roomID string) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.rooms[roomID])
}

// GetPresence returns presence info for all users in a room.
func (h *Hub) GetPresence(roomID string) []models.PresenceInfo {
	h.mu.RLock()
	defer h.mu.RUnlock()

	var presence []models.PresenceInfo
	if clients, ok := h.rooms[roomID]; ok {
		for client := range clients {
			presence = append(presence, models.PresenceInfo{
				Name:     client.name,
				LastSeen: time.Now(),
			})
		}
	}
	return presence
}

func (h *Hub) broadcastPresence(roomID string) {
	presence := h.GetPresence(roomID)
	msg := models.WSMessage{
		Type:    "presence",
		RoomID:  roomID,
		Payload: presence,
	}
	data, _ := json.Marshal(msg)
	h.mu.RLock()
	if clients, ok := h.rooms[roomID]; ok {
		for client := range clients {
			select {
			case client.send <- data:
			default:
			}
		}
	}
	h.mu.RUnlock()
}

func (h *Hub) subscribeRedis() {
	ctx := context.Background()
	pubsub := h.rdb.PSubscribe(ctx, "room:*")
	defer pubsub.Close()

	ch := pubsub.Channel()
	for msg := range ch {
		roomID := msg.Channel[5:] // strip "room:" prefix
		h.mu.RLock()
		if clients, ok := h.rooms[roomID]; ok {
			for client := range clients {
				select {
				case client.send <- []byte(msg.Payload):
				default:
				}
			}
		}
		h.mu.RUnlock()
	}
}

func (c *Client) readPump() {
	defer func() {
		c.hub.unregister <- c
		c.conn.Close()
	}()

	c.conn.SetReadLimit(maxMessageSize)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, message, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Error().Err(err).Str("user", c.userID).Msg("WebSocket read error")
			}
			break
		}

		c.hub.broadcast <- &RoomMessage{
			RoomID: c.roomID,
			Data:   message,
			Sender: c,
		}
	}
}

func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case message, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			w, err := c.conn.NextWriter(websocket.TextMessage)
			if err != nil {
				return
			}
			w.Write(message)

			// Batch pending messages
			n := len(c.send)
			for i := 0; i < n; i++ {
				w.Write([]byte{'\n'})
				w.Write(<-c.send)
			}

			if err := w.Close(); err != nil {
				return
			}

		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
