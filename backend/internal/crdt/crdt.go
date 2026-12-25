// Package crdt stores the Yjs updates of documents.
//
// The server never looks inside an update. Yjs updates can be applied in any
// order and more than once with the same result, so a document is simply the list
// of its updates; the browsers do the merging.
package crdt

import (
	"database/sql"
)

// Log is the persistent list of updates of all documents.
type Log struct {
	db *sql.DB
}

// NewLog creates a Log on an open database.
func NewLog(db *sql.DB) *Log {
	return &Log{db: db}
}

// Append stores an update and returns its number.
func (l *Log) Append(docID string, update []byte) (int64, error) {
	res, err := l.db.Exec(`INSERT INTO updates (document_id, data) VALUES (?, ?)`, docID, update)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Load returns all updates of a document and the number of the last one.
func (l *Log) Load(docID string) (updates [][]byte, last int64, err error) {
	rows, err := l.db.Query(`SELECT seq, data FROM updates WHERE document_id = ? ORDER BY seq`, docID)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&last, &data); err != nil {
			return nil, 0, err
		}
		updates = append(updates, data)
	}
	return updates, last, rows.Err()
}

// Compact replaces all updates up to and including number upTo by one update that
// contains them. It does nothing if upTo is not an update of the document, for
// example because another browser compacted it already.
func (l *Log) Compact(docID string, upTo int64, state []byte) error {
	tx, err := l.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.Exec(`UPDATE updates SET data = ? WHERE document_id = ? AND seq = ?`, state, docID, upTo)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM updates WHERE document_id = ? AND seq < ?`, docID, upTo); err != nil {
		return err
	}
	return tx.Commit()
}
