package evaluator

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
)

func init() {
	RegisterNativeModulePreloader("core/cmd", preloadCoreCmd)
}

func preloadCoreCmd(modEnv *ast.Environment) error {
	execType := &ast.FnType{
		Args: []ast.TypeAsserter{
			&ast.VecType{
				Token:       &tokens.Token{Literal: "Vec"},
				ElementType: cmdStageRequestType(),
			},
		},
		ReturnType: cmdExecResponseType(),
	}
	modEnv.Set("__cmd_exec", &ast.BuiltIn{
		Token:     &tokens.Token{Type: "builtin", Literal: "__cmd_exec"},
		CtxEvalFn: cmdExecCtx,
		Type:      execType,
	})
	modEnv.Set("__cmd_exec_stream", &ast.BuiltIn{
		Token:     &tokens.Token{Type: "builtin", Literal: "__cmd_exec_stream"},
		CtxEvalFn: cmdExecStreamCtx,
		Type:      execType,
	})
	return nil
}

func unwrapOptionNode(n ast.Node) (val ast.Node, isSome bool, ok bool) {
	ev, isEV := n.(*ast.EnumValue)
	if !isEV || ev.Def != ast.OptionDef {
		return nil, false, false
	}
	if ev.Variant == "None" && len(ev.Args) == 0 {
		return nil, false, true
	}
	if ev.Variant == "Some" && len(ev.Args) == 1 {
		return ev.Args[0], true, true
	}
	return nil, false, false
}

func kwField(name string, t ast.TypeAsserter) *ast.FieldType {
	return &ast.FieldType{
		Field: &ast.Keyword{
			Token: &tokens.Token{Type: tokens.KEYWORD, Literal: name},
			Value: name,
			Type:  ast.AKeywordType,
		},
		Type: t,
	}
}

func cmdStageRequestType() *ast.StructType {
	optStr := ast.OptionOf(ast.AStrType)
	optInt := ast.OptionOf(ast.AIntType)
	vecStr := &ast.VecType{
		Token:       &tokens.Token{Literal: "Vec"},
		ElementType: ast.AStrType,
	}
	envPair := &ast.VecLiteralType{
		Token:       &tokens.Token{Literal: "[]"},
		ElementType: []ast.TypeAsserter{ast.AStrType, ast.AStrType},
	}
	vecEnv := &ast.VecType{
		Token:       &tokens.Token{Literal: "Vec"},
		ElementType: envPair,
	}
	return &ast.StructType{
		Token: &tokens.Token{Literal: "Struct"},
		Entries: map[string]*ast.FieldType{
			":program":       kwField(":program", ast.AStrType),
			":args":          kwField(":args", vecStr),
			":dir":           kwField(":dir", optStr),
			":env":           kwField(":env", vecEnv),
			":clear_env":     kwField(":clear_env", ast.ABoolType),
			":stdin_mode":    kwField(":stdin_mode", ast.AKeywordType),
			":stdin_bytes":   kwField(":stdin_bytes", ast.ABytesType),
			":timeout_ms":    kwField(":timeout_ms", optInt),
			":allow_nonzero": kwField(":allow_nonzero", ast.ABoolType),
		},
	}
}

func cmdExecResponseType() *ast.StructType {
	return &ast.StructType{
		Token: &tokens.Token{Literal: "Struct"},
		Entries: map[string]*ast.FieldType{
			":ok":       kwField(":ok", ast.ABoolType),
			":err_kind": kwField(":err_kind", ast.AKeywordType),
			":err_prog": kwField(":err_prog", ast.AStrType),
			":err_msg":  kwField(":err_msg", ast.AStrType),
			":code":     kwField(":code", ast.AIntType),
			":stdout":   kwField(":stdout", ast.ABytesType),
			":stderr":   kwField(":stderr", ast.ABytesType),
		},
	}
}

