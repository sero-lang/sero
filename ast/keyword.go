package ast

import "github.com/sero-lang/sero/tokens"

type Keyword struct {
	Token *tokens.Token
	Value string
	Type  TypeAsserter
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
	k.Type = t
}

func (k *Keyword) GetType() TypeAsserter {
	if k.Type == nil {
		return AKeywordType
	}
	return k.Type
}
