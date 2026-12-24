package typechecker

import (
	"testing"

	"github.com/sero-lang/sero/ast"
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
        n.to_str
    defn describe [n prefix]
        ": ".join [prefix (n.to_str)]

type UserId Int
impl Printable UserId
    defn show [u]
        "User#".concat ((unwrap u).to_str)
    defn describe [u prefix]
        ": ".join [prefix (u.show)]

(UserId 42).describe "id"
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
        n.to_str

type SecretId Int
(SecretId 99).show
`
		_, err = checkCode(t, badNominal)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "SecretId does not implement function 'show' (protocol Printable)")
	})

	t.Run("impl body return type mismatch caught statically", func(t *testing.T) {
		code := `
protocol Printable [a]
    anno show [a] Str

impl Printable Int
    defn show [n]
        n.+ 1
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
        n.to_str
`
		_, err := checkCode(t, incomplete)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "missing method(s) describe")

		unknown := `
protocol Printable [a]
    anno show [a] Str

impl Printable Int
    defn show [n]
        n.to_str
    defn extra [n]
        n.to_str
`
		_, err = checkCode(t, unknown)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not declared in protocol Printable")
	})

	t.Run("protocol method with non-first dispatch type param or multi-param associated method rejected", func(t *testing.T) {
		nonFirst := `
protocol BadPos [a]
    anno f [Int a] a
`
		_, err := checkCode(t, nonFirst)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "must reference a protocol type parameter in its first argument (receiver) position")

		multiAssoc := `
protocol BadMulti [a b]
    anno make [] a
`
		_, err = checkCode(t, multiAssoc)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "associated (receiver-less) protocol methods are only supported on 1-parameter protocols")
	})

	t.Run("multi-param protocol Merge rejects conflicting return-only duplicate", func(t *testing.T) {
		good := `
protocol Merge [a b out]
    anno merge [a b] out

impl Merge Str Int Str
    defn merge [s n]
        s.concat (n.to_str)

impl Merge Int Str Str
    defn merge [n s]
        (n.to_str).concat s

"v".merge 2
`
		typ, err := checkCode(t, good)
		require.NoError(t, err)
		assert.Equal(t, "Str", ast.TypeName(typ))

		dup := `
protocol Merge [a b out]
    anno merge [a b] out

impl Merge Str Int Str
    defn merge [s n]
        s.concat (n.to_str)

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
        n.to_str
    defn describe [n prefix]
        ": ".join [prefix (n.to_str)]

impl Printable Str
    defn show [s]
        s
    defn describe [s prefix]
        ": ".join [prefix s]

anno render [Printable Str] Str
defn render [x label]
    x.describe label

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
        n.to_str

def x (if true 1 false)
x.show
`
		_, err = checkCode(t, unionMissing)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "does not implement function 'show' (protocol Printable)")
	})

	t.Run("existential protocol struct fields require explicit initialization", func(t *testing.T) {
		missingField := `
protocol Reader [r]
    anno read [r] Str

struct Request {:path Str :body Reader}
Request {:path "/"}
`
		_, err := checkCode(t, missingField)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "missing required field :body (type Reader has no default value)")

		validInit := `
protocol Reader [r]
    anno read [r] Str

impl Reader Str
    defn read [s]
        s

struct Request {:path Str :body Reader}
def r (Request {:path "/" :body "hello"})
(:body r).read
`
		typ, err := checkCode(t, validInit)
		require.NoError(t, err)
		assert.Equal(t, "Str", ast.TypeName(typ))
	})

	t.Run("default protocol methods validate body types and missing anno", func(t *testing.T) {
		badRet := `
protocol Show [a]
    anno show [a] Str
    anno shout [a] Str
    defn shout [x]
        42
`
		_, err := checkCode(t, badRet)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "protocol Show.shout: return type mismatch: expected Str, got Int")

		missingAnno := `
protocol Show [a]
    anno show [a] Str
    defn shout [x]
        "hi"
`
		_, err = checkCode(t, missingAnno)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "default method 'shout' must follow its 'anno' declaration")
	})

	t.Run("single-dispatch existential satisfies where constraint while multi-position does not", func(t *testing.T) {
		okCode := `
protocol Reader [r]
    anno read [r] Str

impl Reader Str
    defn read [s]
        s

anno read_all [r] Str
    where (Reader r)
defn read_all [x]
    x.read

anno handle [Reader] Str
defn handle [r]
    read_all r

handle "hi"
`
		typ, err := checkCode(t, okCode)
		require.NoError(t, err)
		assert.Equal(t, "Str", ast.TypeName(typ))

		badCode := `
anno same [a a] Bool
    where (Eq a)
defn same [x y]
    x.= y

anno bad_eq [Eq Eq] Bool
defn bad_eq [a b]
    same a b
`
		_, err = checkCode(t, badCode)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "does not satisfy constraint (Eq Eq)")
	})

	t.Run("1-param protocol calls and selectors on recursive Union alias", func(t *testing.T) {
		okCode := `
enum JsonNull
    Null

impl Eq JsonNull
    defn = [_ _]
        true

alias J (Union JsonNull Int Str (Vec J) (Map Str J))

protocol Ser [a]
    anno ser [a] Str

impl Ser JsonNull
    defn ser [_]
        "null"

impl Ser Int
    defn ser [n]
        n.to_str

impl Ser Str
    defn ser [s]
        s

impl Ser (Vec a)
    where (Ser a)
    defn ser [xs]
        ",".join (xs.map (fn [x] (x.ser)))

impl Ser (Map Str v)
    where (Ser v)
    defn ser [m]
        ",".join ((m.values).map (fn [v] (v.ser)))

anno render [J] Str
defn render [j]
    def bound j.ser
    bound

anno render_all [(Vec J)] (Vec Str)
defn render_all [xs]
    xs.map J.ser

anno direct [J] Str
defn direct [j]
    j.ser

anno direct_vec [(Vec J)] Str
defn direct_vec [xs]
    xs.ser

anno direct_map [(Map Str J)] Str
defn direct_map [m]
    m.ser

anno eq_vec [(Vec J) (Vec J)] Bool
defn eq_vec [a b]
    a.= b

anno eq_map [(Map Str J) (Map Str J)] Bool
defn eq_map [a b]
    a.= b

direct Null
`
		typ, err := checkCode(t, okCode)
		require.NoError(t, err)
		assert.Equal(t, "Str", ast.TypeName(typ))

		badCode := `
alias Bad (Union Int Bool)

protocol Ser [a]
    anno ser [a] Str

impl Ser Int
    defn ser [n]
        n.to_str

anno f [Bad] Str
defn f [x]
    x.ser
`
		_, err = checkCode(t, badCode)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "does not implement function 'ser'")
	})
}
