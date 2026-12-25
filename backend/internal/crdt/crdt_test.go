package crdt

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/store"
)

func TestCompact(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	defer db.Close()
	_, err = db.Exec(`
		INSERT INTO users VALUES ('u', 'u@example.com', 'u', '', '2026-01-01');
		INSERT INTO rooms VALUES ('r', 'r', '', 'u', 0, '2026-01-01', '2026-01-01');
		INSERT INTO documents VALUES ('a', 'r', 'a', '2026-01-01'), ('b', 'r', 'b', '2026-01-01');`)
	require.NoError(t, err)
	l := NewLog(db)

	add := func(doc, data string) int64 {
		seq, err := l.Append(doc, []byte(data))
		require.NoError(t, err)
		return seq
	}
	text := func(doc string) (s string) {
		updates, _, err := l.Load(doc)
		require.NoError(t, err)
		for _, u := range updates {
			s += string(u) + " "
		}
		return s
	}

	add("a", "1")
	add("b", "other")
	second := add("a", "2")
	add("a", "3")

	require.NoError(t, l.Compact("a", second, []byte("12")))
	assert.Equal(t, "12 3 ", text("a"), "updates after the number stay")
	assert.Equal(t, "other ", text("b"))

	// Numbers that do not belong to the document must not delete anything.
	require.NoError(t, l.Compact("b", second, []byte("x")))
	require.NoError(t, l.Compact("a", 1<<40, []byte("x")))
	assert.Equal(t, "12 3 ", text("a"))
	assert.Equal(t, "other ", text("b"))

	_, err = l.Append("deleted", []byte("x"))
	assert.Error(t, err, "updates of unknown documents are refused")
}
