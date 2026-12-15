package evaluator

import (
	"fmt"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

func Add(l *ast.List) (ast.Node, error) {
	final := &ast.Number{Value: 0, Type: ast.AIntType}
	for _, node := range ast.Car(l).(*ast.List).Value {
		val, ok := node.(*ast.Number)
		if !ok {
			return nil, &EvalError{
				ErrorMsg: "expected a number",
				Token:    node.GetToken(),
			}
		}
		final.Value += val.Value
	}
	return final, nil
}

func sourceLocStructType() *ast.StructType {
	lineKey := &ast.Keyword{Token: &tokens.Token{Type: tokens.KEYWORD, Literal: ":line"}, Value: ":line", Type: ast.AKeywordType}
	colKey := &ast.Keyword{Token: &tokens.Token{Type: tokens.KEYWORD, Literal: ":col"}, Value: ":col", Type: ast.AKeywordType}
	return &ast.StructType{
		Token: &tokens.Token{Literal: "Struct"},
		Entries: map[string]*ast.FieldType{
			":line": {Field: lineKey, Type: ast.AIntType},
			":col":  {Field: colKey, Type: ast.AIntType},
		},
	}
}

// SourceLoc returns `{:line Int :col Int}` for an AST node's source token
// (unwrapping INDENT and zero-token synthetic lists to their head element).
func SourceLoc(l *ast.List) (ast.Node, error) {
	node := ast.Car(l)
	tok := nodeToken(node, nil)
	var line, col int64
	if tok != nil {
		line = int64(tok.Line)
		col = int64(tok.Col)
	}
	lineKey := &ast.Keyword{Token: &tokens.Token{Type: tokens.KEYWORD, Literal: ":line"}, Value: ":line", Type: ast.AKeywordType}
	colKey := &ast.Keyword{Token: &tokens.Token{Type: tokens.KEYWORD, Literal: ":col"}, Value: ":col", Type: ast.AKeywordType}
	return &ast.Struct{
		Token: &tokens.Token{Type: tokens.STRUCT, Literal: "{}"},
		Entries: map[string]*ast.StructField{
			":line": {
				Key:   lineKey,
				Value: &ast.Number{Token: &tokens.Token{Type: tokens.INT, Literal: fmt.Sprintf("%d", line)}, Value: line, Type: ast.AIntType},
			},
			":col": {
				Key:   colKey,
				Value: &ast.Number{Token: &tokens.Token{Type: tokens.INT, Literal: fmt.Sprintf("%d", col)}, Value: col, Type: ast.AIntType},
			},
		},
		Type: sourceLocStructType(),
	}, nil
}

func LoadBuiltins(env *ast.Environment) (*ast.Environment, error) {
	// to prevent circular initialization
	ast.ConnectCircularReferences()

	eqProto := ast.NewBuiltinEqProtocol(builtinEqHandlers())
	env.Set("Eq", eqProto)
	env.RegisterProtocol(eqProto)
	toStrProto := ast.NewBuiltinToStrProtocol(builtinToStrHandlers())
	env.Set("ToStr", toStrProto)
	env.RegisterProtocol(toStrProto)
	ordProto := ast.NewBuiltinOrdProtocol(eqProto, builtinOrdHandlers())
	env.Set("Ord", ordProto)
	env.RegisterProtocol(ordProto)
	hashProto := ast.NewBuiltinHashProtocol(eqProto, builtinHashHandlers())
	env.Set("Hash", hashProto)
	env.RegisterProtocol(hashProto)
	env.RegisterBuiltinMethods("List", ast.NewBuiltinListMethods(builtinListHandlers()))
	env.RegisterBuiltinMethods("Vec", ast.NewBuiltinVecMethods(ordProto, builtinVecHandlers()))
	env.RegisterBuiltinMethods("Map", ast.NewBuiltinMapMethods(hashProto, builtinMapHandlers()))
	env.RegisterBuiltinMethods("Str", ast.NewBuiltinStrMethods(builtinStrHandlers()))
	env.RegisterBuiltinMethods("Bytes", ast.NewBuiltinBytesMethods(builtinBytesHandlers()))
	env.RegisterBuiltinMethods("Utf8Error", ast.NewBuiltinUtf8ErrorMethods(builtinUtf8ErrorHandlers()))
	env.RegisterBuiltinMethods("Int", ast.NewBuiltinIntMethods(builtinIntHandlers()))
	env.RegisterBuiltinMethods("Float", ast.NewBuiltinFloatMethods(builtinFloatHandlers()))
	env.RegisterBuiltinMethods("Bool", ast.NewBuiltinBoolMethods(builtinBoolHandlers()))
	env.RegisterBuiltinMethods("Symbol", ast.NewBuiltinSymbolMethods(builtinSymbolHandlers()))
	env.RegisterBuiltinMethods("Keyword", ast.NewBuiltinKeywordMethods(builtinKeywordHandlers()))
	env.RegisterBuiltinMethods("Struct", ast.NewBuiltinStructMethods(builtinStructHandlers()))
	env.RegisterBuiltinMethods("Option", ast.NewBuiltinOptionMethods(builtinOptionHandlers()))
	env.RegisterBuiltinMethods("Result", ast.NewBuiltinResultMethods(builtinResultHandlers()))
	env.RegisterBuiltinMethods("Scope", ast.NewBuiltinScopeMethods(builtinScopeHandlers()))
	env.RegisterBuiltinMethods("Task", ast.NewBuiltinTaskMethods(builtinTaskHandlers()))
	env.RegisterBuiltinMethods("Chan", ast.NewBuiltinChanMethods(builtinChanHandlers()))
	env.RegisterBuiltinMethods("Atom", ast.NewBuiltinAtomMethods(builtinAtomHandlers()))

	env.Set("=", &ast.BuiltIn{
		Token:     &tokens.Token{Type: "builtin", Literal: "="},
		CtxEvalFn: evalEqBuiltin(eqProto),
		Type:      ast.NewBuiltinEqFnType(eqProto),
	})
	// match
	env.Set("+", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "+"},
		EvalFn: Add,
		Type: &ast.FnType{
			Args: []ast.TypeAsserter{
				&ast.VariadicType{
					Token:       &tokens.Token{Literal: ".."},
					ElementType: ast.AIntType,
				},
			},
			ReturnType: ast.AIntType,
		},
	})
	env.Set("source_loc", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "source_loc"},
		EvalFn: SourceLoc,
		Type: &ast.FnType{
			Args:       []ast.TypeAsserter{ast.ExpType},
			ReturnType: sourceLocStructType(),
		},
	})
	env.Set("gensym", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "gensym"},
		EvalFn: Gensym,
		Type: &ast.FnType{
			Args:       []ast.TypeAsserter{ast.AStrType},
			ReturnType: ast.ASymbolType,
		},
	})
	env.Set("bytes", &ast.BuiltIn{
		Token:     &tokens.Token{Type: "builtin", Literal: "bytes"},
		EnvEvalFn: bytesBuiltin,
		Type: &ast.FnType{
			Args: []ast.TypeAsserter{
				&ast.VecType{Token: &tokens.Token{Type: "builtin", Literal: "Vec"}, ElementType: ast.AIntType},
			},
			ReturnType: ast.ResultOf(ast.ABytesType, ast.AStrType),
		},
	})
	env.Set("hash_combine", &ast.BuiltIn{
		Token:     &tokens.Token{Type: "builtin", Literal: "hash_combine"},
		EnvEvalFn: hashCombineBuiltin,
		Type: &ast.FnType{
			Args:       []ast.TypeAsserter{ast.AIntType, ast.AIntType},
			ReturnType: ast.AIntType,
		},
	})
	return env, nil
}
