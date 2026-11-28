package ast

import (
	"fmt"

	"github.com/sero-lang/lm/tokens"
)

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

func (m *Module) SetType(t TypeAsserter) {
	// do nothing
}
func (m *Module) GetType() TypeAsserter {
	return nil
}

type Environment struct {
	store       map[string]Node
	annotations map[string]TypeAsserter
	outer       *Environment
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

func (e *Environment) GetLocal(name string) (Node, bool) {
	obj, ok := e.store[name]
	return obj, ok
}

// Set binds name to val in the current environment frame.
// All bindings (values, functions, builtins, types, protocols, protocol methods,
// macros, modules) live uniformly in store and cannot be redefined in the same frame.
func (e *Environment) Set(name string, val Node) (Node, error) {
	if _, exists := e.store[name]; exists {
		return nil, fmt.Errorf("redefinition of '%s'", name)
	}
	e.store[name] = val
	return val, nil
}

func (e *Environment) Unset(name string) {
	delete(e.store, name)
}

func (e *Environment) SetAnno(name string, t TypeAsserter) error {
	if e.annotations == nil {
		e.annotations = make(map[string]TypeAsserter)
	}
	if _, exists := e.annotations[name]; exists {
		return fmt.Errorf("duplicate unconsumed annotation for '%s'", name)
	}
	e.annotations[name] = t
	return nil
}

func (e *Environment) PopAnno(name string) (TypeAsserter, bool) {
	if e.annotations == nil {
		return nil, false
	}
	t, ok := e.annotations[name]
	if ok {
		delete(e.annotations, name)
		return t, true
	}
	return nil, false
}

// Frames returns the environment chain ordered from outermost to innermost.
func (e *Environment) Frames() []*Environment {
	var rev []*Environment
	for cur := e; cur != nil; cur = cur.outer {
		rev = append(rev, cur)
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev
}

// LocalStore returns the current frame's binding map (read-only snapshot use).
func (e *Environment) LocalStore() map[string]Node {
	return e.store
}

// LocalAnnos returns the current frame's pending annotations map (may be nil).
func (e *Environment) LocalAnnos() map[string]TypeAsserter {
	return e.annotations
}

// ReplaceFrame replaces any reference to oldFrame in e's environment chain with
// newFrame, returning the updated head frame. Used by REPL staging when committing
// closures so they attach directly to the live session environment.
func (e *Environment) ReplaceFrame(oldFrame, newFrame *Environment) *Environment {
	if e == nil {
		return nil
	}
	if e == oldFrame {
		return newFrame
	}
	for cur := e; cur != nil; cur = cur.outer {
		if cur.outer == oldFrame {
			cur.outer = newFrame
			break
		}
	}
	return e
}

func NewEnvironment() *Environment {
	ConnectCircularReferences()
	return &Environment{
		store: map[string]Node{
			"Int":     AIntType,
			"Str":     AStrType,
			"Bool":    ABoolType,
			"Nil":     ANilType,
			"Symbol":  ASymbolType,
			"Keyword": AKeywordType,
			"Expr":    ExpType,
			"Any":     AAnyType,
			"List":    AListType,
			"Vec":     AVecType,
			"Struct":  AAnyStructType,
		},
	}
}

func ExtendEnvironment(env *Environment) *Environment {
	return &Environment{
		store: make(map[string]Node),
		outer: env,
	}
}
