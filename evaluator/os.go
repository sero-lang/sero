package evaluator

import (
	"fmt"
	"io"
	"os"
	"sync"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/pkgmgr"
	"github.com/sero-lang/sero/tokens"
)

// ExitSignal is panicked by core/os.exit and recovered cleanly by CLI runners
// (sero run, REPL, testrunner) without terminating the host Go process.
type ExitSignal struct {
	Code int
}

func (e ExitSignal) Error() string {
	return fmt.Sprintf("exit status %d", e.Code)
}

// ProcessContext supplies script CLI arguments, standard output/error writers,
// environment lookup, the running script's resolved directory, and the active
// package dependency graph for caller-scoped module loading.
type ProcessContext struct {
	Args         []string
	Stdout       io.Writer
	Stderr       io.Writer
	LookupEnv    func(string) (string, bool)
	ScriptDir    string
	PackageGraph *pkgmgr.PackageGraph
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

func currentPackageGraph() *pkgmgr.PackageGraph {
	processCtxMu.RLock()
	g := processCtx.PackageGraph
	processCtxMu.RUnlock()
	return g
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
	optStr := ast.OptionOf(ast.AStrType)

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
			ReturnType: optStr,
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
		return ast.NoneValue(), nil
	}
	return ast.SomeValue(strNode(val)), nil
}

func osExitBuiltin(l *ast.List) (ast.Node, error) {
	arg := ast.Car(l)
	code, ok := arg.(*ast.Number)
	if !ok {
		return nil, &EvalError{Token: arg.GetToken(), ErrorMsg: fmt.Sprintf("os.exit: expected Int, got %s", ast.DescribeValueType(arg))}
	}
	panic(ExitSignal{Code: int(code.Value)})
}
