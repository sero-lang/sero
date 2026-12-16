package evaluator

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
	"github.com/sero-lang/sero/typechecker"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDispatchAndStaticPipeline(t *testing.T) {
	t.Run("first-class functions and callbacks receive evaluated arguments", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		code := `
anno inc [Int] Int
defn inc [x]
    x.+ 1

anno apply_int [(Fn [Int] Int) Int] Int
defn apply_int [f x]
    f x

anno apply_bin [(Fn [Int Int] Int) Int Int] Int
defn apply_bin [f a b]
    f a b

anno get_inc [] (Fn [Int] Int)
defn get_inc []
    inc

def f inc
def g (get_inc)
(((f (1.+ 2)).+ (apply_int inc (10.+ 20))).+ (apply_bin Int.+ (2.+ 3) (4.+ 5))).+ (g 5)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		// f(3)=4, apply_int(inc, 30)=31, apply_bin(+, 5, 9)=14, g(5)=6 => 55
		assert.Equal(t, "55", val.String())
	})

	t.Run("defn exports to module.Exports", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		mod := ast.NewModule("math_test")

		code := `
anno double [Int] Int
defn double [x]
    x.+ x
`
		_, err := evalTestCode(t, env, mod, code)
		require.NoError(t, err)
		exported, ok := mod.Exports["double"]
		require.True(t, ok, "top-level defn should be exported to module.Exports")
		_, isFn := exported.(*ast.Fn)
		assert.True(t, isFn)
	})

	t.Run("lexical shadowing works across unified store", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		code := `
def x 100

anno use_shadow [Int] Int
defn use_shadow [x]
    x.+ 1

x.+ (use_shadow 5)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "106", val.String())
	})

	t.Run("variadic defn and 0-arg variadic builtins", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		code := `
anno head_or_zero [..Int] Int
defn head_or_zero [..xs]
    match (xs.first)
        None
            0
        (Some h)
            h

anno join_with_prefix [Str ..Str] Str
defn join_with_prefix [prefix ..parts]
    match (parts.first)
        (Some first)
            ":".join [prefix first]
        None
            prefix

",".join [((head_or_zero).to_str) ("".join []) ((head_or_zero 9 8 7).to_str) (join_with_prefix "tag" "a" "b") (join_with_prefix "empty")]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "0,,9,tag:a,empty", val.String())
	})

	t.Run("legacy global str, print, println, and concat builtins are removed in favor of ToStr, Str.join, and core/io", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		val, err := evalTestCode(t, env, nil, `"".join ["n=" (42.to_str)]`)
		require.NoError(t, err)
		assert.Equal(t, "n=42", val.String())
		assert.Equal(t, ast.AStrType, val.GetType())

		_, hasStr := env.Get("str")
		assert.False(t, hasStr)
		_, hasPrint := env.Get("print")
		assert.False(t, hasPrint)
		_, hasPrintln := env.Get("println")
		assert.False(t, hasPrintln)
		_, hasConcat := env.Get("concat")
		assert.False(t, hasConcat)

		_, err = evalTestCode(t, env, nil, `concat "a" "b"`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "Undeclared function concat")
	})

	t.Run("arity errors caught without panics", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		// anno vs defn arity mismatch
		_, err := evalTestCode(t, env, nil, "anno bad [Int Int] Int\ndefn bad [x]\n    x\n")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "parameter count mismatch")

		// explicit 0-arg call to 2-arg function
		_, err = evalTestCode(t, env, nil, "anno add2 [Int Int] Int\ndefn add2 [a b]\n    a.+ b\n(add2)\n")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expected 2 arguments, got 0")
	})

	t.Run("static check rejects uncalled bad defn and leaves env untouched", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		code := `
def sentinel 123
anno broken [Int] Str
defn broken [x]
    x.+ 1
`
		_, err := evalTestCode(t, env, nil, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "return type mismatch")

		// Transactional guarantee: sentinel was never committed to runtime env
		_, exists := env.Get("sentinel")
		assert.False(t, exists, "failed Phase 2 check must not commit bindings to runtime env")
	})

	t.Run("non-mutation guarantees: MyInt tag preserved and fresh struct per call", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		code := `
type MyInt Int
def num (MyInt 10)
def sum ((unwrap num).+ 5)

anno expect_myint [MyInt] Int
defn expect_myint [m]
    (unwrap m).+ 0

struct Box {:val Int}
anno make_box [Int] Box
defn make_box [v]
    Box {:val v}

def b1 (make_box 1)
def b2 (make_box 2)
((sum.+ (expect_myint num)).+ (b1 :val)).+ (b2 :val)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		// sum=15, expect_myint(num)=10 (proves MyInt tag was NOT clobbered by + num 5), b1=1, b2=2 => 28
		assert.Equal(t, "28", val.String())
	})

	t.Run("FnType.AssertType validates callable values directly", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)

		_, err := evalTestCode(t, env, nil, "anno add1 [Int] Int\ndefn add1 [x]\n    x.+ 1\n")
		require.NoError(t, err)

		add1Node, ok := env.Get("add1")
		require.True(t, ok)

		intToInt := &ast.FnType{Args: []ast.TypeAsserter{ast.AIntType}, ReturnType: ast.AIntType}
		strToStr := &ast.FnType{Args: []ast.TypeAsserter{ast.AStrType}, ReturnType: ast.AStrType}

		_, err = intToInt.AssertType(add1Node)
		assert.NoError(t, err)
		_, err = strToStr.AssertType(add1Node)
		assert.Error(t, err)
	})
}

func BenchmarkProtocolDispatch(b *testing.B) {
	env := ast.NewEnvironment()
	if _, err := LoadBuiltins(env); err != nil {
		b.Fatal(err)
	}
	setup := `
protocol Printable [a]
    anno show [a] Str

impl Printable Int
    defn show [n]
        n.to_str

impl Printable Str
    defn show [s]
        s
`
	p := parser.NewParser(setup)
	p.Parse()
	if _, err := Eval(p.Program, env, nil); err != nil {
		b.Fatal(err)
	}

	callP := parser.NewParser(`42.show`)
	callP.Parse()
	expanded, err := MacroExpand(callP.Program, env, nil)
	if err != nil {
		b.Fatal(err)
	}
	lowered, _, err := typechecker.New(LoadModule).Check(expanded, typechecker.FromEnv(env))
	if err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := EvalExpanded(lowered, env, nil); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCarCdrLargeList(b *testing.B) {
	env := ast.NewEnvironment()
	if _, err := LoadBuiltins(env); err != nil {
		b.Fatal(err)
	}
	elems := make([]ast.Node, 2000)
	for i := range elems {
		elems[i] = &ast.Number{Value: int64(i), Type: ast.AIntType}
	}
	env.Set("big_list", &ast.List{Value: elems, Type: ast.AListType})

	callP := parser.NewParser(`(big_list.rest).first`)
	callP.Parse()
	expanded, err := MacroExpand(callP.Program, env, nil)
	if err != nil {
		b.Fatal(err)
	}
	lowered, _, err := typechecker.New(LoadModule).Check(expanded, typechecker.FromEnv(env))
	if err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := EvalExpanded(lowered, env, nil); err != nil {
			b.Fatal(err)
		}
	}
}
