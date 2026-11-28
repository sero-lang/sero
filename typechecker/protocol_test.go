package typechecker

import (
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStaticProtocolChecking(t *testing.T) {
	t.Run("multi-method protocol and Option P1 strict nominal check", func(t *testing.T) {
		good := `
protocol Printable [a]
    anno show [a] Str
    anno describe [a Str] Str

impl Printable Int
    defn show [n]
        str n
    defn describe [n prefix]
        concat prefix ": " (str n)

type UserId Int
impl Printable UserId
    defn show [u]
        concat "User#" (str u)
    defn describe [u prefix]
        concat prefix ": " (show u)

describe (UserId 42) "id"
`
		typ, err := checkCode(t, good)
		require.NoError(t, err)
		assert.Equal(t, "Str", ast.TypeName(typ))

		// Option P1: SecretId wrapping Int does NOT inherit Int's impl
		badNominal := `
protocol Printable [a]
    anno show [a] Str

impl Printable Int
    defn show [n]
        str n

type SecretId Int
show (SecretId 99)
`
		_, err = checkCode(t, badNominal)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no implementation of protocol Printable for SecretId")
	})

	t.Run("impl body return type mismatch caught statically", func(t *testing.T) {
		code := `
protocol Printable [a]
    anno show [a] Str

impl Printable Int
    defn show [n]
        + n 1
`
		_, err := checkCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "return type mismatch: expected Str, got Int")
	})

	t.Run("incomplete impl and unknown method rejected", func(t *testing.T) {
		incomplete := `
protocol Printable [a]
    anno show [a] Str
    anno describe [a Str] Str

impl Printable Int
    defn show [n]
        str n
`
		_, err := checkCode(t, incomplete)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "missing method(s) describe")

		unknown := `
protocol Printable [a]
    anno show [a] Str

impl Printable Int
    defn show [n]
        str n
    defn extra [n]
        str n
`
		_, err = checkCode(t, unknown)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not declared in protocol Printable")
	})

	t.Run("protocol method with no dispatch type param rejected", func(t *testing.T) {
		code := `
protocol Default [a]
    anno zero [] a
`
		_, err := checkCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "must reference at least one protocol type parameter")
	})

	t.Run("multi-param protocol Merge rejects conflicting return-only duplicate", func(t *testing.T) {
		good := `
protocol Merge [a b out]
    anno merge [a b] out

impl Merge Str Int Str
    defn merge [s n]
        concat s (str n)

impl Merge Int Str Str
    defn merge [n s]
        concat (str n) s

merge "v" 2
`
		typ, err := checkCode(t, good)
		require.NoError(t, err)
		assert.Equal(t, "Str", ast.TypeName(typ))

		dup := `
protocol Merge [a b out]
    anno merge [a b] out

impl Merge Str Int Str
    defn merge [s n]
        concat s (str n)

impl Merge Str Int Int
    defn merge [s n]
        n
`
		_, err = checkCode(t, dup)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "duplicate implementation")
	})

	t.Run("1-param protocol as TypeAsserter in anno and union dispatch check", func(t *testing.T) {
		code := `
protocol Printable [a]
    anno show [a] Str
    anno describe [a Str] Str

impl Printable Int
    defn show [n]
        str n
    defn describe [n prefix]
        concat prefix ": " (str n)

impl Printable Str
    defn show [s]
        s
    defn describe [s prefix]
        concat prefix ": " s

anno render [Printable Str] Str
defn render [x label]
    describe x label

render 42 "num"
`
		typ, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Str", ast.TypeName(typ))

		// Union Int Bool fails statically because Bool has no Printable impl
		unionMissing := `
protocol Printable [a]
    anno show [a] Str

impl Printable Int
    defn show [n]
        str n

let x (if true 1 false)
show x
`
		_, err = checkCode(t, unionMissing)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no implementation of protocol Printable for Bool")
	})
}
