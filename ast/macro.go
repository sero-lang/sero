package ast

import "github.com/sero-lang/sero/tokens"

type Macro struct {
	Token     *tokens.Token
	Name      Node
	Doc       string
	ModuleKey string
	Args      Node
	Body      *List
	// Env is the lexical environment captured when this macro was defined.
	Env     *Environment
	Lowered bool // true once Body has been statically typechecked and lowered by Phase 2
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
