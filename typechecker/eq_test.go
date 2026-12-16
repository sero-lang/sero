package typechecker

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func checkEqCode(t *testing.T, code string) (ast.TypeAsserter, error) {
	t.Helper()
	return checkGenericsCode(t, code)
}

func TestBuiltinEqStaticTypesAndSelectors(t *testing.T) {
	t.Run("first-class static types of Eq.=, Type.=, and bound value.=", func(t *testing.T) {
		cases := []struct {
			name string
			code string
			want string
		}{
			{name: "protocol function Eq.=", code: `Eq.=`, want: "(ProtocolFn Eq.=)"},
			{name: "Int.=", code: `Int.=`, want: "(Fn [Int Int] Bool)"},
			{name: "Str.=", code: `Str.=`, want: "(Fn [Str Str] Bool)"},
			{name: "Bool.=", code: `Bool.=`, want: "(Fn [Bool Bool] Bool)"},
			{name: "Nil.=", code: `Nil.=`, want: "(Fn [Nil] Bool)"},
			{name: "Symbol.=", code: `Symbol.=`, want: "(Fn [Symbol Symbol] Bool)"},
			{name: "Keyword.=", code: `Keyword.=`, want: "(Fn [Keyword Keyword] Bool)"},
			{name: "List.=", code: `List.=`, want: "(Fn [(List a) (List a)] Bool where (Eq a))"},
			{name: "Vec.=", code: `Vec.=`, want: "(Fn [(Vec a) (Vec a)] Bool where (Eq a))"},
			{name: "Struct.=", code: `Struct.=`, want: "(Fn [Struct Struct] Bool)"},
			{name: "Expr.=", code: `Expr.=`, want: "(Fn [Expr Expr] Bool)"},
			{name: "Option.=", code: `Option.=`, want: "(Fn [(Option a) (Option a)] Bool where (Eq a))"},
			{name: "Result.=", code: `Result.=`, want: "(Fn [(Result t e) (Result t e)] Bool where (Eq t) (Eq e))"},
			{name: "bound 1.=", code: `1.=`, want: "(Fn [Int] Bool)"},
			{name: "bound str.=", code: `"hi".=`, want: "(Fn [Str] Bool)"},
			{name: "bound list.=", code: `(list 1 2).=`, want: "(Fn [(List Int)] Bool)"},
			{name: "bound vec.=", code: `[1 2].=`, want: "(Fn [(Vec Int)] Bool)"},
			{name: "bound struct.=", code: `{:x 1 :y "a"}.=`, want: "(Fn [{:x Int :y Str}] Bool)"},
			{name: "bound Option.=", code: `def m (car (list 1 2))` + "\nm.=", want: "(Fn [(Option Int)] Bool)"},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				got, err := checkEqCode(t, tc.code)
				require.NoError(t, err)
				assert.Equal(t, tc.want, ast.TypeName(got))
			})
		}
	})

	t.Run("all built-in types, containers, unions, recursive unions, and Expr pass both .= and Eq.=", func(t *testing.T) {
		code := `
alias Tree [a]
    Union a (List (Tree a))

anno check_expr [Expr Expr] Bool
defn check_expr [e1 e2]
    if (e1.= e2) (if (Eq.= e1 'a) (if ('a.= e2) (Expr.= e1 e2) false) false) false

anno check_untyped_struct [Struct Struct] Bool
defn check_untyped_struct [s1 s2]
    if (s1.= s2) (if (Eq.= s1 s2) (if ({:a 1}.= s1) (Eq.= s1 {:a 1}) false) false) false

anno check_vec [(Vec Int)] Bool
defn check_vec [v]
    if (v.= [1 2]) (Eq.= [1 2] v) false

anno check_tree [(Tree Int) (Tree Int)] Bool
defn check_tree [t1 t2]
    if (t1.= t2) (Eq.= t1 t2) false

anno check_result [(Result Int Str) (Result Int Str)] Bool
defn check_result [r1 r2]
    if (r1.= r2) (if (Eq.= r1 (Ok 1)) (if ((Ok 1).= r2) (Eq.= (Error "e") r1) false) false) false

def m (car (list 1 2))
def u (if true 1 "a")

def b1 (if (1.= 2) (Eq.= 1 2) false)
def b2 (if ("a".= "b") (Eq.= "a" "b") false)
def b3 (if (true.= false) (Eq.= true false) false)
def b4 (if (Nil.= Nil) (Eq.= Nil Nil) false)
def b5 (if ('a.= 'b) (Eq.= 'a 'b) false)
def b6 (if (:a.= :b) (Eq.= :a :b) false)
def b7 (if ((list 1 2).= (list 1 2)) (Eq.= (list 1 2) (list 1 2)) false)
def b8 (if ('().= '()) (if (Eq.= '() '()) (if ((list 1).= '()) (Eq.= '() (list 1)) false) false) false)
def b9 (if ([1 2].= [1 2]) (if (Eq.= [1 2] [1 2 3]) (if ([1 2].= [1 2 3]) (if (Eq.= [1 2] []) (if ([].= []) (Eq.= [] []) false) false) false) false) false)
def b10 (if ([1 "a"].= [1 "a"]) (Eq.= [1 "a"] [1 "a"]) false)
def b11 (if ({:a 1 :b "x"}.= {:a 2 :b "y"}) (if (Eq.= {:a 1 :b "x"} {:a 2 :b "y"}) (if ({}.= {}) (Eq.= {} {}) false) false) false)
def b12 (if (m.= None) (if (None.= m) (if (m.= (Some 1)) (if ((Some 1).= m) (if (Eq.= m None) (Eq.= None m) false) false) false) false) false)
def b13 (if (u.= 1) (if (u.= "a") (Eq.= u u) false) false)
def b14 (Option.= (Some 1) (Some 2))
def b15 (if (List.= (list 1) (list 2)) (Vec.= [1] [2]) false)
check_expr 'a '(1 2)
`
		got, err := checkEqCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Bool", ast.TypeName(got))
	})

	t.Run("higher-order usage of Eq.=, Type.=, and value.= plus Ord super-constraint", func(t *testing.T) {
		code := `
anno filter [(Fn [a] Bool) (List a)] (List a)
defn filter [pred xs]
    match (car xs)
        None
            '()
        (Some head)
            if (pred head) (cons head (filter pred (cdr xs))) (filter pred (cdr xs))

anno zip_with [(Fn [a b] c) (List a) (List b)] (List c)
defn zip_with [f xs ys]
    match (car xs)
        None
            '()
        (Some x)
            match (car ys)
                None
                    '()
                (Some y)
                    cons (f x y) (zip_with f (cdr xs) (cdr ys))

anno apply_same [(Fn [a a] Bool) a a] Bool
defn apply_same [f x y]
    f x y

anno apply_int_eq [(Fn [Int Int] Bool) Int Int] Bool
defn apply_int_eq [f x y]
    f x y

anno check_constrained [a a] Bool
    where (Eq a)
defn check_constrained [x y]
    apply_same Eq.= x y

anno same_ord [a a] Bool
    where (Ord a)
defn same_ord [x y]
    if (x.= y) (Eq.= x y) false

def f1 (filter 1.= (list 1 2 1))
def f2 (filter (list 1).= (list (list 1) (list 2)))
def f3 (filter {:x 1}.= (list {:x 1} {:x 2}))
def f4 (filter (car (list 1)).= (list None (Some 1) (Some 2)))
def z1 (zip_with Eq.= (list 1 2) (list 1 3))
def z2 (zip_with Eq.= (list "a" "b") (list "a" "c"))
def z3 (zip_with Int.= (list 1 2) (list 1 2))
def z4 (zip_with List.= (list (list 1)) (list (list 1)))
def z5 (zip_with Eq.= (list (car (list 1))) (list None))
def z6 (zip_with Eq.= (list {:x 1}) (list {:x 2}))
def c1 (apply_int_eq Eq.= 1 1)
def c2 (check_constrained (list 1 2) (list 1 2))
same_ord 3 3
`
		got, err := checkEqCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Bool", ast.TypeName(got))
	})
}

