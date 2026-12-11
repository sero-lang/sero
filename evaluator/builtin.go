package evaluator

import (
	"fmt"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
)

func Concat(params *ast.List) (ast.Node, error) {
	final := &ast.String{Value: "", Type: ast.AStrType}
	for _, node := range ast.Car(params).(*ast.List).Value {
		val, ok := node.(*ast.String)
		if !ok {
			return nil, &EvalError{
				ErrorMsg: "expected a string",
				Token:    node.GetToken(),
			}
		}
		final.Value += val.Value
	}
	return final, nil
}

func stringifyNodes(nodes []ast.Node) *ast.String {
	final := &ast.String{Value: "", Type: ast.AStrType}
	for _, node := range nodes {
		final.Value += node.String()
	}
	return final
}

func Str(l *ast.List) (ast.Node, error) {
	return stringifyNodes(ast.Car(l).(*ast.List).Value), nil
}

func Print(l *ast.List) (ast.Node, error) {
	fmt.Fprint(currentStdout(), stringifyNodes(ast.Car(l).(*ast.List).Value).Value)
	return ast.NilValue(), nil
}

func Println(l *ast.List) (ast.Node, error) {
	fmt.Fprintln(currentStdout(), stringifyNodes(ast.Car(l).(*ast.List).Value).Value)
	return ast.NilValue(), nil
}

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
	env.RegisterBuiltinMethods("List", ast.NewBuiltinListMethods(builtinListHandlers()))
	env.RegisterBuiltinMethods("Vec", ast.NewBuiltinVecMethods(builtinVecHandlers()))
	env.RegisterBuiltinMethods("Str", ast.NewBuiltinStrMethods(builtinStrHandlers()))
	env.RegisterBuiltinMethods("Int", ast.NewBuiltinIntMethods(builtinIntHandlers()))
	env.RegisterBuiltinMethods("Bool", ast.NewBuiltinBoolMethods(builtinBoolHandlers()))
	env.RegisterBuiltinMethods("Symbol", ast.NewBuiltinSymbolMethods(builtinSymbolHandlers()))
	env.RegisterBuiltinMethods("Keyword", ast.NewBuiltinKeywordMethods(builtinKeywordHandlers()))
	env.RegisterBuiltinMethods("Struct", ast.NewBuiltinStructMethods(builtinStructHandlers()))
	env.RegisterBuiltinMethods("Option", ast.NewBuiltinOptionMethods(builtinOptionHandlers()))
	env.RegisterBuiltinMethods("Result", ast.NewBuiltinResultMethods(builtinResultHandlers()))
	env.RegisterBuiltinMethods("Scope", ast.NewBuiltinScopeMethods(builtinScopeHandlers()))
	env.RegisterBuiltinMethods("Task", ast.NewBuiltinTaskMethods(builtinTaskHandlers()))
	env.RegisterBuiltinMethods("Chan", ast.NewBuiltinChanMethods(builtinChanHandlers()))

	env.Set("=", &ast.BuiltIn{
		Token:     &tokens.Token{Type: "builtin", Literal: "="},
		CtxEvalFn: evalEqBuiltin(eqProto),
		Type:      ast.NewBuiltinEqFnType(eqProto),
	})
	// string
	// type concat (Fn [..Str] Str)
	env.Set("concat", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "concat"},
		EvalFn: Concat,
		Type: &ast.FnType{
			Args: []ast.TypeAsserter{
				&ast.VariadicType{
					Token:       &tokens.Token{Literal: ".."},
					ElementType: ast.AStrType,
				},
			},
			ReturnType: ast.AStrType,
		},
	})
	env.Set("str", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "str"},
		EvalFn: Str,
		Type: &ast.FnType{
			Args: []ast.TypeAsserter{
				&ast.VariadicType{
					Token:       &tokens.Token{Literal: ".."},
					ElementType: ast.AAnyType,
				},
			},
			ReturnType: ast.AStrType,
		},
	})
	env.Set("print", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "print"},
		EvalFn: Print,
		Type: &ast.FnType{
			Args: []ast.TypeAsserter{
				&ast.VariadicType{
					Token:       &tokens.Token{Literal: ".."},
					ElementType: ast.AAnyType,
				},
			},
			ReturnType: ast.ANilType,
		},
	})
	env.Set("println", &ast.BuiltIn{
		Token: &tokens.Token{Type: "builtin", Literal: "println"},
		Type: &ast.FnType{
			Args: []ast.TypeAsserter{
				&ast.VariadicType{
					Token:       &tokens.Token{Literal: ".."},
					ElementType: ast.AAnyType,
				},
			},
			ReturnType: ast.ANilType,
		},
		EvalFn: Println,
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
			Args:       []ast.TypeAsserter{ast.AAnyType},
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
	return env, nil
}
