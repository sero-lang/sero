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
	// type = (Fn [Int Int] Bool)
	// defn = [a b] ...
	// type = (Fn [Str Str] Bool)
	// defn = [a b] ...
	// challenges:
	// 1. how to determine type of function being passed as an argument?
	// 2. how to determine type of function in type definition?
	functionStore map[string]map[string]Node
	store         map[string]Node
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

func (e *Environment) GetFunc(name string, typeAsserter TypeAsserter) (Node, bool) {
	fmt.Println("name: ", name)
	obj, ok := e.functionStore[name]
	if ok {
		namespace := typeAsserter.(Node).String()
		fmt.Println("------- namespace", namespace)
		obj2, ok := obj[namespace]
		if !ok {
			customType, ok := typeAsserter.(*CustomType)
			if ok {
				// unwrap custom type
				fmt.Println("------- unwrap type @ environment")
				return e.GetFunc(name, customType.Def)
			}
			fmt.Printf("not customt type %T", typeAsserter)
			return nil, false
		}
		return obj2, ok
	}

	if e.outer != nil {
		return e.outer.GetFunc(name, typeAsserter)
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
			e.functionStore[name] = make(map[string]Node)
		}
		if len(fnType.Args) == 0 {
			e.store[name] = val
		} else {
			firstArgType := fnType.Args[0]
			spreadType, ok := firstArgType.(*VariadicType)
			if ok {
				firstArgType = spreadType.ElementType
			}
			firstArgNode := firstArgType.(Node)
			// TODO: replace it with namespace/fullname
			e.functionStore[name][firstArgNode.String()] = val
		}
	}

	return val, nil
}

func (e *Environment) Unset(name string) {
	delete(e.store, name)
}

func NewEnvironment() *Environment {
	return &Environment{
		functionStore: make(map[string]map[string]Node),
		store:         make(map[string]Node),
	}
}

func ExtendEnvironment(env *Environment) *Environment {
	newEnv := NewEnvironment()
	newEnv.outer = env
	return newEnv
}
