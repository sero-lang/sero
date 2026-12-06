package typechecker

import (
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func checkEqCode(t *testing.T, code string) (ast.TypeAsserter, error) {
	t.Helper()
	return checkGenericsCode(t, code)
}

func TestBuiltinEqStaticTypesAndSelectors(t *testing.T) {
	t.Run("first-class static types of =, Eq.=, Type.=, and bound value.=", func(t *testing.T) {
		cases := []struct {
			name string
			code string
			want string
		}{
			{name: "top-level =", code: `=`, want: "(Fn [a a ..a] Bool where (Eq a))"},
			{name: "protocol method Eq.=", code: `Eq.=`, want: "(ProtocolMethod Eq.=)"},
			{name: "Int.=", code: `Int.=`, want: "(Fn [Int Int] Bool)"},
			{name: "Str.=", code: `Str.=`, want: "(Fn [Str Str] Bool)"},
			{name: "Bool.=", code: `Bool.=`, want: "(Fn [Bool Bool] Bool)"},
			{name: "Unit.=", code: `Unit.=`, want: "(Fn [Unit Unit] Bool)"},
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
			{name: "bound Option.=", code: `let m (car (list 1 2))` + "\nm.=", want: "(Fn [(Option Int)] Bool)"},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				got, err := checkEqCode(t, tc.code)
				require.NoError(t, err)
				assert.Equal(t, tc.want, ast.TypeName(got))
			})
		}
	})

	t.Run("all built-in types, containers, unions, recursive unions, and Expr pass both .= and =", func(t *testing.T) {
		code := `
alias Tree [a]
    Union a (List (Tree a))

anno check_expr [Expr Expr] Bool
defn check_expr [e1 e2]
    if (e1.= e2) (if (= e1 'a) (if ('a.= e2) (Expr.= e1 e2) false) false) false

anno check_untyped_struct [Struct Struct] Bool
defn check_untyped_struct [s1 s2]
    if (s1.= s2) (if (= s1 s2) (if ({:a 1}.= s1) (= s1 {:a 1}) false) false) false

anno check_vec [(Vec Int)] Bool
defn check_vec [v]
    if (v.= [1 2]) (= [1 2] v) false

anno check_tree [(Tree Int) (Tree Int)] Bool
defn check_tree [t1 t2]
    if (t1.= t2) (= t1 t2) false

anno check_result [(Result Int Str) (Result Int Str)] Bool
defn check_result [r1 r2]
    if (r1.= r2) (if (= r1 (Ok 1)) (if ((Ok 1).= r2) (= (Error "e") r1) false) false) false

let m (car (list 1 2))
let u (if true 1 "a")

let b1 (if (1.= 2) (= 1 2) false)
let b2 (if ("a".= "b") (= "a" "b") false)
let b3 (if (true.= false) (= true false) false)
let b4 (if (unit.= unit) (= unit unit) false)
let b5 (if ('a.= 'b) (= 'a 'b) false)
let b6 (if (:a.= :b) (= :a :b) false)
let b7 (if ((list 1 2).= (list 1 2)) (= (list 1 2) (list 1 2)) false)
let b8 (if ('().= '()) (if (= '() '()) (if ((list 1).= '()) (= '() (list 1)) false) false) false)
let b9 (if ([1 2].= [1 2]) (if (= [1 2] [1 2 3]) (if ([1 2].= [1 2 3]) (if (= [1 2] []) (if ([].= []) (= [] []) false) false) false) false) false)
let b10 (if ([1 "a"].= [1 "a"]) (= [1 "a"] [1 "a"]) false)
let b11 (if ({:a 1 :b "x"}.= {:a 2 :b "y"}) (if (= {:a 1 :b "x"} {:a 2 :b "y"}) (if ({}.= {}) (= {} {}) false) false) false)
let b12 (if (m.= None) (if (None.= m) (if (m.= (Some 1)) (if ((Some 1).= m) (if (= m None) (= None m) false) false) false) false) false)
let b13 (if (u.= 1) (if (u.= "a") (= u u) false) false)
let b14 (Option.= (Some 1) (Some 2))
let b15 (if (List.= (list 1) (list 2)) (Vec.= [1] [2]) false)
check_expr 'a '(1 2)
`
		got, err := checkEqCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Bool", ast.TypeName(got))
	})

	t.Run("higher-order usage of =, Eq.=, Type.=, and value.= plus Ord super-constraint", func(t *testing.T) {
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
    if (apply_same = x y) (apply_same Eq.= x y) false

protocol Ord [a]
    where (Eq a)
    anno cmp [a a] Int

impl Ord Int
    msg cmp [x y]
        if (= x y) 0 1

anno same_ord [a a] Bool
    where (Ord a)
defn same_ord [x y]
    if (x.= y) (= x y) false

let f1 (filter 1.= (list 1 2 1))
let f2 (filter (list 1).= (list (list 1) (list 2)))
let f3 (filter {:x 1}.= (list {:x 1} {:x 2}))
let f4 (filter (car (list 1)).= (list None (Some 1) (Some 2)))
let z1 (zip_with = (list 1 2) (list 1 3))
let z2 (zip_with Eq.= (list "a" "b") (list "a" "c"))
let z3 (zip_with Int.= (list 1 2) (list 1 2))
let z4 (zip_with List.= (list (list 1)) (list (list 1)))
let z5 (zip_with Eq.= (list (car (list 1))) (list None))
let z6 (zip_with Eq.= (list {:x 1}) (list {:x 2}))
let c1 (apply_int_eq = 1 1)
let c2 (check_constrained (list 1 2) (list 1 2))
same_ord 3 3
`
		got, err := checkEqCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Bool", ast.TypeName(got))
	})

	t.Run("variadic 3+-arg = across built-ins, unions, and 2-arg/3-arg/variadic HOFs", func(t *testing.T) {
		code := `
anno apply3 [(Fn [a a a] Bool) a a a] Bool
defn apply3 [f x y z]
    f x y z

anno apply_var [(Fn [Int Int ..Int] Bool) Int Int Int Int] Bool
defn apply_var [f a b c d]
    f a b c d

anno check_expr3 [Expr Expr Expr] Bool
defn check_expr3 [e1 e2 e3]
    = e1 e2 e3

anno check_res3 [(Result Int Str) (Result Int Str) (Result Int Str)] Bool
defn check_res3 [r1 r2 r3]
    if (= r1 r2 r3) (= r1 (Ok 1) (Error "e")) false

let m (car (list 1 2))
let v1 (= 1 1 1)
let v2 (= 1 1 1 1)
let v3 (= "a" "a" "a")
let v4 (= true true false)
let v5 (= '() (list 1) '())
let v5b (= '() '() (list 1))
let v6 (= [1 2] [1 2 3] [])
let v6b (= [] [1] [1 2 3])
let v7 (= {:a 1} {:a 1} {:a 2})
let v8 (= (Some 1) (Some 1) None)
let v9 (= m None (Some 1))
let v10 (= None m (Some 1))
let v11 (apply3 = 1 1 1)
let v12 (apply3 = "a" "a" "b")
let v13 (apply_var = 1 1 1 1)
check_expr3 'a '(1 2) unit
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
			name:    "top-level = rejects mismatched primitives",
			code:    `= 1 "a"`,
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
			name:    "let f Int.= rejects Str arguments",
			code:    "let f Int.=\nf \"a\" \"b\"",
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
			name:    "top-level = rejects mismatched tuple element order",
			code:    `= [1 "a"] ["a" 1]`,
			wantErr: "expected [Int Str], got [Str Int]",
		},
		{
			name:    "dot .= rejects mismatched tuple element order",
			code:    `[1 "a"].= ["a" 1]`,
			wantErr: "expected [Int Str], got [Str Int]",
		},
		{
			name:    "top-level = rejects mismatched vec literal element types",
			code:    `= [1 2] [1 "a"]`,
			wantErr: "expected [Int Int], got [Int Str]",
		},
		{
			name:    "dot .= rejects mismatched vec literal element types",
			code:    `[1 2].= [1 "a"]`,
			wantErr: "expected [Int Int], got [Int Str]",
		},
		{
			name:    "top-level = rejects mismatched unnamed struct keys",
			code:    `= {:a 1} {:b 1}`,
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
			name:    "top-level = rejects unnamed struct with non-Eq Fn field",
			code:    "anno id_int [Int] Int\ndefn id_int [x] x\n= {:f id_int} {:f id_int}",
			wantErr: "field :f of {:f (Fn [Int] Int)}",
		},
		{
			name:    "dot .= rejects unnamed struct with non-Eq Fn field",
			code:    "anno id_int [Int] Int\ndefn id_int [x] x\n{:f id_int}.= {:f id_int}",
			wantErr: "field :f of {:f (Fn [Int] Int)}",
		},
		{
			name:    "bound message rejects unnamed struct with non-Eq Fn field",
			code:    "anno id_int [Int] Int\ndefn id_int [x] x\nlet p {:f id_int}.=",
			wantErr: "field :f of {:f (Fn [Int] Int)}",
		},
		{
			name:    "bound struct message rejects wrong struct shape",
			code:    "let p {:x 1}.=\np {:y 1}",
			wantErr: "expected {:x Int}, got {:y Int}",
		},
		{
			name:    "top-level = rejects Fn values",
			code:    "anno id_int [Int] Int\ndefn id_int [x] x\n= id_int id_int",
			wantErr: "does not satisfy constraint (Eq (Fn [Int] Int))",
		},
		{
			name:    "top-level = rejects List of Fn",
			code:    "anno id_int [Int] Int\ndefn id_int [x] x\n= (list id_int) (list id_int)",
			wantErr: "does not satisfy constraint (Eq (Fn [Int] Int))",
		},
		{
			name:    "empty list .= List of Fn rejects non-Eq element type",
			code:    "anno id_int [Int] Int\ndefn id_int [x] x\n'().= (list id_int)",
			wantErr: "does not satisfy constraint (Eq (Fn [Int] Int))",
		},
		{
			name:    "Vec of Fn rejected",
			code:    "anno id_int [Int] Int\ndefn id_int [x] x\n= [id_int] [id_int]",
			wantErr: "does not satisfy constraint (Eq (Fn [Int] Int))",
		},
		{
			name:    "nominal type without impl Eq rejected by =",
			code:    "type Secret Int\n= (Secret 1) (Secret 1)",
			wantErr: "does not satisfy constraint (Eq Secret)",
		},
		{
			name:    "nominal type without impl Eq rejected by .=",
			code:    "type Secret Int\n(Secret 1).= (Secret 1)",
			wantErr: "Secret does not implement message '=' (protocol Eq)",
		},
		{
			name: "cross-nominal equality rejected even when both implement Eq",
			code: `
type MyInt Int
type YourInt Int
impl Eq MyInt
    msg = [a b]
        (unwrap a).= (unwrap b)
impl Eq YourInt
    msg = [a b]
        (unwrap a).= (unwrap b)
= (MyInt 1) (YourInt 1)
`,
			wantErr: "expected MyInt, got YourInt",
		},
		{
			name:    "distinct un-unified Int and Error rejected",
			code:    `= 1 (Error "e")`,
			wantErr: "expected Int, got (Result _ Str)",
		},
		{
			name:    "List of non-Eq nominal rejected",
			code:    "type Secret Int\n= (list (Secret 1)) (list (Secret 1))",
			wantErr: "does not satisfy constraint (Eq Secret)",
		},
		{
			name:    "Struct containing non-Eq nominal rejected",
			code:    "type Secret Int\n= {:s (Secret 1)} {:s (Secret 1)}",
			wantErr: "field :s of {:s Secret}",
		},
		{
			name:    "Some wrapping non-Eq nominal rejected",
			code:    "type Secret Int\n= (Some (Secret 1)) (Some (Secret 1))",
			wantErr: "does not satisfy constraint (Eq Secret)",
		},
		{
			name:    "Result of non-Eq nominal rejected",
			code:    "type Secret Int\nanno r_sec [Bool] (Result Secret Str)\ndefn r_sec [b]\n    if b (Ok (Secret 1)) (Error \"e\")\n= (r_sec true) (r_sec false)",
			wantErr: "does not satisfy constraint (Eq Secret)",
		},
		{
			name:    "Option of non-Eq nominal rejected",
			code:    "type Secret Int\nlet m (car (list (Secret 1)))\n= m None",
			wantErr: "does not satisfy constraint (Eq Secret)",
		},
		{
			name: "recursive union with non-Eq leaf rejected",
			code: `
alias Tree [a]
    Union a (List (Tree a))
anno bad [(Tree (Fn [Int] Int)) (Tree (Fn [Int] Int))] Bool
defn bad [t1 t2]
    = t1 t2
`,
			wantErr: "does not satisfy constraint (Eq",
		},
		{
			name: "HOF zip_with = rejects mismatched element types",
			code: `
anno zip_with [(Fn [a b] c) (List a) (List b)] (List c)
defn zip_with [f xs ys]
    '()
zip_with = (list 1 2) (list "a" "b")
`,
			wantErr: "expected Str, got Int",
		},
		{
			name: "HOF zip_with = rejects non-Eq element type",
			code: `
anno id_int [Int] Int
defn id_int [x] x
anno zip_with [(Fn [a b] c) (List a) (List b)] (List c)
defn zip_with [f xs ys]
    '()
zip_with = (list id_int) (list id_int)
`,
			wantErr: "does not satisfy constraint (Eq (Fn [Int] Int))",
		},
		{
			name: "bare existential Eq rejected for multi-position =",
			code: `
anno bad [Eq Eq] Bool
defn bad [x y]
    x.= y
`,
			wantErr: "cannot call multi-position protocol method Eq.= on existential protocol type Eq",
		},
		{
			name: "super-constraint Ord requires Eq on non-Eq nominal",
			code: `
type Secret Int
protocol Ord [a]
    where (Eq a)
    anno cmp [a a] Int
impl Ord Secret
    msg cmp [x y]
        0
`,
			wantErr: "impl Ord Secret requires (Eq Secret)",
		},
		{
			name:    "top-level = rejects 0 arguments",
			code:    `(=)`,
			wantErr: "expected at least 2 arguments, got 0",
		},
		{
			name:    "top-level = rejects 1 argument",
			code:    `(= 1)`,
			wantErr: "expected at least 2 arguments, got 1",
		},
		{
			name:    "top-level = rejects mismatched 3rd primitive argument",
			code:    `= 1 1 "a"`,
			wantErr: "argument 3: expected Int, got Str",
		},
		{
			name:    "top-level = rejects mismatched 3rd struct key",
			code:    `= {:a 1} {:a 1} {:b 1}`,
			wantErr: "expected {:a Int}, got {:b Int}",
		},
		{
			name:    "top-level = rejects non-Eq element introduced in 3rd variadic position",
			code:    "anno id_int [Int] Int\ndefn id_int [x] x\n= '() '() (list id_int)",
			wantErr: "does not satisfy constraint (Eq (Fn [Int] Int))",
		},
		{
			name: "HOF filter rejects bare = (requires 1-arg predicate, = needs at least 2)",
			code: `
anno filter [(Fn [a] Bool) (List a)] (List a)
defn filter [pred xs]
    '()
filter = (list 1 2)
`,
			wantErr: "expected function accepting 1 argument(s), got minimum 2",
		},
		{
			name: "duplicate built-in impl Eq Int rejected by coherence",
			code: `
impl Eq Int
    msg = [a b]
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
