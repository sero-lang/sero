package ast

import (
	"fmt"

	"github.com/sero-lang/lm/tokens"
)

type Number struct {
	Token *tokens.Token
	Value int64
	Type  TypeAsserter
}

func (n *Number) TokenLiteral() string {
	return fmt.Sprintf("%d", n.Value)
}

func (n *Number) String() string {
	return fmt.Sprintf("%d", n.Value)
}

func (n *Number) GetToken() *tokens.Token {
	return n.Token
}

func (n *Number) SetType(t TypeAsserter) {
	n.Type = t
}

// func Add(a Node, b Node) Node {
// 	intA, ok := a.(*Number)
// 	if !ok {
// 		panic("expected int")
// 	}
// 	intB, ok := b.(*Number)
// 	if !ok {
// 		panic("expected int")
// 	}
// 	return &Number{Value: intA.Value + intB.Value}
// }

// func Sub(a Node, b Node) (Node, error) {
// 	intA, ok := a.(*Number)
// 	if !ok {
// 		return nil, &EvalError{
// 			ErrorMsg: fmt.Sprintf("expected int, got %T", a),
// 			Token:    a.GetToken(),
// 		}

// 	}
// 	intB, ok := b.(*Number)
// 	if !ok {
// 		panic("expected int")
// 	}
// 	return &Number{Value: intA.Value - intB.Value}, nil
// }
