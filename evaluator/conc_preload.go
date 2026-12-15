package evaluator

import (
	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

func init() {
	RegisterNativeModulePreloader("core/conc", preloadCoreConc)
}

func concBuiltinNodes() map[string]ast.Node {
	tok := &tokens.Token{Type: "builtin", Literal: "conc"}
	tvA := &ast.TypeVar{Token: tok, Name: "a"}
	tvE := &ast.TypeVar{Token: tok, Name: "e"}
	tvR := &ast.TypeVar{Token: tok, Name: "r"}

	scopeCallback := &ast.FnType{
		Token:      tok,
		Args:       []ast.TypeAsserter{ast.ScopeOf(tvE)},
		ReturnType: ast.ResultOf(tvA, tvE),
	}

	makeBI := func(name string, sig *ast.FnType, fn ast.BuiltInCtxFn) *ast.BuiltIn {
		t := &tokens.Token{Type: "builtin", Literal: name}
		sig.Token = t
		return &ast.BuiltIn{
			Token:     t,
			CtxEvalFn: fn,
			Type:      sig,
		}
	}

	return map[string]ast.Node{
		"with_scope": makeBI("with_scope", &ast.FnType{
			TypeParams: []string{"a", "e"},
			Args:       []ast.TypeAsserter{scopeCallback},
			ReturnType: ast.ResultOf(tvA, tvE),
		}, withScopeBuiltin),
		"with_scope_timeout": makeBI("with_scope_timeout", &ast.FnType{
			TypeParams: []string{"a", "e"},
			Args:       []ast.TypeAsserter{ast.AIntType, scopeCallback},
			ReturnType: ast.ResultOf(tvA, ast.TimeoutErrorOf(tvE)),
		}, withScopeTimeoutBuiltin),
		"chan": makeBI("chan", &ast.FnType{
			TypeParams: []string{"a"},
			Args:       []ast.TypeAsserter{ast.AIntType},
			ReturnType: ast.ChanOf(tvA),
		}, chanMakeBuiltin),
		"atom": makeBI("atom", &ast.FnType{
			TypeParams: []string{"a"},
			Args:       []ast.TypeAsserter{tvA},
			ReturnType: ast.AtomOf(tvA),
		}, atomMakeBuiltin),
		"sleep": makeBI("sleep", &ast.FnType{
			Args:       []ast.TypeAsserter{ast.AIntType},
			ReturnType: ast.ANilType,
		}, sleepBuiltin),
		"with_finally": makeBI("with_finally", &ast.FnType{
			TypeParams: []string{"a"},
			Args: []ast.TypeAsserter{
				&ast.FnType{Token: tok, Args: []ast.TypeAsserter{}, ReturnType: ast.ANilType},
				&ast.FnType{Token: tok, Args: []ast.TypeAsserter{}, ReturnType: tvA},
			},
			ReturnType: tvA,
		}, withFinallyBuiltin),
		"on_recv": makeBI("on_recv", &ast.FnType{
			TypeParams: []string{"a", "r"},
			Args: []ast.TypeAsserter{
				ast.ChanOf(tvA),
				&ast.FnType{Token: tok, Args: []ast.TypeAsserter{ast.OptionOf(tvA)}, ReturnType: tvR},
			},
			ReturnType: ast.SelectCaseOf(tvR),
		}, onRecvBuiltin),
		"on_send": makeBI("on_send", &ast.FnType{
			TypeParams: []string{"a", "r"},
			Args: []ast.TypeAsserter{
				ast.ChanOf(tvA),
				tvA,
				&ast.FnType{
					Token:      tok,
					Args:       []ast.TypeAsserter{ast.ResultOf(ast.ANilType, ast.SendErrorType())},
					ReturnType: tvR,
				},
			},
			ReturnType: ast.SelectCaseOf(tvR),
		}, onSendBuiltin),
		"on_after": makeBI("on_after", &ast.FnType{
			TypeParams: []string{"r"},
			Args: []ast.TypeAsserter{
				ast.AIntType,
				&ast.FnType{Token: tok, Args: []ast.TypeAsserter{}, ReturnType: tvR},
			},
			ReturnType: ast.SelectCaseOf(tvR),
		}, onAfterBuiltin),
		"select_run": makeBI("select_run", &ast.FnType{
			TypeParams: []string{"r"},
			Args: []ast.TypeAsserter{
				ast.SelectCaseOf(tvR),
				&ast.VariadicType{Token: tok, ElementType: ast.SelectCaseOf(tvR)},
			},
			ReturnType: tvR,
		}, selectRunBuiltin),
	}
}

func concTypeExports() map[string]ast.Node {
	return map[string]ast.Node{
		"Scope":         ast.AScopeType,
		"Task":          ast.ATaskType,
		"Chan":          ast.AChanType,
		"Atom":          ast.AAtomType,
		"SelectCase":    ast.ASelectCaseType,
		"SendError":     ast.SendErrorType(),
		"ChannelClosed": ast.ChannelClosedValue(),
		"TimeoutError":  ast.TimeoutErrorDef,
		"TimedOut":      ast.TimedOutValue(),
		"Failed":        ast.FailedConstructor(),
	}
}

// preloadCoreConc injects built-in concurrency types, error enums, and native
// runtime primitives into core/conc's module environment before its `.sr` files load.
func preloadCoreConc(modEnv *ast.Environment) error {
	for name, node := range concTypeExports() {
		if _, err := modEnv.Set(name, node); err != nil {
			return err
		}
	}
	for name, node := range concBuiltinNodes() {
		if _, err := modEnv.Set("__conc_"+name, node); err != nil {
			return err
		}
	}
	return nil
}

// attachCoreConcExports publishes the built-in concurrency types and concrete
// error enums on core/conc's Module.Exports (mirroring Option/Result on core).
func attachCoreConcExports(module *ast.Module) {
	for name, node := range concTypeExports() {
		module.Exports[name] = node
	}
}

// loadConcPrimitivesIntoEnv binds all concurrency types, error enums, and runtime
// primitives directly into env (used by evaluator unit tests before core/conc `.sr` loads).
func loadConcPrimitivesIntoEnv(env *ast.Environment) error {
	for name, node := range concTypeExports() {
		if _, err := env.Set(name, node); err != nil {
			return err
		}
	}
	for name, node := range concBuiltinNodes() {
		if _, err := env.Set(name, node); err != nil {
			return err
		}
	}
	return nil
}
