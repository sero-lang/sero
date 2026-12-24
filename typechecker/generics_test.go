package typechecker

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newGenericsTestEnv() *TypeEnv {
	env := newTestTypeEnv()
	tvA := &ast.TypeVar{Token: &tokens.Token{Literal: "a"}, Name: "a"}
	listOfA := &ast.ListType{Token: &tokens.Token{Literal: "List"}, ElementType: tvA}
	optOfA := ast.OptionOf(tvA)

	env.SetReplace("car", Binding{
		Kind: BindValue,
		Type: &ast.FnType{TypeParams: []string{"a"}, Args: []ast.TypeAsserter{listOfA}, ReturnType: optOfA},
	})
	env.SetReplace("cdr", Binding{
		Kind: BindValue,
		Type: &ast.FnType{TypeParams: []string{"a"}, Args: []ast.TypeAsserter{listOfA}, ReturnType: listOfA},
	})
	env.SetReplace("cons", Binding{
		Kind: BindValue,
		Type: &ast.FnType{TypeParams: []string{"a"}, Args: []ast.TypeAsserter{tvA, listOfA}, ReturnType: listOfA},
	})
	env.SetReplace("append", Binding{
		Kind: BindValue,
		Type: &ast.FnType{
			TypeParams: []string{"a"},
			Args:       []ast.TypeAsserter{&ast.VariadicType{ElementType: listOfA}},
			ReturnType: listOfA,
		},
	})
	return env
}

func checkGenericsCode(t *testing.T, code string) (ast.TypeAsserter, error) {
	t.Helper()
	return checkCodeWithEnv(t, code, newGenericsTestEnv())
}

func checkCodeWithEnv(t *testing.T, code string, env *TypeEnv) (ast.TypeAsserter, error) {
	t.Helper()
	// reuse checkCode's parser setup
	return checkParsedWithEnv(t, code, env)
}

func TestGenericsUnifiedTypeAndCapitalization(t *testing.T) {
	t.Run("parameterized struct Box and alias IntBox", func(t *testing.T) {
		code := `
struct Box [t] {:value t}
alias IntBox (Box Int)
def b (IntBox {:value 42})
:value b
`
		typ, err := checkGenericsCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(typ))
	})

	t.Run("old typefn keyword is no longer accepted", func(t *testing.T) {
		code := `
typefn Box [t] {:value t}
`
		_, err := checkGenericsCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "Undeclared function typefn")
	})

	t.Run("enforces uppercase type and protocol names and lowercase type params", func(t *testing.T) {
		cases := []struct {
			name    string
			code    string
			wantErr string
		}{
			{
				name:    "lowercase concrete type name",
				code:    `type user Int`,
				wantErr: "must start with an uppercase letter",
			},
			{
				name:    "uppercase parameterized type param",
				code:    "type Box [T]\n    {:value T}",
				wantErr: "must start with a lowercase letter",
			},
			{
				name:    "lowercase protocol name",
				code:    "protocol printable [a]\n    anno show [a] Str",
				wantErr: "must start with an uppercase letter",
			},
			{
				name:    "uppercase protocol type param",
				code:    "protocol Printable [A]\n    anno show [A] Str",
				wantErr: "must start with a lowercase letter",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := checkGenericsCode(t, tc.code)
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
			})
		}
	})
}

func TestGenericsAnnoAndUnification(t *testing.T) {
	t.Run("id preserves concrete types in both 3-arg and 2-arg Fn forms", func(t *testing.T) {
		code := `
anno id [a] a
defn id [x]
    x

anno id2 (Fn [a] a)
defn id2 [x]
    x

def n ((id 41).+ 1)
(id2 "n=").concat (n.to_str)
`
		typ, err := checkGenericsCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Str", ast.TypeName(typ))
	})

	t.Run("rigid type variable body check rejects unsafe operations", func(t *testing.T) {
		code := `
anno bad [a] Int
defn bad [x]
    Int.+ x 1
`
		_, err := checkGenericsCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expected Int, got a")
	})

	t.Run("builtin lowercase typo guard rejects int/str in anno", func(t *testing.T) {
		code := `
anno add_one [int] Int
defn add_one [x]
    x.+ 1
`
		_, err := checkGenericsCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "did you mean built-in type 'Int'")
	})

	t.Run("uninferable return-only type variable rejected at anno", func(t *testing.T) {
		code := `
anno impossible [Int] a
`
		_, err := checkGenericsCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "type variable 'a' cannot be inferred")
	})

	t.Run("generic list builtins preserve types and reject mismatches", func(t *testing.T) {
		good := `
def xs (cons 1 (list 2 3))
def ys (append xs (cdr xs))
def empty_cons (cons 9 '())
append ys empty_cons
`
		typ, err := checkGenericsCode(t, good)
		require.NoError(t, err)
		assert.Equal(t, "(List Int)", ast.TypeName(typ))

		badCons := `cons 1 (list "a" "b")`
		_, err = checkGenericsCode(t, badCons)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expected Int, got Str")

		badAppend := `append (list 1) (list "a")`
		_, err = checkGenericsCode(t, badAppend)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expected Int, got Str")
	})

	t.Run("strict nominal isolation preserved in unification", func(t *testing.T) {
		code := `
type MyInt Int
anno same [a a] a
defn same [x y]
    x

same (MyInt 1) 2
`
		_, err := checkGenericsCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expected MyInt, got Int")
	})

	t.Run("match variant destructuring enables unwrap_or and recursive map/reduce", func(t *testing.T) {
		code := `
anno unwrap_or [(Option a) a] a
defn unwrap_or [m fallback]
    match m
        None
            fallback
        (Some val)
            val

anno map [(Fn [a] b) (List a)] (List b)
defn map [f xs]
    match (car xs)
        None
            '()
        (Some head)
            cons (f head) (map f (cdr xs))

anno reduce [(Fn [b a] b) b (List a)] b
defn reduce [f acc xs]
    match (car xs)
        None
            acc
        (Some head)
            reduce f (f acc head) (cdr xs)

anno inc [Int] Int
defn inc [n]
    n.+ 1

def mapped (map inc (list 1 2 3))
def first (unwrap_or (car mapped) 0)
def from_none (unwrap_or None 10)
def total (reduce Int.+ 0 mapped)
(first.+ from_none).+ total
`
		typ, err := checkGenericsCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(typ))
	})

	t.Run("matching on erased type variable (a val) is rejected", func(t *testing.T) {
		code := `
anno bad_unwrap [(Union Int a) a] a
defn bad_unwrap [m fallback]
    match m
        Int
            fallback
        (a val)
            val
`
		_, err := checkGenericsCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cannot match on erased type variable 'a'")
	})
}

