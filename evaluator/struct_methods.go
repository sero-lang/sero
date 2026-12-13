package evaluator

import (
	"fmt"
	"sort"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

func structEntriesBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, ok := args[0].(*ast.Struct)
	if !ok {
		return nil, fmt.Errorf("Struct.entries: expected Struct, got %s", ast.DescribeValueType(args[0]))
	}
	keys := make([]string, 0, len(s.Entries))
	for k := range s.Entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	pairType := &ast.VecLiteralType{
		Token:       &tokens.Token{Type: "builtin", Literal: "[]"},
		ElementType: []ast.TypeAsserter{ast.AKeywordType, ast.ExpType},
	}
	items := make([]ast.Node, 0, len(keys))
	for _, k := range keys {
		entry := s.Entries[k]
		items = append(items, &ast.Vector{
			Token: &tokens.Token{Type: tokens.LBRACKET, Literal: tokens.LBRACKET},
			Value: []ast.Node{entry.Key, entry.Value},
			Type:  pairType,
		})
	}
	return &ast.List{
		Token: tokens.Token{Type: tokens.LPAREN, Literal: tokens.LPAREN},
		Value: items,
		Type:  &ast.ListType{Token: &tokens.Token{Type: "builtin", Literal: "List"}, ElementType: pairType},
	}, nil
}

func structCountBuiltin(args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	s, ok := args[0].(*ast.Struct)
	if !ok {
		return nil, fmt.Errorf("Struct.count: expected Struct, got %s", ast.DescribeValueType(args[0]))
	}
	return intNode(int64(len(s.Entries))), nil
}

func builtinStructHandlers() *ast.BuiltinStructHandlers {
	return &ast.BuiltinStructHandlers{
		Entries: structEntriesBuiltin,
		Count:   structCountBuiltin,
	}
}

func buildStructFromPairs(listNode *ast.List, callTok *tokens.Token) (*ast.Struct, error) {
	entries := make(map[string]*ast.StructField, len(listNode.Value))
	for i, elem := range listNode.Value {
		pair, ok := elem.(*ast.Vector)
		if !ok || len(pair.Value) != 2 {
			return nil, &EvalError{
				Token:    nodeToken(elem, callTok),
				ErrorMsg: fmt.Sprintf("Struct: entry %d must be a [Keyword Expr] pair", i),
			}
		}
		kw, ok := pair.Value[0].(*ast.Keyword)
		if !ok {
			return nil, &EvalError{
				Token:    nodeToken(pair.Value[0], callTok),
				ErrorMsg: fmt.Sprintf("Struct: entry %d key must be a Keyword, got %s", i, ast.DescribeValueType(pair.Value[0])),
			}
		}
		keyStr := kw.String()
		if _, dup := entries[keyStr]; dup {
			return nil, &EvalError{
				Token:    nodeToken(kw, callTok),
				ErrorMsg: fmt.Sprintf("Struct: duplicate field %s", keyStr),
			}
		}
		entries[keyStr] = &ast.StructField{Key: kw, Value: pair.Value[1]}
	}
	return &ast.Struct{
		Token:   &tokens.Token{Type: tokens.STRUCT, Literal: "{}"},
		Entries: entries,
		Type:    ast.AAnyStructType,
	}, nil
}
