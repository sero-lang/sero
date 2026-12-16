package typechecker

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBytesTypechecking(t *testing.T) {
	t.Run("Bytes methods, Str.to_bytes, Bytes.from_vec, and Utf8Error", func(t *testing.T) {
		code := `
anno inspect [Str] [Int (Option Int) (Option Bytes) Bytes (Option Int) (Result Str Utf8Error) Str (Result Bytes Str) Str]
defn inspect [s]
    def b (s.to_bytes)
    def c (b.count)
    def first (b.nth 0)
    def sub (b.slice 0 2)
    def joined (b.concat b)
    def pos (b.index_of b)
    def utf8_res (b.to_utf8)
    def lossy (b.to_utf8_lossy)
    def built (Bytes.from_vec [104 105])
    def err_msg
        match utf8_res
            (Ok txt)
                txt
            (Error e)
                e.message
    [c first sub joined pos utf8_res lossy built err_msg]

inspect "hello"
`
		got, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "[Int (Option Int) (Option Bytes) Bytes (Option Int) (Result Str Utf8Error) Str (Result Bytes Str) Str]", ast.TypeName(got))
	})

	t.Run("Bytes.from_vec is an associated function and top-level bytes is undeclared", func(t *testing.T) {
		got, err := checkCode(t, `Bytes.from_vec [1 2]`)
		require.NoError(t, err)
		assert.Equal(t, "(Result Bytes Str)", ast.TypeName(got))

		_, err = checkCode(t, `
def b ("hi".to_bytes)
b.from_vec [1 2]
`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "from_vec")

		_, err = checkCode(t, `bytes [1 2]`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "Undeclared function bytes")
	})

	t.Run("Bytes implements built-in Eq and ToStr including generic where constraints", func(t *testing.T) {
		code := `
anno same [a a] Bool (where (Eq a))
defn same [x y]
    x.= y

anno render [a] Str (where (ToStr a))
defn render [x]
    x.to_str

def a ("hi".to_bytes)
def b ("hi".to_bytes)
def err (Utf8Error {:offset 2})
[(same a b) (render a) (a.to_str) (err.= err) (render err) (err :offset)]
`
		got, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "[Bool Str Str Bool Str Int]", ast.TypeName(got))
	})

	t.Run("Bytes rejects Str argument and nominal wrapper does not inherit Bytes methods", func(t *testing.T) {
		_, err := checkCode(t, `
anno f [Bytes] Int
defn f [b]
    b.count

f "not-bytes"
`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expected Bytes, got Str")

		_, err = checkCode(t, `
type Secret Bytes
def s (Secret ("abc".to_bytes))
s.count
`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "has no function 'count'")

		_, err = checkCode(t, `
anno bad [bytes] Int
defn bad [x]
    1
`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "did you mean built-in type 'Bytes'")
	})
}

func TestOptionResultCombinatorsTypechecking(t *testing.T) {
	t.Run("Option.map, Option.and_then, Option.ok_or with bidirectional fn inference", func(t *testing.T) {
		code := `
anno half [Int] (Option Int)
defn half [n]
    if ((n.rem 2).= (Some 0))
        n.quot 2
        None

anno inc [Int] Int
defn inc [x]
    x.+ 1

def a ((Some 10).map (fn [x] (x.+ 5)))
def b ((Some 10).and_then half)
def c ((Some 10).ok_or "missing")
def d (None.ok_or "missing")
def e (None.map inc)
[a b c d e]
`
		got, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "[(Option Int) (Option Int) (Result Int Str) (Result _ Str) (Option Int)]", ast.TypeName(got))
	})

	t.Run("Result.map and Result.and_then chain with bidirectional fn inference and map_err", func(t *testing.T) {
		code := `
anno parse_pos [Str] (Result Int Str)
defn parse_pos [s]
    (s.parse_int).ok_or "not an int"

anno double_ok [Int] (Result Int Str)
defn double_ok [n]
    if (n.> 0)
        Ok (n.* 2)
        Error "non-positive"

anno pipeline [Str] (Result Str Str)
defn pipeline [s]
    def r1 ((parse_pos s).and_then double_ok)
    def r2 (r1.map (fn [n] (n.to_str)))
    r2.map_err (fn [e] ("err: ".concat e))

pipeline "21"
`
		got, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "(Result Str Str)", ast.TypeName(got))
	})

	t.Run("Result.and_then rejects mismatched error type", func(t *testing.T) {
		code := `
anno f [] (Result Int Str)
defn f []
    Ok 1

anno g [Int] (Result Int Int)
defn g [x]
    Error x

(f).and_then g
`
		_, err := checkCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "TypeError")
	})

	t.Run("Option.and_then rejects non-Option callback return", func(t *testing.T) {
		code := `
(Some 1).and_then (fn [x] (x.+ 1))
`
		_, err := checkCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "TypeError")
	})
}
