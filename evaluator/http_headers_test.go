package evaluator

import (
	"net/http"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHTTPHeadersInlineAndMapSpillover(t *testing.T) {
	h := emptyHTTPHeaders
	assert.True(t, h.IsEmpty())
	assert.Equal(t, "(Headers Map{})", h.ToStr())

	h1 := h.Set("Content-Type", "application/json")
	assert.True(t, h.IsEmpty(), "original empty headers must stay immutable")
	assert.False(t, h1.IsEmpty())
	assert.Nil(t, h1.entries, "1 header should stay in inline storage")

	v, ok := h1.Get("content-type")
	require.True(t, ok)
	assert.Equal(t, "application/json", v)
	assert.True(t, h1.Has("CONTENT-TYPE"))

	// Add multi-valued header and verify immutability.
	h2 := h1.Add("Set-Cookie", "a=1")
	h3 := h2.Add("set-cookie", "b=2")
	assert.Equal(t, []string{"a=1"}, h2.GetAll("set-cookie"))
	assert.Equal(t, []string{"a=1", "b=2"}, h3.GetAll("SET-COOKIE"))

	// Spill past inlineHeaderCap (4) into map storage.
	hBig := h3.Set("X-Three", "3").Set("X-Four", "4").Set("X-Five", "5")
	assert.NotNil(t, hBig.entries)
	assert.Equal(t, []string{"5"}, hBig.GetAll("x-five"))
	assert.Equal(t, []string{"a=1", "b=2"}, hBig.GetAll("set-cookie"))

	// Remove missing key returns identical pointer; remove present key returns new immutable copy.
	assert.Same(t, hBig, hBig.Remove("x-missing"))
	hRemoved := hBig.Remove("SET-COOKIE")
	assert.False(t, hRemoved.Has("set-cookie"))
	assert.True(t, hBig.Has("set-cookie"))

	// Entries are sorted lexicographically by lowercase key.
	entries := hRemoved.Entries()
	require.Len(t, entries, 4)
	assert.Equal(t, "content-type", entries[0].key)
	assert.Equal(t, "x-five", entries[1].key)
	assert.Equal(t, "x-four", entries[2].key)
	assert.Equal(t, "x-three", entries[3].key)

	// Equal works across inline and map representations.
	hInlineCopy := emptyHTTPHeaders.
		Set("x-three", "3").
		Set("content-type", "application/json").
		Set("x-five", "5").
		Set("x-four", "4")
	assert.Nil(t, hInlineCopy.entries)
	assert.True(t, hRemoved.Equal(hInlineCopy))
	assert.Equal(t, hInlineCopy.ToStr(), hRemoved.ToStr())
}

func TestHTTPHeadersRawViewAndConcurrency(t *testing.T) {
	raw := http.Header{
		"Content-Type": {"text/html"},
		"X-Multi":      {"one", "two"},
		"x-noncanon":   {"rawval"},
	}
	h := newHTTPHeadersFromRaw(raw)
	assert.False(t, h.IsEmpty())
	assert.NotNil(t, h.raw)

	v, ok := h.Get("content-type")
	require.True(t, ok)
	assert.Equal(t, "text/html", v)

	nv, ok := h.Get("X-NONCANON")
	require.True(t, ok)
	assert.Equal(t, "rawval", nv)

	assert.Equal(t, []string{"one", "two"}, h.GetAll("x-multi"))

	// WriteToHTTPHeader does not alias internal slices.
	dst := make(http.Header)
	hOwned := emptyHTTPHeaders.Set("content-type", "application/json")
	hOwned.WriteToHTTPHeader(dst)
	assert.Equal(t, "application/json", dst.Get("Content-Type"))
	dst["Content-Type"][0] = "mutated"
	got, _ := hOwned.Get("content-type")
	assert.Equal(t, "application/json", got)

	// Concurrent reads and immutable updates under -race.
	var wg sync.WaitGroup
	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				got, found := h.Get("Content-Type")
				assert.True(t, found)
				assert.Equal(t, "text/html", got)
				updated := h.Add("X-Multi", "three")
				assert.Equal(t, []string{"one", "two", "three"}, updated.GetAll("x-multi"))
				assert.Equal(t, []string{"one", "two"}, h.GetAll("x-multi"))
			}
		}()
	}
	wg.Wait()
}
