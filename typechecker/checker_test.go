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
			Args:       []ast.TypeAsserter{&ast.VariadicType{ElementType: ast.AAnyType}},
			ReturnType: ast.AStrType,
		},
	})
	eqProto := env.BuiltinEqProtocol()
	env.SetReplace("=", Binding{
		Kind: BindValue,
		Type: ast.NewBuiltinEqFnType(eqProto),
	})
	env.SetReplace("println", Binding{
		Kind: BindValue,
		Type: &ast.FnType{
			Args:       []ast.TypeAsserter{&ast.VariadicType{ElementType: ast.AAnyType}},
			ReturnType: ast.ANilType,
		},
	})
	locLineKey := &ast.Keyword{Token: &tokens.Token{Type: tokens.KEYWORD, Literal: ":line"}, Value: ":line", Type: ast.AKeywordType}
	locColKey := &ast.Keyword{Token: &tokens.Token{Type: tokens.KEYWORD, Literal: ":col"}, Value: ":col", Type: ast.AKeywordType}
	env.SetReplace("source_loc", Binding{
		Kind: BindValue,
		Type: &ast.FnType{
			Args: []ast.TypeAsserter{ast.AAnyType},
			ReturnType: &ast.StructType{
				Token: &tokens.Token{Literal: "Struct"},
				Entries: map[string]*ast.FieldType{
					":line": {Field: locLineKey, Type: ast.AIntType},
					":col":  {Field: locColKey, Type: ast.AIntType},
				},
			},
		},
	})
	env.SetReplace("gensym", Binding{
		Kind: BindValue,
		Type: &ast.FnType{
			Args:       []ast.TypeAsserter{ast.AStrType},
			ReturnType: ast.ASymbolType,
		},
	})
	// Register Maybe, Err, and Result matching core/types.x
	tvT := &ast.TypeVar{Token: &tokens.Token{Literal: "t"}, Name: "t"}
	tvE := &ast.TypeVar{Token: &tokens.Token{Literal: "e"}, Name: "e"}
	maybeAlias := &ast.TypeAlias{
		Token:      &tokens.Token{Literal: "alias"},
		Name:       &ast.Symbol{Value: "Maybe"},
		TypeParams: []string{"t"},
		Resolved:   &ast.Union{Token: &tokens.Token{Literal: "Union"}, Variants: []ast.TypeAsserter{ast.ANilType, tvT}},
	}
	errDef := &ast.NominalDef{
		Token:      &tokens.Token{Literal: "type"},
		Name:       &ast.Symbol{Value: "Err"},
		TypeParams: []string{"e"},
		Body:       tvE,
	}
	resultAlias := &ast.TypeAlias{
		Token:      &tokens.Token{Literal: "alias"},
		Name:       &ast.Symbol{Value: "Result"},
		TypeParams: []string{"e", "t"},
		Resolved: &ast.Union{
			Token: &tokens.Token{Literal: "Union"},
			Variants: []ast.TypeAsserter{
				&ast.NominalType{Def: errDef, TypeArgs: []ast.TypeAsserter{tvE}},
				tvT,
			},
		},
	}
	env.SetReplace("Maybe", Binding{Kind: BindAlias, Def: maybeAlias})
	env.SetReplace("Err", Binding{Kind: BindNominalDef, Def: errDef})
	env.SetReplace("Result", Binding{Kind: BindAlias, Def: resultAlias})

	// Register Eq impl rule for Err matching core/types.x
	eqPF := eqProto.Fns["="]
	errType := &ast.NominalType{Def: errDef, TypeArgs: []ast.TypeAsserter{tvE}}
	errConstraint := &ast.TypeConstraint{ProtocolName: "Eq", Protocol: eqProto, Args: []ast.TypeAsserter{tvE}}
	errSig := &ast.FnType{TypeParams: []string{"e"}, Constraints: []*ast.TypeConstraint{errConstraint}, Args: []ast.TypeAsserter{errType, errType}, ReturnType: ast.ABoolType}
	_ = eqPF.AddImpl(eqPF.BuildProtocolImpl(nil, errSig))
	eqProto.RegisterImplRule([]string{"e"}, []ast.TypeAsserter{errType}, []*ast.TypeConstraint{errConstraint})
	errDef.RegisterProtocolFn("=", eqPF)

	// Register Empty protocol + impl Empty (Vec a) matching core/vec.x
	emptyTok := &tokens.Token{Type: "builtin", Literal: "Empty"}
	emptyMethodTok := &tokens.Token{Type: "builtin", Literal: "empty?"}
	tvEmpty := &ast.TypeVar{Token: &tokens.Token{Literal: "a"}, Name: "a"}
	emptyParamSym := &ast.Symbol{Token: &tokens.Token{Literal: "a"}, Value: "a", Type: ast.ASymbolType}
	emptySpec := &ast.ProtocolMethodSpec{
		Name:            "empty?",
		RawArgs:         &ast.Vector{Token: emptyMethodTok, Value: []ast.Node{emptyParamSym}, Type: ast.AVecType},
		RawReturn:       &ast.Symbol{Token: emptyMethodTok, Value: "Bool", Type: ast.ASymbolType},
		DispatchIndices: []int{0},
		MinArity:        1,
	}
	emptyProto := &ast.Protocol{
		Token:        emptyTok,
		Name:         &ast.Symbol{Token: emptyTok, Value: "Empty", Type: ast.ASymbolType},
		TypeParams:   []*ast.Symbol{emptyParamSym},
		MethodList:   []*ast.ProtocolMethodSpec{emptySpec},
		Methods:      map[string]*ast.ProtocolMethodSpec{"empty?": emptySpec},
		Fns:          make(map[string]*ast.ProtocolFn, 1),
		ExactTypes:   make(map[string]bool),
		ImplTypeKeys: make(map[string]bool),
	}
	emptyPF := ast.NewProtocolFn(emptyMethodTok, emptyProto, emptySpec)
	emptyProto.Fns["empty?"] = emptyPF
	vecEmptyType := &ast.VecType{Token: emptyTok, ElementType: tvEmpty}
	emptyVecSig := &ast.FnType{
		Token:      emptyMethodTok,
		TypeParams: []string{"a"},
		Args:       []ast.TypeAsserter{vecEmptyType},
		ReturnType: ast.ABoolType,
	}
	_ = emptyPF.AddImpl(emptyPF.BuildProtocolImpl(nil, emptyVecSig))
	emptyProto.RegisterImplRule([]string{"a"}, []ast.TypeAsserter{vecEmptyType}, nil)
	env.MarkLocalProtocol(emptyProto)
	env.SetReplace("Empty", Binding{Kind: BindProtocol, Type: emptyProto, Def: emptyProto})
	env.RegisterProtocol(emptyProto)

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

	t.Run("if branches returning Result Str Str pass; un-matched Result fails as Str", func(t *testing.T) {
		good := `
anno fetch [Str] (Result Str Str)
defn fetch [k]
    if (= k "ok") "data" (Err "fail")
fetch "ok"
`
		typ, err := checkCode(t, good)
		require.NoError(t, err)
		assert.Equal(t, "(Union (Err Str) Str)", ast.TypeName(typ))

		bad := `
anno fetch [Str] (Result Str Str)
defn fetch [k]
    if (= k "ok") "data" (Err "fail")
concat "res: " (fetch "ok")
`
		_, err = checkCode(t, bad)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expected Str, got (Union (Err Str) Str)")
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
struct User {:name Str :age Int}
let u (User {:name "Alice" :age 30})
u :missing
`
		_, err := checkCode(t, unknownField)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "field :missing does not exist on User")

		wrongSetterType := `
struct User {:name Str :age Int}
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

	t.Run("keyword literal and match pattern checking", func(t *testing.T) {
		good := `
anno describe_kw [Keyword] Str
defn describe_kw [k]
    match k
        :ok
            "good"
        :err
            "bad"
        _
            "other"
describe_kw :ok
`
		typ, err := checkCode(t, good)
		require.NoError(t, err)
		assert.Equal(t, "Str", ast.TypeName(typ))

		bad := `
let n 42
match n
    :ok
        "oops"
`
		_, err = checkCode(t, bad)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "match literal of type Keyword cannot match target of type Int")
	})
}
