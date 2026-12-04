package evaluator

import (
	"fmt"
	"io"
	"os"
	"sync"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
)

// ExitSignal is panicked by core/os.exit and recovered cleanly by CLI runners
// (lm run, REPL, testrunner) without terminating the host Go process.
type ExitSignal struct {
	Code int
}

func (e ExitSignal) Error() string {
	return fmt.Sprintf("exit status %d", e.Code)
}

// ProcessContext supplies script CLI arguments, standard output/error writers,
// environment lookup, and the running script's resolved directory for module loading.
type ProcessContext struct {
	Args      []string
	Stdout    io.Writer
	Stderr    io.Writer
	LookupEnv func(string) (string, bool)
	ScriptDir string
}

var (
	processCtxMu sync.RWMutex
	processCtx   ProcessContext
)

// WithProcessContext executes fn with ctx installed as the active ProcessContext
// and restores the previous context on return.
func WithProcessContext(ctx ProcessContext, fn func()) {
	processCtxMu.Lock()
	prev := processCtx
	processCtx = ctx
	processCtxMu.Unlock()
	defer func() {
		processCtxMu.Lock()
		processCtx = prev
		processCtxMu.Unlock()
	}()
	fn()
}

func currentStdout() io.Writer {
	processCtxMu.RLock()
	w := processCtx.Stdout
	processCtxMu.RUnlock()
	if w != nil {
		return w
	}
	return os.Stdout
}

func currentStderr() io.Writer {
	processCtxMu.RLock()
	w := processCtx.Stderr
	processCtxMu.RUnlock()
	if w != nil {
		return w
	}
	return os.Stderr
}

func currentArgs() []string {
	processCtxMu.RLock()
	args := processCtx.Args
	processCtxMu.RUnlock()
	if len(args) == 0 {
		return nil
	}
	cp := make([]string, len(args))
	copy(cp, args)
	return cp
}

func currentScriptDir() string {
	processCtxMu.RLock()
	dir := processCtx.ScriptDir
	processCtxMu.RUnlock()
	return dir
}

func lookupProcessEnv(key string) (string, bool) {
	processCtxMu.RLock()
	fn := processCtx.LookupEnv
	processCtxMu.RUnlock()
	if fn != nil {
		return fn(key)
	}
	return os.LookupEnv(key)
}

func init() {
	RegisterNativeModulePreloader("core/os", preloadCoreOS)
}

func preloadCoreOS(modEnv *ast.Environment) error {
	vecStr := &ast.VecType{
		Token:       &tokens.Token{Type: "builtin", Literal: "Vec"},
		ElementType: ast.AStrType,
	}
	maybeStr := &ast.Union{
		Token:    &tokens.Token{Type: "builtin", Literal: "Union"},
		Variants: []ast.TypeAsserter{ast.ANilType, ast.AStrType},
	}
	listAny := &ast.ListType{
		Token:       &tokens.Token{Type: "builtin", Literal: "List"},
		ElementType: ast.AAnyType,
	}

	modEnv.Set("__os_args", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "__os_args"},
		EvalFn: osArgsBuiltin,
		Type: &ast.FnType{
			Args:       nil,
			ReturnType: vecStr,
		},
	})
	modEnv.Set("__os_env", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "__os_env"},
		EvalFn: osEnvBuiltin,
		Type: &ast.FnType{
			Args:       []ast.TypeAsserter{ast.AStrType},
			ReturnType: maybeStr,
		},
	})
	modEnv.Set("__os_eprint", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "__os_eprint"},
		EvalFn: osEprintBuiltin,
		Type: &ast.FnType{
			Args:       []ast.TypeAsserter{listAny},
			ReturnType: ast.ANilType,
		},
	})
	modEnv.Set("__os_eprintln", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "__os_eprintln"},
		EvalFn: osEprintlnBuiltin,
		Type: &ast.FnType{
			Args:       []ast.TypeAsserter{listAny},
			ReturnType: ast.ANilType,
		},
	})
	modEnv.Set("__os_exit", &ast.BuiltIn{
		Token:  &tokens.Token{Type: "builtin", Literal: "__os_exit"},
		EvalFn: osExitBuiltin,
		Type: &ast.FnType{
			Args:       []ast.TypeAsserter{ast.AIntType},
			ReturnType: ast.ANilType,
		},
	})
	return nil
}

func osArgsBuiltin(_ *ast.List) (ast.Node, error) {
	raw := currentArgs()
	elems := make([]ast.Node, len(raw))
	for i, s := range raw {
		elems[i] = strNode(s)
	}
	return &ast.Vector{
		Token: &tokens.Token{Type: tokens.LBRACKET, Literal: tokens.LBRACKET},
		Value: elems,
		Type:  &ast.VecType{Token: &tokens.Token{Type: "builtin", Literal: "Vec"}, ElementType: ast.AStrType},
	}, nil
}

func osEnvBuiltin(l *ast.List) (ast.Node, error) {
	arg := ast.Car(l)
	key, ok := arg.(*ast.String)
	if !ok {
		return nil, &EvalError{Token: arg.GetToken(), ErrorMsg: fmt.Sprintf("os.env: expected Str, got %s", ast.DescribeValueType(arg))}
	}
	val, exists := lookupProcessEnv(key.Value)
	if !exists {
		return nilNode(), nil
	}
	return strNode(val), nil
}

func osEprintBuiltin(l *ast.List) (ast.Node, error) {
	items, ok := ast.Car(l).(*ast.List)
	if !ok {
		return nil, &EvalError{Token: ast.Car(l).GetToken(), ErrorMsg: "__os_eprint expects a list"}
	}
	fmt.Fprint(currentStderr(), stringifyNodes(items.Value).Value)
	return nilNode(), nil
}

func osEprintlnBuiltin(l *ast.List) (ast.Node, error) {
	items, ok := ast.Car(l).(*ast.List)
	if !ok {
		return nil, &EvalError{Token: ast.Car(l).GetToken(), ErrorMsg: "__os_eprintln expects a list"}
	}
	fmt.Fprintln(currentStderr(), stringifyNodes(items.Value).Value)
	return nilNode(), nil
}

func osExitBuiltin(l *ast.List) (ast.Node, error) {
	arg := ast.Car(l)
	code, ok := arg.(*ast.Number)
	if !ok {
		return nil, &EvalError{Token: arg.GetToken(), ErrorMsg: fmt.Sprintf("os.exit: expected Int, got %s", ast.DescribeValueType(arg))}
	}
	panic(ExitSignal{Code: int(code.Value)})
}
