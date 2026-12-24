package ast

import (
	"github.com/sero-lang/sero/tokens"
)

type Fn struct {
	Token     *tokens.Token
	NameToken *tokens.Token // identifier token of `defn` name (when defined via defn)
	ModuleKey string        // canonical module key where defined
	Name      string
	Doc       string
	Args      Node
	Body      *List
	// Env is the lexical environment captured when this function was created.
	Env       *Environment
	Type      TypeAsserter
	ParamPats []Node
	NormArgs  []string
	HasSpread bool
	// BodyImmutableEnv is true when Body contains no forms that mutate its
	// call environment frame (no local def/defn/import/struct/type/enum/alias/
	// protocol/impl/defmacro/anno/doc/syntax-quote in unscoped paths), so applyFn
	// can freeze callEnv immediately after binding arguments.
	BodyImmutableEnv bool
}

// ResolveParams returns the function's parsed parameter metadata without mutating f,
// so concurrent calls to a shared *Fn are always race-free even for synthetic test *Fn
// values whose ParamPats/NormArgs were not pre-populated at creation time.
func (f *Fn) ResolveParams() (pats []Node, normArgs []string, hasSpread bool, err error) {
	if len(f.ParamPats) > 0 || len(f.NormArgs) > 0 || f.HasSpread {
		return f.ParamPats, f.NormArgs, f.HasSpread, nil
	}
	vec, ok := f.Args.(*Vector)
	if !ok || len(vec.Value) == 0 {
		return nil, nil, false, nil
	}
	fnType, _ := f.Type.(*FnType)
	return ParseParamPatterns(vec, fnType)
}

func (f *Fn) TokenLiteral() string {
	return f.Token.Literal
}

func (f *Fn) String() string {
	return "fn"
}

func (f *Fn) GetToken() *tokens.Token {
	return f.Token
}

func (f *Fn) SetType(t TypeAsserter) {
	f.Type = t
}

func (f *Fn) GetType() TypeAsserter {
	return f.Type
}