func TestBuiltinEqRejectsInvalidComparisonsStatically(t *testing.T) {
	cases := []struct {
		name    string
		code    string
		wantErr string
	}{
		{
			name:    "top-level = is undeclared",
			code:    `= 1 1`,
			wantErr: "Undeclared function =",
		},
		{
			name:    "Eq.= rejects mismatched primitives",
			code:    `Eq.= 1 "a"`,
			wantErr: "expected Int, got Str",
		},
		{
			name:    "dot .= rejects mismatched primitives",
			code:    `1.= "a"`,
			wantErr: "expected Int, got Str",
		},
		{
			name:    "Int.= rejects Str arguments",
			code:    `Int.= "a" "b"`,
			wantErr: "expected Int, got Str",
		},
		{
			name:    "def f Int.= rejects Str arguments",
			code:    "def f Int.=\nf \"a\" \"b\"",
			wantErr: "expected Int, got Str",
		},
		{
			name:    "Option.= rejects non-Option arguments",
			code:    `Option.= 1 1`,
			wantErr: "expected (Option",
		},
		{
			name:    "Result.= rejects non-Result arguments",
			code:    `Result.= 1 1`,
			wantErr: "expected (Result",
		},
		{
			name:    "List.= rejects non-List arguments",
			code:    `List.= 1 1`,
			wantErr: "expected (List",
		},
		{
			name:    "Vec.= rejects non-Vec arguments",
			code:    `Vec.= 1 1`,
			wantErr: "expected (Vec",
		},
		{
			name:    "Eq.= rejects mismatched tuple element order",
			code:    `Eq.= [1 "a"] ["a" 1]`,
			wantErr: "expected [Int Str], got [Str Int]",
		},
		{
			name:    "dot .= rejects mismatched tuple element order",
			code:    `[1 "a"].= ["a" 1]`,
			wantErr: "expected [Int Str], got [Str Int]",
		},
		{
			name:    "Eq.= rejects mismatched vec literal element types",
			code:    `Eq.= [1 2] [1 "a"]`,
			wantErr: "expected [Int Int], got [Int Str]",
		},
		{
			name:    "dot .= rejects mismatched vec literal element types",
			code:    `[1 2].= [1 "a"]`,
			wantErr: "expected [Int Int], got [Int Str]",
		},
		{
			name:    "Eq.= rejects mismatched unnamed struct keys",
			code:    `Eq.= {:a 1} {:b 1}`,
			wantErr: "expected {:a Int}, got {:b Int}",
		},
		{
			name:    "dot .= rejects mismatched unnamed struct keys",
			code:    `{:a 1}.= {:b 1}`,
			wantErr: "expected {:a Int}, got {:b Int}",
		},
		{
			name:    "dot .= rejects mismatched unnamed struct field types",
			code:    `{:a 1}.= {:a "x"}`,
			wantErr: "expected {:a Int}, got {:a Str}",
		},
		{
			name:    "Eq.= rejects unnamed struct with non-Eq Fn field",
			code:    "anno id_int [Int] Int\ndefn id_int [x] x\nEq.= {:f id_int} {:f id_int}",
			wantErr: "field :f of {:f (Fn [Int] Int)}",
		},
		{
			name:    "dot .= rejects unnamed struct with non-Eq Fn field",
			code:    "anno id_int [Int] Int\ndefn id_int [x] x\n{:f id_int}.= {:f id_int}",
			wantErr: "field :f of {:f (Fn [Int] Int)}",
		},
		{
			name:    "bound message rejects unnamed struct with non-Eq Fn field",
			code:    "anno id_int [Int] Int\ndefn id_int [x] x\ndef p {:f id_int}.=",
			wantErr: "field :f of {:f (Fn [Int] Int)}",
		},
		{
			name:    "bound struct message rejects wrong struct shape",
			code:    "def p {:x 1}.=\np {:y 1}",
			wantErr: "expected {:x Int}, got {:y Int}",
		},
		{
			name:    "Eq.= rejects Fn values",
			code:    "anno id_int [Int] Int\ndefn id_int [x] x\nEq.= id_int id_int",
			wantErr: "does not satisfy constraint (Eq (Fn [Int] Int))",
		},
		{
			name:    "Eq.= rejects List of Fn",
			code:    "anno id_int [Int] Int\ndefn id_int [x] x\nEq.= (list id_int) (list id_int)",
			wantErr: "does not satisfy constraint (Eq (Fn [Int] Int))",
		},
		{
			name:    "empty list .= List of Fn rejects non-Eq element type",
			code:    "anno id_int [Int] Int\ndefn id_int [x] x\n'().= (list id_int)",
			wantErr: "does not satisfy constraint (Eq (Fn [Int] Int))",
		},
		{
			name:    "Vec of Fn rejected",
			code:    "anno id_int [Int] Int\ndefn id_int [x] x\nEq.= [id_int] [id_int]",
			wantErr: "does not satisfy constraint (Eq (Fn [Int] Int))",
		},
		{
			name:    "nominal type without impl Eq rejected by Eq.=",
			code:    "type Secret Int\nEq.= (Secret 1) (Secret 1)",
			wantErr: "does not satisfy constraint (Eq Secret)",
		},
		{
			name:    "nominal type without impl Eq rejected by .=",
			code:    "type Secret Int\n(Secret 1).= (Secret 1)",
			wantErr: "Secret does not implement function '=' (protocol Eq)",
		},
		{
			name: "cross-nominal equality rejected even when both implement Eq",
			code: `
type MyInt Int
type YourInt Int
impl Eq MyInt
    defn = [a b]
        (unwrap a).= (unwrap b)
impl Eq YourInt
    defn = [a b]
        (unwrap a).= (unwrap b)
Eq.= (MyInt 1) (YourInt 1)
`,
			wantErr: "expected MyInt, got YourInt",
		},
		{
			name:    "distinct un-unified Int and Error rejected",
			code:    `Eq.= 1 (Error "e")`,
			wantErr: "expected Int, got (Result _ Str)",
		},
		{
			name:    "List of non-Eq nominal rejected",
			code:    "type Secret Int\nEq.= (list (Secret 1)) (list (Secret 1))",
			wantErr: "does not satisfy constraint (Eq Secret)",
		},
		{
			name:    "Struct containing non-Eq nominal rejected",
			code:    "type Secret Int\nEq.= {:s (Secret 1)} {:s (Secret 1)}",
			wantErr: "field :s of {:s Secret}",
		},
		{
			name:    "Some wrapping non-Eq nominal rejected",
			code:    "type Secret Int\nEq.= (Some (Secret 1)) (Some (Secret 1))",
			wantErr: "does not satisfy constraint (Eq Secret)",
		},
		{
			name:    "Result of non-Eq nominal rejected",
			code:    "type Secret Int\nanno r_sec [Bool] (Result Secret Str)\ndefn r_sec [b]\n    if b (Ok (Secret 1)) (Error \"e\")\nEq.= (r_sec true) (r_sec false)",
			wantErr: "does not satisfy constraint (Eq Secret)",
		},
		{
			name:    "Option of non-Eq nominal rejected",
			code:    "type Secret Int\ndef m (car (list (Secret 1)))\nEq.= m None",
			wantErr: "does not satisfy constraint (Eq Secret)",
		},
		{
			name: "recursive union with non-Eq leaf rejected",
			code: `
alias Tree [a]
    Union a (List (Tree a))
anno bad [(Tree (Fn [Int] Int)) (Tree (Fn [Int] Int))] Bool
defn bad [t1 t2]
    Eq.= t1 t2
`,
			wantErr: "does not satisfy constraint (Eq",
		},
		{
			name: "HOF zip_with Eq.= rejects mismatched element types",
			code: `
anno zip_with [(Fn [a b] c) (List a) (List b)] (List c)
defn zip_with [f xs ys]
    '()
zip_with Eq.= (list 1 2) (list "a" "b")
`,
			wantErr: "no implementation of protocol Eq for Int Str",
		},
		{
			name: "HOF zip_with Eq.= rejects non-Eq element type",
			code: `
anno id_int [Int] Int
defn id_int [x] x
anno zip_with [(Fn [a b] c) (List a) (List b)] (List c)
defn zip_with [f xs ys]
    '()
zip_with Eq.= (list id_int) (list id_int)
`,
			wantErr: "no implementation of protocol Eq for (Fn [Int] Int) (Fn [Int] Int)",
		},
		{
			name: "bare existential Eq rejected for multi-position =",
			code: `
anno bad [Eq Eq] Bool
defn bad [x y]
    x.= y
`,
			wantErr: "cannot call multi-position protocol function Eq.= on existential protocol type Eq",
		},
		{
			name: "super-constraint Ord requires Eq on non-Eq nominal",
			code: `
type Secret Int
impl Ord Secret
    defn cmp [x y]
        Equal
`,
			wantErr: "impl Ord Secret requires (Eq Secret)",
		},
		{
			name:    "Eq.= rejects 0 arguments",
			code:    `(Eq.=)`,
			wantErr: "expected 2 arguments, got 0",
		},
		{
			name:    "Eq.= rejects 1 argument",
			code:    `(Eq.= 1)`,
			wantErr: "expected 2 arguments, got 1",
		},
		{
			name:    "Eq.= rejects 3 arguments (strictly binary)",
			code:    `Eq.= 1 1 1`,
			wantErr: "expected 2 arguments, got 3",
		},
		{
			name: "HOF filter rejects Eq.= (requires 1-arg predicate, Eq.= takes 2)",
			code: `
anno filter [(Fn [a] Bool) (List a)] (List a)
defn filter [pred xs]
    '()
filter Eq.= (list 1 2)
`,
			wantErr: "expected",
		},
		{
			name: "duplicate built-in impl Eq Int rejected by coherence",
			code: `
impl Eq Int
    defn = [a b]
        true
`,
			wantErr: "duplicate implementation of protocol Eq method =",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := checkEqCode(t, tc.code)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}
