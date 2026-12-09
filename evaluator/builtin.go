package evaluator

import (
	"fmt"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
)

type Reducer func(ast.Node, ast.Node) ast.Node

func appendList(list ast.Node, item ast.Node) (ast.Node, error) {
	// fmt.Println("-------->", list, item)
	l, ok := list.(*ast.List)
	if !ok {
		return nil, &EvalError{
			ErrorMsg: "expected a list",
			Token:    item.GetToken(),
		}
	}
	i, ok := item.(*ast.List)
	if !ok {
		return nil, &EvalError{
			ErrorMsg: "expected a list",
			Token:    item.GetToken(),
		}
	}
	l.Value = append(l.Value, i.Value...)
	return l, nil
}

func Append(l *ast.List) (ast.Node, error) {
	firstNode := ast.Car(l)
	firstParam, ok := firstNode.(*ast.List)
	if !ok {
		return nil, fmt.Errorf("expected error")
	}
	final := &ast.List{Type: ast.AListType}
	for _, node := range firstParam.Value {
		el, ok := node.(*ast.List)
		if !ok {
			return nil, &EvalError{
				ErrorMsg: "expected a list",
				Token:    node.GetToken(),
			}
		}

		final.Value = append(final.Value, el.Value...)
	}
	return final, nil
}

// func Add(params *ast.List, env *ast.Environment) (ast.Node, error) {
// return evalReduce(ast.Add, params, &ast.Number{Value: 0})
// }

// func Sub(params *ast.List, env *ast.Environment) (ast.Node, error) {
// 	val, err := Eval(ast.Car(params), env, nil)
// 	if err != nil {
// 		return nil, err
// 	}
// 	return evalReduce(ast.Sub, ast.Cdr(params), val)
// }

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

func evalReduce(reducer Reducer, list *ast.List, start ast.Node) (ast.Node, error) {
	acc := start
	for _, node := range list.Value {
		acc = reducer(acc, node)
	}
	return acc, nil
}

func Car(l *ast.List) (ast.Node, error) {
	first := ast.Car(l).(*ast.List)
	if len(first.Value) == 0 {
		return ast.NoneValue(), nil
	}
	return ast.SomeValue(first.Value[0]), nil
}

func Cdr(l *ast.List) (ast.Node, error) {
	first := ast.Car(l).(*ast.List)
	return ast.Cdr(first), nil
}

func Cons(l *ast.List) (ast.Node, error) {
	return ast.Cons(ast.Car(l), ast.Car(ast.Cdr(l)).(*ast.List)), nil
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

	tvA := &ast.TypeVar{Token: &tokens.Token{Literal: "a"}, Name: "a"}
	listOfA := &ast.ListType{Token: &tokens.Token{Literal: "List"}, ElementType: tvA}
	optOfA := ast.OptionOf(tvA)

	env.Set("append", &ast.BuiltIn{
		Token: &tokens.Token{Type: "builtin", Literal: "append"},
		Type: &ast.FnType{
			TypeParams: []string{"a"},
			Args: []ast.TypeAsserter{
				&ast.VariadicType{
					Token:       &tokens.Token{Literal: ".."},
					ElementType: listOfA,
				},
			},
			ReturnType: listOfA,
		},
		EvalFn: Append,
	})
	eqProto := ast.NewBuiltinEqProtocol(builtinEqHandlers())
	env.Set("Eq", eqProto)
	env.RegisterProtocol(eqProto)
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
	// list
	env.Set("car", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "car"},
		EvalFn: Car,
		Type: &ast.FnType{
			TypeParams: []string{"a"},
			Args:       []ast.TypeAsserter{listOfA},
			ReturnType: optOfA,
		},
	})
	env.Set("cdr", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "cdr"},
		EvalFn: Cdr,
		Type: &ast.FnType{
			TypeParams: []string{"a"},
			Args:       []ast.TypeAsserter{listOfA},
			ReturnType: listOfA,
		},
	})
	env.Set("cons", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "cons"},
		EvalFn: Cons,
		Type: &ast.FnType{
			TypeParams: []string{"a"},
			Args:       []ast.TypeAsserter{tvA, listOfA},
			ReturnType: listOfA,
		},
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
