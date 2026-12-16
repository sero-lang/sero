package evaluator

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func evalBytesCode(t *testing.T, code string) (ast.Node, error) {
	t.Helper()
	p := parser.NewParser(code)
	p.Parse()
	require.Empty(t, p.Errors, "parse errors: %v", p.Errors)
	env := ast.NewEnvironment()
	mustLoadBuiltins(t, env)
	return Eval(p.Program, env, nil)
}

func TestEvalBytes(t *testing.T) {
	t.Run("Str.to_bytes, Bytes methods, Eq, ToStr, Empty, and derive", func(t *testing.T) {
		code := `
import core [derive format Empty]

derive [Eq ToStr]
    struct Packet {
        :id Int
        :payload Bytes
    }

anno render [a] Str (where (ToStr a))
defn render [x]
    x.to_str

def b ("hi".to_bytes)
def empty ("".to_bytes)
def p1 (Packet {:id 1 :payload b})
def p2 (Packet {:id 1 :payload ("hi".to_bytes)})
[
    (b.count)
    (b.nth 0)
    (b.nth 1)
    (b.nth 2)
    (b.to_str)
    (render b)
    (format "pkt={}" p1)
    (p1.= p2)
    (empty.empty?)
    (b.empty?)
]
`
		got, err := evalBytesCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "[ 2 (Some 104) (Some 105) None Bytes[68 69] Bytes[68 69] pkt=(Packet {:id 1 :payload Bytes[68 69]}) true true false ]", got.String())
	})

	t.Run("bytes constructor validation, slice, concat, index_of, to_utf8, to_utf8_lossy", func(t *testing.T) {
		code := `
def raw_ok (Bytes.from_vec [104 101 108 108 111])
def raw_neg (Bytes.from_vec [1 (1.neg) 2])
def raw_big (Bytes.from_vec [256])
def invalid_utf8 ((Bytes.from_vec [97 98 255 99]).unwrap_or ("".to_bytes))
def utf8_err_msg
    match (invalid_utf8.to_utf8)
        (Ok s)
            s
        (Error e)
            "@".join [(e.message) ((e :offset).to_str)]
def valid_b (raw_ok.unwrap_or ("".to_bytes))
def sliced ((valid_b.slice 1 4).unwrap_or ("".to_bytes))
[
    (raw_ok.ok?)
    (raw_neg.error?)
    (raw_big.error?)
    (sliced.to_utf8)
    (valid_b.slice 0 10)
    (valid_b.slice 3 1)
    (valid_b.index_of ("ll".to_bytes))
    (valid_b.index_of ("zz".to_bytes))
    ((("a".to_bytes).concat ("b".to_bytes)).to_utf8_lossy)
    utf8_err_msg
    (invalid_utf8.to_utf8_lossy)
]
`
		got, err := evalBytesCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "[ true true true (Ok ell) None None (Some 2) None ab invalid UTF-8 at byte 2@2 ab\ufffdc ]", got.String())
	})
}

func TestEvalTryMacro(t *testing.T) {
	t.Run("try macro happy path and short-circuiting", func(t *testing.T) {
		code := `
import core [try ->]

anno parse_and_double [Str] (Result Int Str)
defn parse_and_double [s]
    try [n ((s.parse_int).ok_or "bad int")
         m (if (n.> 0) (Ok (n.* 2)) (Error "must be positive"))]
        Ok (m.+ 1)

[(parse_and_double "10") (parse_and_double "abc") (parse_and_double "-3")]
`
		got, err := evalBytesCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "[ (Ok 21) (Error bad int) (Error must be positive) ]", got.String())
	})

	t.Run("try macro compile-time macro errors and static type errors", func(t *testing.T) {
		_, err := evalBytesCode(t, `
import core [try]
try [x (Ok 1)]
`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "try: requires a body expression")

		_, err = evalBytesCode(t, `
import core [try]
try [x]
    Ok 1
`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "try: binding vector requires an even number of elements")

		_, err = evalBytesCode(t, `
import core [try]
try "not-a-vec"
    Ok 1
`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "try: first argument must be a binding vector")

		_, err = evalBytesCode(t, `
import core [try]
try [x 42]
    Ok x
`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "TypeError")
	})
}
