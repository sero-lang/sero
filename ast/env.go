package ast

func NewEnvironment() *Environment {
	s := make(map[string]Node)
	return &Environment{store: s}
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