func cmdExecResult(ok bool, errKind, errProg, errMsg string, code int64, stdout, stderr []byte) *ast.Struct {
	boolLit := "false"
	if ok {
		boolLit = "true"
	}
	entry := func(name string, val ast.Node) *ast.StructField {
		return &ast.StructField{
			Key: &ast.Keyword{
				Token: &tokens.Token{Type: tokens.KEYWORD, Literal: name},
				Value: name,
				Type:  ast.AKeywordType,
			},
			Value: val,
		}
	}
	return &ast.Struct{
		Token: &tokens.Token{Type: tokens.STRUCT, Literal: "{}"},
		Entries: map[string]*ast.StructField{
			":ok":       entry(":ok", &ast.Boolean{Token: &tokens.Token{Type: boolLit, Literal: boolLit}, Value: ok, Type: ast.ABoolType}),
			":err_kind": entry(":err_kind", &ast.Keyword{Token: &tokens.Token{Type: tokens.KEYWORD, Literal: errKind}, Value: errKind, Type: ast.AKeywordType}),
			":err_prog": entry(":err_prog", &ast.String{Token: &tokens.Token{Type: tokens.STRING, Literal: errProg}, Value: errProg, Type: ast.AStrType}),
			":err_msg":  entry(":err_msg", &ast.String{Token: &tokens.Token{Type: tokens.STRING, Literal: errMsg}, Value: errMsg, Type: ast.AStrType}),
			":code":     entry(":code", &ast.Number{Token: &tokens.Token{Type: tokens.INT, Literal: strconv.FormatInt(code, 10)}, Value: code, Type: ast.AIntType}),
			":stdout":   entry(":stdout", ast.NewBytes(stdout)),
			":stderr":   entry(":stderr", ast.NewBytes(stderr)),
		},
		Type: cmdExecResponseType(),
	}
}

func cmdExecErr(kind, msg string) *ast.Struct {
	return cmdExecResult(false, kind, "", msg, -1, nil, nil)
}

func structField(s *ast.Struct, key string) ast.Node {
	if f, ok := s.Entries[key]; ok {
		return f.Value
	}
	return nil
}

func cmdExec(l *ast.List) (ast.Node, error) {
	return runCmdPipeline(context.Background(), l.Value, false)
}

func cmdExecCtx(ctx context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	return runCmdPipeline(ctx, args, false)
}

func cmdExecStreamCtx(ctx context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	return runCmdPipeline(ctx, args, true)
}

type cmdStageSpec struct {
	program      string
	args         []string
	hasDir       bool
	dir          string
	envPairs     []string
	clearEnv     bool
	stdinMode    string // ":default", ":inherit", ":null", ":bytes"
	stdinBytes   []byte
	hasTimeout   bool
	timeoutMs    int64
	allowNonzero bool
}

