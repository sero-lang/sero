package ast

import "github.com/sero-lang/lm/tokens"

type Macro struct {
	Token *tokens.Token
	Name  Node
	Args  Node
	Body  *List
}

func (f *Macro) TokenLiteral() string {
	return "fn"
}

func (f *Macro) String() string {
	return "fn"
}

func (f *Macro) GetToken() *tokens.Token {
	return f.Token
}

func (f *Macro) SetType(t TypeAsserter) {
	// do nothing
}

func (f *Macro) GetType() TypeAsserter {
	return nil
}
