package ast

import "github.com/sero-lang/lm/tokens"

type Keyword struct {
	Token *tokens.Token
	Value string
}

func (k *Keyword) TokenLiteral() string {
	return k.Token.Literal
}

func (k *Keyword) String() string {
	return k.Token.Literal
}

func (k *Keyword) GetToken() *tokens.Token {
	return k.Token
}

func (k *Keyword) SetType(t TypeAsserter) {
	// do nothing
}

func (k *Keyword) GetType() TypeAsserter {
	return nil
}