func parseStageSpec(req *ast.Struct) (cmdStageSpec, *ast.Struct) {
	var spec cmdStageSpec

	progNode, ok := structField(req, ":program").(*ast.String)
	if !ok {
		return spec, cmdExecErr(":invalid", "command program must be a string")
	}
	spec.program = progNode.Value
	if spec.program == "" {
		return spec, cmdExecErr(":invalid", "command program cannot be empty")
	}
	if strings.ContainsRune(spec.program, 0) {
		return spec, cmdExecErr(":invalid", "command program cannot contain NUL byte")
	}

	argsNode, ok := structField(req, ":args").(*ast.Vector)
	if !ok {
		return spec, cmdExecErr(":invalid", "command args must be a vector of strings")
	}
	spec.args = make([]string, 0, len(argsNode.Value))
	for i, elem := range argsNode.Value {
		s, ok := elem.(*ast.String)
		if !ok {
			return spec, cmdExecErr(":invalid", fmt.Sprintf("command arg %d must be a string", i))
		}
		if strings.ContainsRune(s.Value, 0) {
			return spec, cmdExecErr(":invalid", fmt.Sprintf("command arg %d cannot contain NUL byte", i))
		}
		spec.args = append(spec.args, s.Value)
	}

	if rawTimeout := structField(req, ":timeout_ms"); rawTimeout != nil {
		inner, isSome, ok := unwrapOptionNode(rawTimeout)
		if !ok {
			return spec, cmdExecErr(":invalid", "timeout_ms must be Option Int")
		}
		if isSome {
			tNode, isNum := inner.(*ast.Number)
			if !isNum {
				return spec, cmdExecErr(":invalid", "timeout_ms must be Option Int")
			}
			if tNode.Value <= 0 {
				return spec, cmdExecErr(":invalid", "timeout_ms must be > 0")
			}
			spec.hasTimeout = true
			spec.timeoutMs = tNode.Value
		}
	}

	envNode, ok := structField(req, ":env").(*ast.Vector)
	if !ok {
		return spec, cmdExecErr(":invalid", "command env must be a vector of [Str Str] pairs")
	}
	spec.envPairs = make([]string, 0, len(envNode.Value))
	for i, elem := range envNode.Value {
		pair, ok := elem.(*ast.Vector)
		if !ok || len(pair.Value) != 2 {
			return spec, cmdExecErr(":invalid", fmt.Sprintf("env entry %d must be a [key value] pair", i))
		}
		kNode, okK := pair.Value[0].(*ast.String)
		vNode, okV := pair.Value[1].(*ast.String)
		if !okK || !okV {
			return spec, cmdExecErr(":invalid", fmt.Sprintf("env entry %d key and value must be strings", i))
		}
		if kNode.Value == "" {
			return spec, cmdExecErr(":invalid", fmt.Sprintf("env entry %d key cannot be empty", i))
		}
		if strings.ContainsRune(kNode.Value, '=') {
			return spec, cmdExecErr(":invalid", fmt.Sprintf("env entry %d key %q cannot contain '='", i, kNode.Value))
		}
		if strings.ContainsRune(kNode.Value, 0) || strings.ContainsRune(vNode.Value, 0) {
			return spec, cmdExecErr(":invalid", fmt.Sprintf("env entry %d cannot contain NUL byte", i))
		}
		spec.envPairs = append(spec.envPairs, kNode.Value+"="+vNode.Value)
	}

	if bNode, ok := structField(req, ":clear_env").(*ast.Boolean); ok {
		spec.clearEnv = bNode.Value
	}
	if bNode, ok := structField(req, ":allow_nonzero").(*ast.Boolean); ok {
		spec.allowNonzero = bNode.Value
	}

	spec.stdinMode = ":default"
	if kw, ok := structField(req, ":stdin_mode").(*ast.Keyword); ok {
		spec.stdinMode = kw.Value
	}
	switch spec.stdinMode {
	case ":default", ":inherit", ":null":
	case ":bytes":
		bNode, ok := structField(req, ":stdin_bytes").(*ast.Bytes)
		if !ok {
			return spec, cmdExecErr(":invalid", "stdin_bytes must be Bytes")
		}
		spec.stdinBytes = bNode.Value
	default:
		return spec, cmdExecErr(":invalid", fmt.Sprintf("unknown stdin mode %s", spec.stdinMode))
	}

	if rawDir := structField(req, ":dir"); rawDir != nil {
		inner, isSome, ok := unwrapOptionNode(rawDir)
		if !ok {
			return spec, cmdExecErr(":invalid", "dir must be Option Str")
		}
		if isSome {
			dNode, isStr := inner.(*ast.String)
			if !isStr {
				return spec, cmdExecErr(":invalid", "dir must be Option Str")
			}
			if dNode.Value == "" {
				return spec, cmdExecErr(":invalid", "dir cannot be empty")
			}
			if strings.ContainsRune(dNode.Value, 0) {
				return spec, cmdExecErr(":invalid", "dir cannot contain NUL byte")
			}
			info, err := os.Stat(dNode.Value)
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					return spec, cmdExecErr(":not_found", fmt.Sprintf("dir %q: %v", dNode.Value, err))
				}
				if errors.Is(err, os.ErrPermission) {
					return spec, cmdExecErr(":permission_denied", fmt.Sprintf("dir %q: %v", dNode.Value, err))
				}
				return spec, cmdExecErr(":os_error", fmt.Sprintf("dir %q: %v", dNode.Value, err))
			}
			if !info.IsDir() {
				return spec, cmdExecErr(":invalid", fmt.Sprintf("dir %q is not a directory", dNode.Value))
			}
			spec.hasDir = true
			spec.dir = dNode.Value
		}
	}

	return spec, nil
}

func classifyStartOrWaitOSError(err error) (kind, msg string) {
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
		return ":not_found", err.Error()
	}
	if errors.Is(err, os.ErrPermission) {
		return ":permission_denied", err.Error()
	}
	return ":os_error", err.Error()
}

