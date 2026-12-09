package ast

import "github.com/sero-lang/lm/tokens"

// BuiltinScopeHandlers holds optional Go-backed implementations for built-in `Scope`
// inherent messages (`spawn`, `cancel`). When nil (e.g. standalone static typechecker
// environments), only static signatures are registered.
type BuiltinScopeHandlers struct {
	Spawn  BuiltInCtxFn
	Cancel BuiltInCtxFn
}

// BuiltinTaskHandlers holds optional Go-backed implementations for built-in `Task`
// inherent messages (`await`).
type BuiltinTaskHandlers struct {
	Await BuiltInCtxFn
}

// BuiltinChanHandlers holds optional Go-backed implementations for built-in `Chan`
// inherent messages (`send`, `recv`, `close`).
type BuiltinChanHandlers struct {
	Send  BuiltInCtxFn
	Recv  BuiltInCtxFn
	Close BuiltInCtxFn
}

func makeCtxInherentMethod(prefix, name string, sig *FnType, fn BuiltInCtxFn) *InherentMethod {
	tok := &tokens.Token{Type: "builtin", Literal: prefix + "." + name}
	sig.Token = tok
	var bi *BuiltIn
	if fn != nil {
		bi = &BuiltIn{
			Token:     tok,
			CtxEvalFn: fn,
			Type:      sig,
		}
	}
	return &InherentMethod{
		Token:   tok,
		Name:    name,
		BuiltIn: bi,
		Sig:     sig,
	}
}

// NewBuiltinScopeMethods builds the built-in inherent method table for `(Scope e)`:
//   - spawn  : (Fn [(Scope e) (Fn [] (Result a e))] (Task a))
//   - cancel : (Fn [(Scope e)] Nil)
func NewBuiltinScopeMethods(handlers *BuiltinScopeHandlers) map[string]*InherentMethod {
	ConnectCircularReferences()

	var h BuiltinScopeHandlers
	if handlers != nil {
		h = *handlers
	}

	tvE := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "e"}, Name: "e"}
	tvA := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "a"}, Name: "a"}
	scopeOfE := ScopeOf(tvE)
	thunk := &FnType{
		Token:      &tokens.Token{Type: "builtin", Literal: "Fn"},
		Args:       []TypeAsserter{},
		ReturnType: ResultOf(tvA, tvE),
	}

	return map[string]*InherentMethod{
		"spawn": makeCtxInherentMethod("Scope", "spawn", &FnType{
			TypeParams: []string{"e", "a"},
			Args:       []TypeAsserter{scopeOfE, thunk},
			ReturnType: TaskOf(tvA),
		}, h.Spawn),
		"cancel": makeCtxInherentMethod("Scope", "cancel", &FnType{
			TypeParams: []string{"e"},
			Args:       []TypeAsserter{scopeOfE},
			ReturnType: ANilType,
		}, h.Cancel),
	}
}

// NewBuiltinTaskMethods builds the built-in inherent method table for `(Task a)`:
//   - await : (Fn [(Task a)] a)
func NewBuiltinTaskMethods(handlers *BuiltinTaskHandlers) map[string]*InherentMethod {
	ConnectCircularReferences()

	var h BuiltinTaskHandlers
	if handlers != nil {
		h = *handlers
	}

	tvA := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "a"}, Name: "a"}
	return map[string]*InherentMethod{
		"await": makeCtxInherentMethod("Task", "await", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{TaskOf(tvA)},
			ReturnType: tvA,
		}, h.Await),
	}
}

// NewBuiltinChanMethods builds the built-in inherent method table for `(Chan a)`:
//   - send  : (Fn [(Chan a) a] (Result Nil ChannelClosed))
//   - recv  : (Fn [(Chan a)] (Option a))
//   - close : (Fn [(Chan a)] Nil)
func NewBuiltinChanMethods(handlers *BuiltinChanHandlers) map[string]*InherentMethod {
	ConnectCircularReferences()

	var h BuiltinChanHandlers
	if handlers != nil {
		h = *handlers
	}

	tvA := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "a"}, Name: "a"}
	chanOfA := ChanOf(tvA)
	return map[string]*InherentMethod{
		"send": makeCtxInherentMethod("Chan", "send", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{chanOfA, tvA},
			ReturnType: ResultOf(ANilType, ChannelClosedType()),
		}, h.Send),
		"recv": makeCtxInherentMethod("Chan", "recv", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{chanOfA},
			ReturnType: OptionOf(tvA),
		}, h.Recv),
		"close": makeCtxInherentMethod("Chan", "close", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{chanOfA},
			ReturnType: ANilType,
		}, h.Close),
	}
}
