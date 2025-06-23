package ast

import (
	"github.com/sero-lang/lm/tokens"
)

func NewEnvironment() *Environment {
	s := make(map[string]Node)
	return &Environment{store: s}
}

func NewModule(name string) *Module {
	return &Module{
		name:    name,
		Exports: make(map[string]Node),
	}
}

type Module struct {
	// TODO
	Token   *tokens.Token
	name    string
	Exports map[string]Node
}

func (m *Module) TokenLiteral() string {
	return m.name
}
func (m *Module) String() string {
	return m.name
}

func (m *Module) GetToken() *tokens.Token {
	return m.Token
}

type Environment struct {
	store map[string]Node
	outer *Environment
}

func (e *Environment) Get(name string) (Node, bool) {
	obj, ok := e.store[name]
	if !ok {
		if e.outer != nil {
			return e.outer.Get(name)
		}
	}
	return obj, ok
}

func (e *Environment) Set(name string, val Node) Node {
	e.store[name] = val
	return val
}

func ExtendEnvironment(env *Environment) *Environment {
	newEnv := NewEnvironment()
	newEnv.outer = env
	return newEnv
}