func TestGenericsWhereConstraintsAndProtocols(t *testing.T) {
	t.Run("where constraint preserves concrete return type and rejects missing impl", func(t *testing.T) {
		good := `
protocol Combinable [a]
    anno combine [a a] a

impl Combinable Int
    defn combine [x y]
        x.+ y

anno double [a] a
    where (Combinable a)
defn double [x]
    x.combine x

(double 21).+ 0
`
		typ, err := checkGenericsCode(t, good)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(typ))

		missingImpl := `
protocol Combinable [a]
    anno combine [a a] a

impl Combinable Int
    defn combine [x y]
        x.+ y

anno double [a] a
    where (Combinable a)
defn double [x]
    x.combine x

double "nope"
`
		_, err = checkGenericsCode(t, missingImpl)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "does not satisfy constraint (Combinable Str)")
	})

	t.Run("multi-param where constraint propagates output var into chained constraint", func(t *testing.T) {
		code := `
protocol Printable [a]
    anno show [a] Str

protocol Merge [a b out]
    anno merge [a b] out

impl Printable Str
    defn show [s]
        s

impl Merge Str Int Str
    defn merge [s n]
        s.concat (n.to_str)

anno merge_and_show [a b] Str
    where (Merge a b out) (Printable out)
defn merge_and_show [x y]
    (x.merge y).show

merge_and_show "v" 2
`
		typ, err := checkGenericsCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Str", ast.TypeName(typ))
	})

	t.Run("two-pass unification allows passing protocol method to generic map", func(t *testing.T) {
		code := `
protocol Printable [a]
    anno show [a] Str

impl Printable Int
    defn show [n]
        n.to_str

anno map [(Fn [a] b) (List a)] (List b)
defn map [f xs]
    match (car xs)
        None
            '()
        (Some head)
            cons (f head) (map f (cdr xs))

map Printable.show (list 1 2 3)
`
		typ, err := checkGenericsCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "(List Str)", ast.TypeName(typ))
	})

	t.Run("protocol super-constraints checked at impl and implied in where", func(t *testing.T) {
		missingSuper := `
protocol Equatable [a]
    anno eq [a a] Bool

protocol Orderable [a]
    where (Equatable a)
    anno rank [a a] Int

impl Orderable Int
    defn rank [x y]
        0
`
		_, err := checkGenericsCode(t, missingSuper)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "impl Orderable Int requires (Equatable Int)")

		withSuper := `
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

same_ord 3 3
`
		typ, err := checkGenericsCode(t, withSuper)
		require.NoError(t, err)
		assert.Equal(t, "Bool", ast.TypeName(typ))
	})

	t.Run("method-level generic in protocol checks cleanly and catches mismatches", func(t *testing.T) {
		good := `
type IntList (List Int)

protocol Foldable [c a]
    anno fold [c b (Fn [b a] b)] b

impl Foldable IntList Int
    defn fold [xs acc f]
        def items (unwrap xs)
        match (car items)
            None
                acc
            (Some head)
                (IntList (cdr items)).fold (f acc head) f

(IntList (list 1 2 3)).fold 0 Int.+
`
		typ, err := checkGenericsCode(t, good)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(typ))

		bad := `
type IntList (List Int)

protocol Foldable [c a]
    anno fold [c b (Fn [b a] b)] b

impl Foldable IntList Int
    defn fold [xs acc f]
        def items (unwrap xs)
        match (car items)
            None
                acc
            (Some head)
                (IntList (cdr items)).fold (f acc head) f

anno str_acc [Str Int] Str
defn str_acc [s n]
    s.concat (n.to_str)

(IntList (list 1 2 3)).fold 0 str_acc
`
		_, err = checkGenericsCode(t, bad)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expected Int, got Str")
	})

	t.Run("existential multi-dispatch protocol soundness hole is rejected statically", func(t *testing.T) {
		code := `
protocol Combinable [a]
    anno combine [a a] a

impl Combinable Int
    defn combine [x y]
        x.+ y

impl Combinable Str
    defn combine [x y]
        x.concat y

anno pair_combine [Combinable Combinable] Combinable
defn pair_combine [x y]
    x.combine y
`
		_, err := checkGenericsCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cannot call multi-position protocol function")
	})
}
