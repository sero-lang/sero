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
	// anno = [Int Int] Bool
	// defn = [a b] ...
	// anno = [Str Str] Bool
	// defn = [a b] ...
	// challenges:
	// 1. how to determine type of function being passed as an argument?
	// 2. how to determine type of function in type definition?
	functionStore map[string]map[TypeAsserter]Node
	store         map[string]Node
	annotations   map[string]TypeAsserter
	outer         *Environment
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

func (e *Environment) GetFunc(name string, val Node) (Node, bool) {
	obj, ok := e.functionStore[name]
	if ok {
		for typeAsserter, node := range obj {
			_, err := typeAsserter.AssertType(val)
			if err == nil {
				return node, true
			}
		}
	}

	if e.outer != nil {
		return e.outer.GetFunc(name, val)
	}
	return nil, false
}

func (e *Environment) Set(name string, val Node) (Node, error) {
	if obj, ok := e.store[name]; ok {
		_, ok := obj.(*Fn)
		if !ok {
			return nil, fmt.Errorf("redefinition of variable '%s'", name)
		}
	}

	var fnType *FnType
	switch val := val.(type) {
	case *Fn:
		fnType, _ = val.Type.(*FnType)
	case *BuiltIn:
		fnType, _ = val.Type.(*FnType)
	default:
		e.store[name] = val
	}

	if fnType != nil {
		if e.functionStore[name] == nil {
			e.functionStore[name] = make(map[TypeAsserter]Node)
		}
		if len(fnType.Args) == 0 {
			e.store[name] = val
		} else {
			firstArgType := fnType.Args[0]
			spreadType, ok := firstArgType.(*VariadicType)
			if ok {
				firstArgType = spreadType.ElementType
			}
			e.functionStore[name][firstArgType] = val
		}
	}
	return val, nil
}

func (e *Environment) Unset(name string) {
	delete(e.store, name)
}

func (e *Environment) SetAnno(name string, t TypeAsserter) {
	e.annotations[name] = t
}

func (e *Environment) PopAnno(name string) (TypeAsserter, bool) {
	t, ok := e.annotations[name]
	if ok {
		delete(e.annotations, name)
		return t, true
	}
	return nil, false
}

func NewEnvironment() *Environment {
	ConnectCircularReferences()
	return &Environment{
		functionStore: make(map[string]map[TypeAsserter]Node),
		store: map[string]Node{
			"Int":     AIntType,
			"Str":     AStrType,
			"Bool":    ABoolType,
			"Nil":     ANilType,
			"Symbol":  ASymbolType,
			"Keyword": AKeywordType,
			"Expr":    ExpType,
			"List":    AListType,
			"Vec":     AVecType,
			"Struct":  AAnyStructType,
		},
		annotations: make(map[string]TypeAsserter),
	}
}

func ExtendEnvironment(env *Environment) *Environment {
	return &Environment{
		functionStore: make(map[string]map[TypeAsserter]Node),
		store:         make(map[string]Node),
		annotations:   make(map[string]TypeAsserter),
		outer:         env,
	}
}
