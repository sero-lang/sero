package ast

import (
	"sync"
	"testing"

	"github.com/sero-lang/sero/tokens"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnvironmentFreeze(t *testing.T) {
	root := NewEnvironment()
	_, err := root.Set("x", &Number{Value: 42, Type: AIntType})
	require.NoError(t, err)

	assert.False(t, root.IsFrozen())
	root.Freeze()
	assert.True(t, root.IsFrozen())

	val, ok := root.Get("x")
	require.True(t, ok)
	assert.Equal(t, "42", val.String())

	val, ok = root.GetLocal("x")
	require.True(t, ok)
	assert.Equal(t, "42", val.String())

	_, err = root.Set("y", &Number{Value: 1, Type: AIntType})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "frozen")

	assert.Panics(t, func() {
		root.Unset("x")
	})

	// Child frame of a frozen parent remains mutable until frozen itself.
	child := ExtendEnvironmentWithCap(root, 2)
	_, err = child.SetUnshared("local", &Number{Value: 7, Type: AIntType})
	require.NoError(t, err)
	child.FreezeUnshared()
	assert.True(t, child.IsFrozen())

	v1, ok := child.Get("local")
	require.True(t, ok)
	assert.Equal(t, "7", v1.String())
	v2, ok := child.Get("x")
	require.True(t, ok)
	assert.Equal(t, "42", v2.String())

	// Concurrent lock-free reads under -race.
	var wg sync.WaitGroup
	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 500; i++ {
				v, found := child.Get("x")
				assert.True(t, found)
				assert.Equal(t, "42", v.String())
				lv, lfound := child.GetLocal("local")
				assert.True(t, lfound)
				assert.Equal(t, "7", lv.String())
			}
		}()
	}
	wg.Wait()
}

func TestEnvironmentFreezeBuiltinsAllowsStoreMutation(t *testing.T) {
	root := NewEnvironment()
	tok := &tokens.Token{Type: "builtin", Literal: "len"}
	root.RegisterBuiltinMethods("Str", map[string]*TypeFn{
		"len": {Token: tok, Name: "len"},
	})
	root.FreezeBuiltins()

	assert.False(t, root.IsFrozen())

	// Store remains mutable (required for REPL s.Env).
	_, err := root.Set("repl_var", &Number{Value: 9, Type: AIntType})
	require.NoError(t, err)

	// Builtin lookup works lock-free.
	m, ok := root.GetBuiltinMethod("Str", "len")
	require.True(t, ok)
	assert.Equal(t, "len", m.Name)

	// Further builtin registration panics.
	assert.Panics(t, func() {
		root.RegisterBuiltinMethods("Str", map[string]*TypeFn{
			"other": {Token: tok, Name: "other"},
		})
	})
}
