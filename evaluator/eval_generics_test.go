package evaluator

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGenerics(t *testing.T) {
	t.Run("generic id, const, and unwrap_or with Option catch-all narrowing", func(t *testing.T) {
		env := setupTestEnv(t)

		code := `
anno id [a] a
defn id [x]
    x

anno first_of [a b] a
defn first_of [x y]
    x

anno unwrap_or [(Option a) a] a
defn unwrap_or [m fallback]
    match m
        None
            fallback
        (Some val)
            val

def a ((id 40).+ 2)
def b (first_of "ok" 999)
def c (unwrap_or ((list 10 20).first) 0)
def d (unwrap_or None 7)
":".join [(a.to_str) b (c.to_str) (d.to_str)]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "42:ok:10:7", val.String())
	})

	t.Run("recursive map, filter, and reduce in pure sero", func(t *testing.T) {
		env := setupTestEnv(t)

		code := `
anno map [(Fn [a] b) (List a)] (List b)
defn map [f xs]
    match (xs.first)
        None
            '()
        (Some head)
            (map f (xs.rest)).conj (f head)

anno filter [(Fn [a] Bool) (List a)] (List a)
defn filter [pred xs]
    match (xs.first)
        None
            '()
        (Some head)
            if (pred head) ((filter pred (xs.rest)).conj head) (filter pred (xs.rest))

anno reduce [(Fn [b a] b) b (List a)] b
defn reduce [f acc xs]
    match (xs.first)
        None
            acc
        (Some head)
            reduce f (f acc head) (xs.rest)

anno id [a] a
defn id [x]
    x

anno inc [Int] Int
defn inc [n]
    n.+ 1

anno is_two [Int] Bool
defn is_two [n]
    n.= 2

def nums (list 1 2 3)
def bumped (map inc nums)
def same (map id bumped)
def sum (reduce Int.+ 0 same)
def joined (reduce Str.concat "" (list "a" "b" "c"))
def twos (filter is_two (list 1 2 3 2))
"|".join [(sum.to_str) joined (twos.to_str)]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "9|abc|( 2 2 )", val.String())
	})

	t.Run("two-pass map with protocol method show", func(t *testing.T) {
		env := setupTestEnv(t)

		code := `
protocol Printable [a]
    anno show [a] Str

impl Printable Int
    defn show [n]
        "#".concat (n.to_str)

anno map [(Fn [a] b) (List a)] (List b)
defn map [f xs]
    match (xs.first)
        None
            '()
        (Some head)
            (map f (xs.rest)).conj (f head)

anno reduce [(Fn [b a] b) b (List a)] b
defn reduce [f acc xs]
    match (xs.first)
        None
            acc
        (Some head)
            reduce f (f acc head) (xs.rest)

"|".join [(reduce Str.concat "" (map Printable.show (list 1 2 3))) (reduce Str.concat "" (map Int.show (list 4 5)))]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "#1#2#3|#4#5", val.String())
	})

	t.Run("constrained generic double preserves concrete return type and multi-param Merge", func(t *testing.T) {
		env := setupTestEnv(t)

		code := `
protocol Combinable [a]
    anno combine [a a] a

impl Combinable Int
    defn combine [x y]
        x.+ y

impl Combinable Str
    defn combine [x y]
        x.concat y

anno double [a] a
    where (Combinable a)
defn double [x]
    x.combine x

anno quadruple [a] a
    where (Combinable a)
defn quadruple [x]
    double (double x)

protocol Printable [a]
    anno show [a] Str

impl Printable Str
    defn show [s]
        "".join ["[" s "]"]

protocol Merge [a b out]
    anno merge [a b] out

impl Merge Str Int Str
    defn merge [s n]
        s.concat (n.to_str)

anno merge_and_show [a b] Str
    where (Merge a b out) (Printable out)
defn merge_and_show [x y]
    (x.merge y).show

def n ((quadruple 5).+ 2)
def s (double "ha")
def m (merge_and_show "v" 7)
":".join [(n.to_str) s m]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "22:haha:[v7]", val.String())
	})

	t.Run("protocol super-constraints and method-level generics at runtime", func(t *testing.T) {
		env := setupTestEnv(t)

		code := `
protocol Equatable [a]
    anno eq [a a] Bool

protocol Orderable [a]
    where (Equatable a)
    anno rank [a a] Int

impl Equatable Int
    defn eq [x y]
        x.= y

impl Orderable Int
    defn rank [x y]
        if (x.= y) 0 1

anno same_ord [a a] Bool
    where (Orderable a)
defn same_ord [x y]
    x.eq y

type IntList (List Int)

protocol Foldable [c a]
    anno fold [c b (Fn [b a] b)] b

impl Foldable IntList Int
    defn fold [xs acc f]
        def items (unwrap xs)
        match (items.first)
            None
                acc
            (Some head)
                (IntList (items.rest)).fold (f acc head) f

anno append_num [Str Int] Str
defn append_num [acc n]
    acc.concat (n.to_str)

def s1 ((IntList (list 10 20 12)).fold 0 Int.+)
def s2 ((IntList (list 1 2 3)).fold "nums:" append_num)
"|".join [((same_ord 4 4).to_str) (s1.to_str) s2]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "true|42|nums:123", val.String())
	})

	t.Run("generic definitions persist across separate Eval calls and module exports", func(t *testing.T) {
		env := setupTestEnv(t)
		mod := ast.NewModule("genmod")

		setup := `
protocol Combinable [a]
    anno combine [a a] a

impl Combinable Int
    defn combine [x y]
        x.+ y

impl Combinable Str
    defn combine [x y]
        x.concat y

anno double [a] a (where (Combinable a))
defn double [x]
    x.combine x
`
		_, err := evalTestCode(t, env, mod, setup)
		require.NoError(t, err)
		_, exported := mod.Exports["double"]
		assert.True(t, exported, "generic defn should be exported on module")

		// Separate Eval call #2 (simulating REPL line 2)
		v1, err := evalTestCode(t, env, nil, `(double 20).+ 2`)
		require.NoError(t, err)
		assert.Equal(t, "42", v1.String())

		// Separate Eval call #3 (simulating REPL line 3 with Str)
		v2, err := evalTestCode(t, env, nil, `(double "ab").concat "!"`)
		require.NoError(t, err)
		assert.Equal(t, "abab!", v2.String())

		// Separate Eval call #4 with unimplemented type fails statically
		_, err = evalTestCode(t, env, nil, `double true`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "does not satisfy constraint (Combinable Bool)")
	})

	t.Run("constrained TypeVar flows to existential protocol, generic fn to monomorphic HOF, and _ wildcard in match", func(t *testing.T) {
		env := setupTestEnv(t)

		code := `
protocol Printable [a]
    anno show [a] Str

impl Printable Int
    defn show [n]
        n.to_str

anno render_ex [Printable Str] Str
defn render_ex [x prefix]
    ":".join [prefix (x.show)]

anno render_gen [a Str] Str
    where (Printable a)
defn render_gen [x prefix]
    render_ex x prefix

anno id [a] a
defn id [x]
    x

anno apply_int [(Fn [Int] Int) Int] Int
defn apply_int [f n]
    f n

def picked
    match [10 20]
        [first _]
            first

def fallback
    match 99
        1
            "one"
        _
            "other"

"|".join [(render_gen (apply_int id picked) "val") fallback]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "val:10|other", val.String())
	})
}
