package ast

import "github.com/sero-lang/sero/tokens"

type Import struct {
	Token   *tokens.Token
	Package String
	Imports *List
}

func (f *Import) TokenLiteral() string {
	return "import"
}

func (f *Import) String() string {
	return "import"
}

func (f *Import) GetToken() *tokens.Token {
	return f.Token
}
