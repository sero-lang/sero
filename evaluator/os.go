package evaluator

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"sync"
	"syscall"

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
	Args             []string
	Stdout           io.Writer
	Stderr           io.Writer
	LookupEnv        func(string) (string, bool)
	SubscribeSignals func(sigs []os.Signal, ch chan<- os.Signal) func()
	ScriptDir        string
	PackageGraph     *pkgmgr.PackageGraph
	ToolPkg          string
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

func currentToolPkg() string {
	processCtxMu.RLock()
	tp := processCtx.ToolPkg
	processCtxMu.RUnlock()
	return tp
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

func subscribeProcessSignals(sigs []os.Signal, ch chan<- os.Signal) func() {
	processCtxMu.RLock()
	fn := processCtx.SubscribeSignals
	processCtxMu.RUnlock()
	if fn != nil {
		return fn(sigs, ch)
	}
	signal.Notify(ch, sigs...)
	return func() {
		signal.Stop(ch)
	}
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
	sigTok := &tokens.Token{Type: "builtin", Literal: "__os_on_signal"}
	tvA := &ast.TypeVar{Token: sigTok, Name: "a"}
	modEnv.Set("__os_on_signal", &ast.BuiltIn{
		Token:  sigTok,
		EvalFn: osOnSignalBuiltin,
		Type: &ast.FnType{
			Token:      sigTok,
			TypeParams: []string{"a"},
			Args:       []ast.TypeAsserter{vecStr, tvA, tvA},
			ReturnType: ast.ChanOf(tvA),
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

func osOnSignalBuiltin(l *ast.List) (ast.Node, error) {
	if len(l.Value) != 3 {
		return nil, &EvalError{Token: l.GetToken(), ErrorMsg: fmt.Sprintf("os.on_signal: expected 3 arguments, got %d", len(l.Value))}
	}
	vec, ok := l.Value[0].(*ast.Vector)
	if !ok {
		return nil, &EvalError{Token: l.Value[0].GetToken(), ErrorMsg: fmt.Sprintf("os.on_signal: expected (Vec Str), got %s", ast.DescribeValueType(l.Value[0]))}
	}
	sigIntNode := l.Value[1]
	sigTermNode := l.Value[2]

	seen := make(map[os.Signal]bool, len(vec.Value))
	osSigs := make([]os.Signal, 0, len(vec.Value))
	for _, elem := range vec.Value {
		s, ok := elem.(*ast.String)
		if !ok {
			return nil, &EvalError{Token: elem.GetToken(), ErrorMsg: fmt.Sprintf("os.on_signal: expected signal name Str, got %s", ast.DescribeValueType(elem))}
		}
		var sig os.Signal
		switch s.Value {
		case "int":
			sig = os.Interrupt
		case "term":
			sig = syscall.SIGTERM
		default:
			return nil, &EvalError{Token: elem.GetToken(), ErrorMsg: fmt.Sprintf("os.on_signal: unknown signal %q", s.Value)}
		}
		if !seen[sig] {
			seen[sig] = true
			osSigs = append(osSigs, sig)
		}
	}

	outCh := newChanHandle(16)
	if len(osSigs) > 0 {
		goCh := make(chan os.Signal, 16)
		stop := subscribeProcessSignals(osSigs, goCh)
		go func() {
			defer stop()
			for {
				select {
				case <-outCh.closedCh:
					return
				case sig, ok := <-goCh:
					if !ok {
						return
					}
					var node ast.Node
					switch sig {
					case os.Interrupt:
						node = sigIntNode
					case syscall.SIGTERM:
						node = sigTermNode
					default:
						continue
					}
					select {
					case <-outCh.closedCh:
						return
					case outCh.data <- node:
					default:
					}
				}
			}
		}()
	}

	return &ast.ChanValue{
		Token:  l.GetToken(),
		Handle: outCh,
	}, nil
}
