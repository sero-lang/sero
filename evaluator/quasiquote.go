package evaluator

import (
	"fmt"
	"sort"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

var (
	qqBuildVecBuiltin = &ast.BuiltIn{
		Token: &tokens.Token{Type: "builtin", Literal: "__qq_vec"},
		EnvEvalFn: func(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
			elems := make([]ast.Node, len(args))
			copy(elems, args)
			return &ast.Vector{
				Token: &tokens.Token{Type: tokens.LBRACKET, Literal: tokens.LBRACKET},
				Value: elems,
				Type:  ast.AVecType,
			}, nil
		},
	}

	qqSpliceVecBuiltin = &ast.BuiltIn{
		Token: &tokens.Token{Type: "builtin", Literal: "__qq_vec_splice"},
		EnvEvalFn: func(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
			elems := make([]ast.Node, 0, len(args))
			for _, arg := range args {
				switch seq := arg.(type) {
				case *ast.List:
					elems = append(elems, seq.Value...)
				case *ast.Vector:
					elems = append(elems, seq.Value...)
				default:
					return nil, &EvalError{
						Token:    arg.GetToken(),
						ErrorMsg: fmt.Sprintf("unquote-splicing in vector requires a List or Vec, got %s", ast.DescribeValueType(arg)),
					}
				}
			}
			return &ast.Vector{
				Token: &tokens.Token{Type: tokens.LBRACKET, Literal: tokens.LBRACKET},
				Value: elems,
				Type:  ast.AVecType,
			}, nil
		},
	}

	qqSpliceListBuiltin = &ast.BuiltIn{
		Token: &tokens.Token{Type: "builtin", Literal: "__qq_list_splice"},
		EnvEvalFn: func(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
			elems := make([]ast.Node, 0, len(args))
			for _, arg := range args {
				seq, ok := arg.(*ast.List)
				if !ok {
					return nil, &EvalError{
						Token:    arg.GetToken(),
						ErrorMsg: fmt.Sprintf("unquote-splicing in list requires a List, got %s", ast.DescribeValueType(arg)),
					}
				}
				elems = append(elems, seq.Value...)
			}
			return &ast.List{
				Token: tokens.Token{Type: tokens.LPAREN, Literal: tokens.LPAREN},
				Value: elems,
				Type:  ast.AListType,
			}, nil
		},
	}

	qqBuildStructBuiltin = &ast.BuiltIn{
		Token: &tokens.Token{Type: "builtin", Literal: "__qq_struct"},
		EnvEvalFn: func(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
			entries := make(map[string]*ast.StructField, len(args)/2)
			for i := 0; i+1 < len(args); i += 2 {
				kw, ok := args[i].(*ast.Keyword)
				if !ok {
					return nil, &EvalError{
						Token:    args[i].GetToken(),
						ErrorMsg: fmt.Sprintf("struct key must be a Keyword, got %s", ast.DescribeValueType(args[i])),
					}
				}
				entries[kw.String()] = &ast.StructField{Key: kw, Value: args[i+1]}
			}
			return &ast.Struct{
				Token:   &tokens.Token{Type: tokens.STRUCT, Literal: "{}"},
				Entries: entries,
				Type:    ast.AAnyStructType,
			}, nil
		},
	}

	qqBuildStructDocBuiltin = &ast.BuiltIn{
		Token: &tokens.Token{Type: "builtin", Literal: "__qq_struct_doc"},
		EnvEvalFn: func(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
			entries := make(map[string]*ast.StructField, len(args)/3)
			for i := 0; i+2 < len(args); i += 3 {
				kw, ok := args[i].(*ast.Keyword)
				if !ok {
					return nil, &EvalError{
						Token:    args[i].GetToken(),
						ErrorMsg: fmt.Sprintf("struct key must be a Keyword, got %s", ast.DescribeValueType(args[i])),
					}
				}
				sf := &ast.StructField{Key: kw, Value: args[i+1]}
				if docStr, isStr := args[i+2].(*ast.String); isStr {
					sf.Doc = docStr.Value
					sf.DocToken = docStr.GetToken()
				}
				entries[kw.String()] = sf
			}
			return &ast.Struct{
				Token:   &tokens.Token{Type: tokens.STRUCT, Literal: "{}"},
				Entries: entries,
				Type:    ast.AAnyStructType,
			}, nil
		},
	}
)

func quoteExpr(node ast.Node) ast.Node {
	return &ast.List{
		Token: tokens.Token{Type: tokens.LPAREN, Literal: tokens.LPAREN},
		Value: []ast.Node{
			&ast.Quote{Token: &tokens.Token{Type: tokens.QUOTE, Literal: tokens.QUOTE}},
			node,
		},
		Type: ast.AListType,
	}
}

func wrapSingleList(expr ast.Node) ast.Node {
	return &ast.List{
		Token: tokens.Token{Type: tokens.LPAREN, Literal: tokens.LPAREN},
		Value: []ast.Node{
			&ast.Symbol{
				Token: &tokens.Token{Type: tokens.SYMBOL, Literal: "list"},
				Value: "list",
				Type:  ast.ASymbolType,
			},
			expr,
		},
		Type: ast.AListType,
	}
}

// evalSyntaxQuote lowers a quasiquote template (“ `(...) “, “ `[...] “, “ `{...} “)
// into an executable expression that evalRuntime then evaluates.
// Unquote (`~expr`) inserts a single evaluated value; unquote-splicing (`~..expr`)
// splices a sequence into surrounding lists or vectors.
func evalSyntaxQuote(node ast.Node, env *ast.Environment) ast.Node {
	switch n := node.(type) {
	case *ast.Unquote:
		return n.Value
	case *ast.List:
		return lowerSeqSyntaxQuote(n.Value, false, env)
	case *ast.Vector:
		return lowerSeqSyntaxQuote(n.Value, true, env)
	case *ast.Struct:
		keys := make([]string, 0, len(n.Entries))
		hasFieldDoc := false
		for k, entry := range n.Entries {
			keys = append(keys, k)
			if entry.Doc != "" || entry.DocToken != nil {
				hasFieldDoc = true
			}
		}
		sort.Strings(keys)
		if hasFieldDoc {
			call := &ast.List{
				Token: tokens.Token{Type: tokens.LPAREN, Literal: tokens.LPAREN},
				Value: make([]ast.Node, 0, 1+3*len(keys)),
				Type:  ast.AListType,
			}
			call.Value = append(call.Value, qqBuildStructDocBuiltin)
			for _, k := range keys {
				entry := n.Entries[k]
				var docArg ast.Node = quoteExpr(ast.NilValue())
				if entry.Doc != "" || entry.DocToken != nil {
					docArg = quoteExpr(&ast.String{Token: entry.DocToken, Value: entry.Doc, Type: ast.AStrType})
				}
				call.Value = append(call.Value, quoteExpr(entry.Key), evalSyntaxQuote(entry.Value, env), docArg)
			}
			return call
		}
		call := &ast.List{
			Token: tokens.Token{Type: tokens.LPAREN, Literal: tokens.LPAREN},
			Value: make([]ast.Node, 0, 1+2*len(keys)),
			Type:  ast.AListType,
		}
		call.Value = append(call.Value, qqBuildStructBuiltin)
		for _, k := range keys {
			entry := n.Entries[k]
			call.Value = append(call.Value, quoteExpr(entry.Key), evalSyntaxQuote(entry.Value, env))
		}
		return call
	default:
		return quoteExpr(node)
	}
}

func lowerSeqSyntaxQuote(elems []ast.Node, isVec bool, env *ast.Environment) ast.Node {
	var unquote bool
	var nextIsSpread bool
	values := make([]ast.Node, 0, len(elems))
	isSpread := make([]bool, 0, len(elems))
	hasSpread := false

	for _, elem := range elems {
		if elem.TokenLiteral() == "~" {
			unquote = true
			continue
		}
		if nextIsSpread {
			values = append(values, elem)
			isSpread = append(isSpread, true)
			hasSpread = true
			nextIsSpread = false
			unquote = false
			continue
		}
		if unquote {
			if elem.TokenLiteral() == ".." {
				nextIsSpread = true
				continue
			}
			values = append(values, elem)
			isSpread = append(isSpread, false)
			unquote = false
			continue
		}
		values = append(values, evalSyntaxQuote(elem, env))
		isSpread = append(isSpread, false)
	}

	call := &ast.List{
		Token: tokens.Token{Type: tokens.LPAREN, Literal: tokens.LPAREN},
		Value: make([]ast.Node, 0, 1+len(values)),
		Type:  ast.AListType,
	}

	if isVec {
		if hasSpread {
			call.Value = append(call.Value, qqSpliceVecBuiltin)
			for i, v := range values {
				if isSpread[i] {
					call.Value = append(call.Value, v)
				} else {
					call.Value = append(call.Value, wrapSingleList(v))
				}
			}
		} else {
			call.Value = append(call.Value, qqBuildVecBuiltin)
			call.Value = append(call.Value, values...)
		}
		return call
	}

	if hasSpread {
		call.Value = append(call.Value, qqSpliceListBuiltin)
		for i, v := range values {
			if !isSpread[i] {
				call.Value = append(call.Value, wrapSingleList(v))
			} else {
				call.Value = append(call.Value, v)
			}
		}
		return call
	}

	call.Value = append(call.Value, &ast.Symbol{
		Token: &tokens.Token{Type: tokens.SYMBOL, Literal: "list"},
		Value: "list",
		Type:  ast.ASymbolType,
	})
	call.Value = append(call.Value, values...)
	return call
}
