package ast

import "github.com/sero-lang/sero/tokens"

type Quote struct {
	Token *tokens.Token
}

func (q *Quote) TokenLiteral() string {
	return q.Token.Literal
}

func (q *Quote) String() string {
	return q.Token.Literal
}

func (q *Quote) GetToken() *tokens.Token {
	return q.Token
}

func (q *Quote) SetType(t TypeAsserter) {
	// do nothing
}

func (q *Quote) GetType() TypeAsserter {
	return nil
}
