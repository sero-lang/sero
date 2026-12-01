package evaluator

import (
	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
)

// evalSyntaxQuote lowers a quasiquote template (“ `(...) “) into an executable
// `(list ...)` / `(append ...)` expression that evalRuntime then evaluates.
// Unquote (`~expr`) inserts a single evaluated value; unquote-splicing (`~..expr`)
// splices a list into the surrounding list via `append`.
func evalSyntaxQuote(node ast.Node, env *ast.Environment) ast.Node {
	var l, _ = node.(*ast.List)
	var unquote = false
	var nextIsSpread = false
	spreads := []ast.Node{}
	newList := &ast.List{
		Token: tokens.Token{Type: tokens.LPAREN, Literal: tokens.LPAREN},
		Type:  ast.AListType,
	}
	var values []ast.Node
	for _, node := range l.Value {
		// fmt.Println(i, node.String())
		if node.TokenLiteral() == "~" {
			unquote = true
			continue
		}

		if nextIsSpread {
			spreads = append(spreads, node)
			nextIsSpread = false
		}

		if unquote {
			if node.TokenLiteral() == ".." {
				nextIsSpread = true
				continue
			}

			values = append(values, node)
			unquote = false
			continue
		}

		switch node.(type) {
		case *ast.List:
			values = append(values, evalSyntaxQuote(node, env))
		default:
			values = append(
				values,
				// TODO: fill in types here
				&ast.List{
					Value: []ast.Node{
						&ast.Quote{Token: &tokens.Token{Type: tokens.QUOTE, Literal: tokens.QUOTE}},
						node,
					},
					Type: ast.AListType,
				},
			)
		}
	}

	firstSymbol := "list"
	if len(spreads) > 0 {
		firstSymbol = "append"
	}
	newList.Value = append(
		newList.Value,
		&ast.Symbol{
			Token: &tokens.Token{Type: tokens.SYMBOL, Literal: firstSymbol},
			Value: firstSymbol,
			Type:  &ast.SymbolType{Token: &tokens.Token{Literal: "Symbol"}},
		})
	hasSpread := len(spreads) > 0
	for _, value := range values {
		// fmt.Println(i, spreads)
		if hasSpread {
			if len(spreads) > 0 && spreads[0] == value {
				newList.Value = append(newList.Value, value)
				spreads = spreads[1:]
			} else {
				newList.Value = append(
					newList.Value,
					&ast.List{
						Value: []ast.Node{
							&ast.Symbol{
								Token: &tokens.Token{Type: tokens.SYMBOL, Literal: "list"},
								Value: "list",
								Type:  &ast.SymbolType{Token: &tokens.Token{Literal: "Symbol"}},
							},
							value,
						},
						Type: ast.AListType,
					},
				)
			}
		} else {
			newList.Value = append(newList.Value, value)
		}
	}
	return newList
}
