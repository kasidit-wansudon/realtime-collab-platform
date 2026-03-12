package crdt

import (
	"encoding/json"
	"sync"

	"github.com/rs/zerolog/log"
)

// SyncMessage represents a CRDT sync protocol message.
// This wraps the Yjs binary sync protocol for the Go backend.
type SyncMessage struct {
	Type    MessageType `json:"type"`
	DocID   string      `json:"doc_id"`
	Payload []byte      `json:"payload"`
}

// MessageType identifies the kind of sync message.
type MessageType int

const (
	// SyncStep1 is the initial state vector exchange.
	SyncStep1 MessageType = iota
	// SyncStep2 is the document diff response.
	SyncStep2
	// SyncUpdate is an incremental update.
	SyncUpdate
	// AwarenessUpdate carries presence/cursor info.
	AwarenessUpdate
)

// Document holds the CRDT state for a single collaborative document.
type Document struct {
	ID       string
	State    []byte // Yjs encoded state vector
	Updates  [][]byte
	mu       sync.RWMutex
}

// Engine manages CRDT document synchronization.
type Engine struct {
	documents map[string]*Document
	mu        sync.RWMutex
}

// NewEngine creates a new CRDT sync engine.
func NewEngine() *Engine {
	return &Engine{
		documents: make(map[string]*Document),
	}
}

// GetOrCreateDocument returns an existing document or creates a new one.
func (e *Engine) GetOrCreateDocument(docID string) *Document {
	e.mu.Lock()
	defer e.mu.Unlock()

	if doc, ok := e.documents[docID]; ok {
		return doc
	}

	doc := &Document{
		ID:      docID,
		State:   make([]byte, 0),
		Updates: make([][]byte, 0),
	}
	e.documents[docID] = doc
	return doc
}

// ApplyUpdate applies a Yjs update to a document.
func (e *Engine) ApplyUpdate(docID string, update []byte) error {
	doc := e.GetOrCreateDocument(docID)

	doc.mu.Lock()
	defer doc.mu.Unlock()

	doc.Updates = append(doc.Updates, update)

	log.Debug().
		Str("doc_id", docID).
		Int("update_size", len(update)).
		Int("total_updates", len(doc.Updates)).
		Msg("Applied CRDT update")

	return nil
}

// GetState returns the current accumulated state for a document.
func (e *Engine) GetState(docID string) ([]byte, error) {
	doc := e.GetOrCreateDocument(docID)

	doc.mu.RLock()
	defer doc.mu.RUnlock()

	return doc.State, nil
}

// GetUpdates returns all updates for a document since a given index.
func (e *Engine) GetUpdates(docID string, since int) ([][]byte, error) {
	doc := e.GetOrCreateDocument(docID)

	doc.mu.RLock()
	defer doc.mu.RUnlock()

	if since >= len(doc.Updates) {
		return nil, nil
	}

	return doc.Updates[since:], nil
}

// HandleSyncMessage processes an incoming sync message and returns a response.
func (e *Engine) HandleSyncMessage(msg *SyncMessage) (*SyncMessage, error) {
	switch msg.Type {
	case SyncStep1:
		// Client sends state vector, we respond with diff
		state, _ := e.GetState(msg.DocID)
		return &SyncMessage{
			Type:    SyncStep2,
			DocID:   msg.DocID,
			Payload: state,
		}, nil

	case SyncStep2:
		// Apply the diff from the client
		if err := e.ApplyUpdate(msg.DocID, msg.Payload); err != nil {
			return nil, err
		}
		return nil, nil

	case SyncUpdate:
		// Apply incremental update
		if err := e.ApplyUpdate(msg.DocID, msg.Payload); err != nil {
			return nil, err
		}
		return nil, nil

	default:
		return nil, nil
	}
}

// EncodeSyncMessage serializes a sync message to JSON.
func EncodeSyncMessage(msg *SyncMessage) ([]byte, error) {
	return json.Marshal(msg)
}

// DecodeSyncMessage deserializes a JSON sync message.
func DecodeSyncMessage(data []byte) (*SyncMessage, error) {
	var msg SyncMessage
	if err := json.Unmarshal(data, &msg); err != nil {
		return nil, err
	}
	return &msg, nil
}