func isSigpipeExit(err error) bool {
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ProcessState == nil {
		return false
	}
	ws, ok := exitErr.ProcessState.Sys().(syscall.WaitStatus)
	if !ok {
		return false
	}
	return ws.Signaled() && ws.Signal() == syscall.SIGPIPE
}

type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (lw *lockedWriter) Write(p []byte) (int, error) {
	lw.mu.Lock()
	defer lw.mu.Unlock()
	return lw.w.Write(p)
}

func streamStderrWriter(stages int) io.Writer {
	w := currentStderr()
	if stages <= 1 {
		return w
	}
	if _, isFile := w.(*os.File); isFile {
		return w
	}
	return &lockedWriter{w: w}
}

func runCmdPipeline(taskCtx context.Context, callArgs []ast.Node, stream bool) (ast.Node, error) {
	if len(callArgs) != 1 {
		return nil, &EvalError{ErrorMsg: "__cmd_exec expects 1 argument"}
	}
	stagesVec, ok := callArgs[0].(*ast.Vector)
	if !ok {
		return nil, &EvalError{ErrorMsg: "__cmd_exec expects a vector of stage structs"}
	}
	n := len(stagesVec.Value)
	if n == 0 {
		return cmdExecErr(":invalid", "command pipeline cannot be empty"), nil
	}

	stages := make([]cmdStageSpec, n)
	hasTimeout := false
	var minTimeoutMs int64
	for i, elem := range stagesVec.Value {
		req, ok := elem.(*ast.Struct)
		if !ok {
			return nil, &EvalError{ErrorMsg: fmt.Sprintf("__cmd_exec stage %d must be a struct", i)}
		}
		spec, errRes := parseStageSpec(req)
		if errRes != nil {
			return errRes, nil
		}
		stages[i] = spec
		if spec.hasTimeout && (!hasTimeout || spec.timeoutMs < minTimeoutMs) {
			hasTimeout = true
			minTimeoutMs = spec.timeoutMs
		}
	}

	baseCtx := context.Background()
	if tc := TaskCtxFromContext(taskCtx); tc != nil {
		baseCtx = tc.ActiveContext()
	} else if taskCtx != nil {
		baseCtx = taskCtx
	}
	if baseCtx.Err() != nil {
		return nil, ErrTaskCancelled
	}

	pipeCtx, pipeCancel := context.WithCancel(baseCtx)
	if hasTimeout {
		pipeCancel()
		pipeCtx, pipeCancel = context.WithTimeout(baseCtx, time.Duration(minTimeoutMs)*time.Millisecond)
	}
	defer pipeCancel()

	type pipePair struct {
		r *os.File
		w *os.File
	}
	pipes := make([]pipePair, 0, n-1)
	closeAllPipes := func() {
		for _, p := range pipes {
			if p.r != nil {
				_ = p.r.Close()
			}
			if p.w != nil {
				_ = p.w.Close()
			}
		}
		pipes = nil
	}
	for i := 0; i < n-1; i++ {
		r, w, err := os.Pipe()
		if err != nil {
			closeAllPipes()
			return cmdExecErr(":os_error", fmt.Sprintf("pipe creation failed: %v", err)), nil
		}
		pipes = append(pipes, pipePair{r: r, w: w})
	}

	cmds := make([]*exec.Cmd, n)
	var stdoutBuf bytes.Buffer
	stderrBufs := make([]bytes.Buffer, n)
	var sharedStderr io.Writer
	if stream {
		sharedStderr = streamStderrWriter(n)
	}

	for i, st := range stages {
		cmd := exec.CommandContext(pipeCtx, st.program, st.args...)
		cmd.WaitDelay = 200 * time.Millisecond
		if st.hasDir {
			cmd.Dir = st.dir
		}
		if st.clearEnv {
			cmd.Env = make([]string, 0, len(st.envPairs))
		} else {
			cmd.Env = append([]string{}, os.Environ()...)
		}
		cmd.Env = append(cmd.Env, st.envPairs...)

		if i == 0 {
			switch st.stdinMode {
			case ":bytes":
				cmd.Stdin = bytes.NewReader(st.stdinBytes)
			case ":inherit":
				cmd.Stdin = os.Stdin
			case ":null":
				cmd.Stdin = nil
			default: // ":default"
				if stream {
					cmd.Stdin = os.Stdin
				} else {
					cmd.Stdin = nil
				}
			}
		} else {
			cmd.Stdin = pipes[i-1].r
		}

		if i < n-1 {
			cmd.Stdout = pipes[i].w
		} else if stream {
			cmd.Stdout = currentStdout()
		} else {
			cmd.Stdout = &stdoutBuf
		}

		if stream {
			cmd.Stderr = sharedStderr
		} else {
			cmd.Stderr = &stderrBufs[i]
		}
		cmds[i] = cmd
	}

	started := 0
	var startErr error
	for i := 0; i < n; i++ {
		if err := cmds[i].Start(); err != nil {
			startErr = err
			break
		}
		started++
	}

	// Close parent copies of all OS pipe descriptors immediately after Start so
	// child processes receive EOF and SIGPIPE deterministically.
	closeAllPipes()

	if startErr != nil {
		pipeCancel()
		for i := 0; i < started; i++ {
			_ = cmds[i].Wait()
		}
		if baseCtx.Err() != nil {
			return nil, ErrTaskCancelled
		}
		kind, msg := classifyStartOrWaitOSError(startErr)
		return cmdExecErr(kind, msg), nil
	}

	waitErrs := make([]error, n)
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		idx := i
		go func() {
			defer wg.Done()
			waitErrs[idx] = cmds[idx].Wait()
		}()
	}
	wg.Wait()

	var stdoutBytes, stderrBytes []byte
	if !stream {
		stdoutBytes = stdoutBuf.Bytes()
		totalErr := 0
		for i := range stderrBufs {
			totalErr += stderrBufs[i].Len()
		}
		if totalErr > 0 {
			var combined bytes.Buffer
			combined.Grow(totalErr)
			for i := range stderrBufs {
				combined.Write(stderrBufs[i].Bytes())
			}
			stderrBytes = combined.Bytes()
		}
	}

	if baseCtx.Err() != nil {
		return nil, ErrTaskCancelled
	}
	if hasTimeout && errors.Is(pipeCtx.Err(), context.DeadlineExceeded) {
		return cmdExecResult(false, ":timeout", "", fmt.Sprintf("command timed out after %dms", minTimeoutMs), -1, stdoutBytes, stderrBytes), nil
	}

	// Precedence 1: Any non-ExitError OS failure across stages.
	for i, err := range waitErrs {
		if err == nil {
			continue
		}
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			kind, msg := classifyStartOrWaitOSError(err)
			return cmdExecResult(false, kind, stages[i].program, msg, -1, stdoutBytes, stderrBytes), nil
		}
	}

	// Compute right-to-left SIGPIPE exemptions: an upstream stage terminated by
	// SIGPIPE is treated as normal early termination when its downstream stage
	// succeeded (or was itself SIGPIPE-exempted).
	stageOK := make([]bool, n)
	for i := n - 1; i >= 0; i-- {
		if waitErrs[i] == nil || stages[i].allowNonzero {
			stageOK[i] = true
			continue
		}
		if i < n-1 && isSigpipeExit(waitErrs[i]) && stageOK[i+1] {
			stageOK[i] = true
		}
	}

	// Precedence 2: Leftmost real (non-SIGPIPE) non-zero exit stage.
	for i, err := range waitErrs {
		if stageOK[i] || (i < n-1 && isSigpipeExit(err)) {
			continue
		}
		var exitErr *exec.ExitError
		errors.As(err, &exitErr)
		return cmdExecResult(false, ":exit", stages[i].program, "", int64(exitErr.ExitCode()), stdoutBytes, stderrBytes), nil
	}

	// Precedence 3: Fallback if only an unexempted SIGPIPE stage failed.
	for i, err := range waitErrs {
		if stageOK[i] {
			continue
		}
		var exitErr *exec.ExitError
		errors.As(err, &exitErr)
		return cmdExecResult(false, ":exit", stages[i].program, "", int64(exitErr.ExitCode()), stdoutBytes, stderrBytes), nil
	}

	var finalCode int64
	if waitErrs[n-1] != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErrs[n-1], &exitErr) {
			finalCode = int64(exitErr.ExitCode())
		}
	}
	return cmdExecResult(true, ":none", "", "", finalCode, stdoutBytes, stderrBytes), nil
}
