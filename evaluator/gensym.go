package evaluator

import (
	"fmt"
	"sync/atomic"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/lexer"
	"github.com/sero-lang/sero/tokens"
)

var gensymCounter atomic.Uint64

// Gensym generates a unique lowercase-initial *ast.Symbol using prefix and an atomic counter.
func Gensym(l *ast.List) (ast.Node, error) {
	arg := ast.Car(l)
	prefixNode, ok := arg.(*ast.String)
	if !ok {
		return nil, &EvalError{
			Token:    arg.GetToken(),
			ErrorMsg: fmt.Sprintf("gensym: expected Str prefix, got %s", ast.DescribeValueType(arg)),
		}
	}
	prefix := prefixNode.Value
	if prefix == "" {
		prefix = "g"
	} else if !ast.IsLowercaseIdent(prefix) {
		prefix = "g_" + prefix
	}
	id := gensymCounter.Add(1)
	name := fmt.Sprintf("%s__%d", prefix, id)
	if !lexer.IsValidSymbol(name) {
		return nil, &EvalError{
			Token:    prefixNode.GetToken(),
			ErrorMsg: fmt.Sprintf("gensym: invalid prefix %q", prefixNode.Value),
		}
	}
	return &ast.Symbol{
		Token: &tokens.Token{Type: tokens.SYMBOL, Literal: name},
		Value: name,
		Type:  ast.ASymbolType,
	}, nil
}
