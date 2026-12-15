package ast

import "github.com/sero-lang/sero/tokens"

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

// BuiltinAtomHandlers holds optional Go-backed implementations for built-in `Atom`
// inherent messages (`deref`, `reset`, `swap`).
type BuiltinAtomHandlers struct {
	Deref BuiltInCtxFn
	Reset BuiltInCtxFn
	Swap  BuiltInCtxFn
}

func makeCtxTypeFn(prefix, name string, sig *FnType, fn BuiltInCtxFn) *TypeFn {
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
	return &TypeFn{
		Token:   tok,
		Name:    name,
		BuiltIn: bi,
		Sig:     sig,
	}
}

// NewBuiltinScopeMethods builds the built-in inherent method table for `(Scope e)`:
//   - spawn  : (Fn [(Scope e) (Fn [] (Result a e))] (Task a))
//   - cancel : (Fn [(Scope e)] Nil)
func NewBuiltinScopeMethods(handlers *BuiltinScopeHandlers) map[string]*TypeFn {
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

	return map[string]*TypeFn{
		"spawn": makeCtxTypeFn("Scope", "spawn", &FnType{
			TypeParams: []string{"e", "a"},
			Args:       []TypeAsserter{scopeOfE, thunk},
			ReturnType: TaskOf(tvA),
		}, h.Spawn),
		"cancel": makeCtxTypeFn("Scope", "cancel", &FnType{
			TypeParams: []string{"e"},
			Args:       []TypeAsserter{scopeOfE},
			ReturnType: ANilType,
		}, h.Cancel),
	}
}

// NewBuiltinTaskMethods builds the built-in inherent method table for `(Task a)`:
//   - await : (Fn [(Task a)] a)
func NewBuiltinTaskMethods(handlers *BuiltinTaskHandlers) map[string]*TypeFn {
	ConnectCircularReferences()

	var h BuiltinTaskHandlers
	if handlers != nil {
		h = *handlers
	}

	tvA := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "a"}, Name: "a"}
	return map[string]*TypeFn{
		"await": makeCtxTypeFn("Task", "await", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{TaskOf(tvA)},
			ReturnType: tvA,
		}, h.Await),
	}
}

// NewBuiltinChanMethods builds the built-in inherent method table for `(Chan a)`:
//   - send  : (Fn [(Chan a) a] (Result Nil SendError))
//   - recv  : (Fn [(Chan a)] (Option a))
//   - close : (Fn [(Chan a)] Nil)
func NewBuiltinChanMethods(handlers *BuiltinChanHandlers) map[string]*TypeFn {
	ConnectCircularReferences()

	var h BuiltinChanHandlers
	if handlers != nil {
		h = *handlers
	}

	tvA := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "a"}, Name: "a"}
	chanOfA := ChanOf(tvA)
	return map[string]*TypeFn{
		"send": makeCtxTypeFn("Chan", "send", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{chanOfA, tvA},
			ReturnType: ResultOf(ANilType, SendErrorType()),
		}, h.Send),
		"recv": makeCtxTypeFn("Chan", "recv", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{chanOfA},
			ReturnType: OptionOf(tvA),
		}, h.Recv),
		"close": makeCtxTypeFn("Chan", "close", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{chanOfA},
			ReturnType: ANilType,
		}, h.Close),
	}
}

// NewBuiltinAtomMethods builds the built-in inherent method table for `(Atom a)`:
//   - deref : (Fn [(Atom a)] a)
//   - reset : (Fn [(Atom a) a] Nil)
//   - swap  : (Fn [(Atom a) (Fn [a] a)] a)
func NewBuiltinAtomMethods(handlers *BuiltinAtomHandlers) map[string]*TypeFn {
	ConnectCircularReferences()

	var h BuiltinAtomHandlers
	if handlers != nil {
		h = *handlers
	}

	tvA := &TypeVar{Token: &tokens.Token{Type: "builtin", Literal: "a"}, Name: "a"}
	atomOfA := AtomOf(tvA)
	updateFn := &FnType{
		Token:      &tokens.Token{Type: "builtin", Literal: "Fn"},
		Args:       []TypeAsserter{tvA},
		ReturnType: tvA,
	}
	return map[string]*TypeFn{
		"deref": makeCtxTypeFn("Atom", "deref", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{atomOfA},
			ReturnType: tvA,
		}, h.Deref),
		"reset": makeCtxTypeFn("Atom", "reset", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{atomOfA, tvA},
			ReturnType: ANilType,
		}, h.Reset),
		"swap": makeCtxTypeFn("Atom", "swap", &FnType{
			TypeParams: []string{"a"},
			Args:       []TypeAsserter{atomOfA, updateFn},
			ReturnType: tvA,
		}, h.Swap),
	}
}
