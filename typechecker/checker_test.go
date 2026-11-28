package typechecker

import (
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/parser"
	"github.com/sero-lang/lm/tokens"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestTypeEnv() *TypeEnv {
	env := NewTypeEnv()
	// Register core builtin signatures for standalone typechecker tests
	env.SetReplace("+", Binding{
		Kind: BindValue,
		Type: &ast.FnType{
			Args:       []ast.TypeAsserter{&ast.VariadicType{ElementType: ast.AIntType}},
			ReturnType: ast.AIntType,
		},
	})
	env.SetReplace("concat", Binding{
		Kind: BindValue,
		Type: &ast.FnType{
			Args:       []ast.TypeAsserter{&ast.VariadicType{ElementType: ast.AStrType}},
			ReturnType: ast.AStrType,
		},
	})
	env.SetReplace("str", Binding{
		Kind: BindValue,
		Type: &ast.FnType{
			Args:       []ast.TypeAsserter{&ast.VariadicType{ElementType: ast.ExpType}},
			ReturnType: ast.AStrType,
		},
	})
	env.SetReplace("=", Binding{
		Kind: BindValue,
		Type: &ast.FnType{
			Args:       []ast.TypeAsserter{ast.ExpType, ast.ExpType},
			ReturnType: ast.ABoolType,
		},
	})
	env.SetReplace("println", Binding{
		Kind: BindValue,
		Type: &ast.FnType{
			Args:       []ast.TypeAsserter{&ast.VariadicType{ElementType: ast.ExpType}},
			ReturnType: ast.ANilType,
		},
	})
	// Also register Maybe and Result parameterized types
	maybeTF := &ast.TypeFn{
		Token: &tokens.Token{Literal: "type"},
		Name:  &ast.Symbol{Value: "Maybe"},
		Args:  []*ast.Symbol{{Value: "t"}},
		Body: &ast.List{
			Value: []ast.Node{
				&ast.Symbol{Value: "Union", Token: &tokens.Token{Literal: "Union"}},
				&ast.Symbol{Value: "Nil", Token: &tokens.Token{Literal: "Nil"}},
				&ast.Symbol{Value: "t", Token: &tokens.Token{Literal: "t"}},
			},
		},
	}
	resultTF := &ast.TypeFn{
		Token: &tokens.Token{Literal: "type"},
		Name:  &ast.Symbol{Value: "Result"},
		Args:  []*ast.Symbol{{Value: "e"}, {Value: "t"}},
		Body: &ast.List{
			Value: []ast.Node{
				&ast.Symbol{Value: "Union", Token: &tokens.Token{Literal: "Union"}},
				&ast.Symbol{Value: "e", Token: &tokens.Token{Literal: "e"}},
				&ast.Symbol{Value: "t", Token: &tokens.Token{Literal: "t"}},
			},
		},
	}
	env.SetReplace("Maybe", Binding{Kind: BindTypeFn, Def: maybeTF})
	env.SetReplace("Result", Binding{Kind: BindTypeFn, Def: resultTF})
	return env
}

func checkCode(t *testing.T, code string) (ast.TypeAsserter, error) {
	t.Helper()
	return checkParsedWithEnv(t, code, newTestTypeEnv())
}

func checkParsedWithEnv(t *testing.T, code string, env *TypeEnv) (ast.TypeAsserter, error) {
	t.Helper()
	p := parser.NewParser(code)
	p.Parse()
	require.Empty(t, p.Errors, "parse errors: %v", p.Errors)
	return New(nil).Check(p.Program, env)
}

func TestStaticCheckerCatchesUncalledDefnAndReturnErrors(t *testing.T) {
	t.Run("uncalled defn body error caught statically", func(t *testing.T) {
		code := `
anno bad [Int] Int
defn bad [x]
    + x "not-an-int"
`
		_, err := checkCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expected Int, got Str")
	})

	t.Run("defn return type mismatch caught statically", func(t *testing.T) {
		code := `
anno greet [Str] Int
defn greet [name]
    concat "hi " name
`
		_, err := checkCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "return type mismatch: expected Int, got Str")
	})

	t.Run("dead if branch error caught statically", func(t *testing.T) {
		code := `
if true 42 (+ 1 "boom")
`
		_, err := checkCode(t, code)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expected Int, got Str")
	})

	t.Run("if branches returning Result Err Str pass; un-matched Result fails as Str", func(t *testing.T) {
		good := `
type Err Str
anno fetch [Str] (Result Err Str)
defn fetch [k]
    if (= k "ok") "data" (Err "fail")
fetch "ok"
`
		typ, err := checkCode(t, good)
		require.NoError(t, err)
		assert.Equal(t, "(Union Err Str)", ast.TypeName(typ))

		bad := `
type Err Str
anno fetch [Str] (Result Err Str)
defn fetch [k]
    if (= k "ok") "data" (Err "fail")
concat "res: " (fetch "ok")
`
		_, err = checkCode(t, bad)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expected Str, got (Union Err Str)")
	})

	t.Run("recursive defn checks cleanly", func(t *testing.T) {
		code := `
anno countup [Int] Int
defn countup [n]
    if (= n 10) n (countup (+ n 1))
countup 5
`
		typ, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(typ))
	})

	t.Run("duplicate defn and duplicate unconsumed anno fail", func(t *testing.T) {
		dupDefn := `
anno f [Int] Int
defn f [x]
    x
anno f [Str] Str
defn f [x]
    x
`
		_, err := checkCode(t, dupDefn)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "redefinition of 'f'")

		dupAnno := `
anno g [Int] Int
anno g [Str] Str
`
		_, err = checkCode(t, dupAnno)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "duplicate unconsumed annotation")
	})

	t.Run("struct getter and setter field validation", func(t *testing.T) {
		unknownField := `
type User {:name Str :age Int}
let u (User {:name "Alice" :age 30})
u :missing
`
		_, err := checkCode(t, unknownField)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "field :missing does not exist")

		wrongSetterType := `
type User {:name Str :age Int}
let u (User {:name "Alice" :age 30})
u :age "thirty"
`
		_, err = checkCode(t, wrongSetterType)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "field :age: expected Int, got Str")
	})

	t.Run("higher-order function signature checking", func(t *testing.T) {
		good := `
anno apply_int [(Fn [Int] Int) Int] Int
defn apply_int [f x]
    f x

anno inc [Int] Int
defn inc [n]
    + n 1

apply_int inc 41
`
		typ, err := checkCode(t, good)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(typ))

		bad := `
anno apply_int [(Fn [Int] Int) Int] Int
defn apply_int [f x]
    f x

anno to_str [Int] Str
defn to_str [n]
    str n

apply_int to_str 41
`
		_, err = checkCode(t, bad)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "argument 1: expected (Fn [Int] Int), got (Fn [Int] Str)")
	})

	t.Run("match vector destructuring and narrowing", func(t *testing.T) {
		code := `
let pair [10 "ten"]
match pair
    [n s]
        concat s ": " (str (+ n 1))
`
		typ, err := checkCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "Str", ast.TypeName(typ))
	})
}
