package repl

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHistoryPrevNextAndDraftPreservation(t *testing.T) {
	h := NewHistory("")
	h.Add("+ 1 2")
	h.Add("defn add [x y]\n    + x y\n    ")
	h.Add("defn add [x y]\n    + x y") // consecutive duplicate ignored
	h.Add("       ")                   // blank ignored

	assert.Equal(t, 2, h.Len())

	// Step back saving draft
	entry, ok := h.Prev("in-progress")
	require.True(t, ok)
	assert.Equal(t, "defn add [x y]\n    + x y", entry)

	entry, ok = h.Prev("ignored-mid-nav")
	require.True(t, ok)
	assert.Equal(t, "+ 1 2", entry)

	// At oldest entry
	_, ok = h.Prev("")
	assert.False(t, ok)

	// Step forward back to draft
	entry, ok = h.Next()
	require.True(t, ok)
	assert.Equal(t, "defn add [x y]\n    + x y", entry)

	entry, ok = h.Next()
	require.True(t, ok)
	assert.Equal(t, "in-progress", entry)

	// Past draft
	_, ok = h.Next()
	assert.False(t, ok)
}

func TestHistoryFilePersistenceRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lm_history")

	h1 := NewHistory(path)
	h1.Add("let x 10")
	h1.Add("impl Printable Int\n    defn show [n]\n        str n")

	h2 := NewHistory(path)
	assert.Equal(t, 2, h2.Len())

	e1, ok := h2.Prev("")
	require.True(t, ok)
	assert.Equal(t, "impl Printable Int\n    defn show [n]\n        str n", e1)

	e2, ok := h2.Prev("")
	require.True(t, ok)
	assert.Equal(t, "let x 10", e2)
}
