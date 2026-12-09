package evaluator

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/sero-lang/lm/ast"
	"github.com/sero-lang/lm/tokens"
)

func init() {
	RegisterNativeModulePreloader("core/cmd", preloadCoreCmd)
}

func preloadCoreCmd(modEnv *ast.Environment) error {
	execType := &ast.FnType{
		Args:       []ast.TypeAsserter{cmdExecRequestType()},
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

func cmdExecRequestType() *ast.StructType {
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
			":program":    kwField(":program", ast.AStrType),
			":args":       kwField(":args", vecStr),
			":dir":        kwField(":dir", optStr),
			":env":        kwField(":env", vecEnv),
			":clear_env":  kwField(":clear_env", ast.ABoolType),
			":stdin":      kwField(":stdin", optStr),
			":timeout_ms": kwField(":timeout_ms", optInt),
		},
	}
}

func cmdExecResponseType() *ast.StructType {
	return &ast.StructType{
		Token: &tokens.Token{Literal: "Struct"},
		Entries: map[string]*ast.FieldType{
			":ok":       kwField(":ok", ast.ABoolType),
			":err_kind": kwField(":err_kind", ast.AKeywordType),
			":err_msg":  kwField(":err_msg", ast.AStrType),
			":code":     kwField(":code", ast.AIntType),
			":stdout":   kwField(":stdout", ast.AStrType),
			":stderr":   kwField(":stderr", ast.AStrType),
		},
	}
}

func cmdExecResult(ok bool, errKind, errMsg string, code int64, stdout, stderr string) *ast.Struct {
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
			":err_msg":  entry(":err_msg", &ast.String{Token: &tokens.Token{Type: tokens.STRING, Literal: errMsg}, Value: errMsg, Type: ast.AStrType}),
			":code":     entry(":code", &ast.Number{Token: &tokens.Token{Type: tokens.INT, Literal: strconv.FormatInt(code, 10)}, Value: code, Type: ast.AIntType}),
			":stdout":   entry(":stdout", &ast.String{Token: &tokens.Token{Type: tokens.STRING, Literal: stdout}, Value: stdout, Type: ast.AStrType}),
			":stderr":   entry(":stderr", &ast.String{Token: &tokens.Token{Type: tokens.STRING, Literal: stderr}, Value: stderr, Type: ast.AStrType}),
		},
		Type: cmdExecResponseType(),
	}
}

func cmdExecErr(kind, msg string) *ast.Struct {
	return cmdExecResult(false, kind, msg, -1, "", "")
}

func structField(s *ast.Struct, key string) ast.Node {
	if f, ok := s.Entries[key]; ok {
		return f.Value
	}
	return nil
}

func cmdExec(l *ast.List) (ast.Node, error) {
	return runCmdExec(context.Background(), l.Value, false)
}

func cmdExecCtx(ctx context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	return runCmdExec(ctx, args, false)
}

func cmdExecStreamCtx(ctx context.Context, args []ast.Node, _ *ast.Environment) (ast.Node, error) {
	return runCmdExec(ctx, args, true)
}

func runCmdExec(taskCtx context.Context, callArgs []ast.Node, stream bool) (ast.Node, error) {
	if len(callArgs) != 1 {
		return nil, &EvalError{ErrorMsg: "__cmd_exec expects 1 argument"}
	}
	req, ok := callArgs[0].(*ast.Struct)
	if !ok {
		return nil, &EvalError{ErrorMsg: "__cmd_exec expects a struct"}
	}

	progNode, ok := structField(req, ":program").(*ast.String)
	if !ok {
		return cmdExecErr(":invalid", "command program must be a string"), nil
	}
	program := progNode.Value
	if program == "" {
		return cmdExecErr(":invalid", "command program cannot be empty"), nil
	}
	if strings.ContainsRune(program, 0) {
		return cmdExecErr(":invalid", "command program cannot contain NUL byte"), nil
	}

	argsNode, ok := structField(req, ":args").(*ast.Vector)
	if !ok {
		return cmdExecErr(":invalid", "command args must be a vector of strings"), nil
	}
	args := make([]string, 0, len(argsNode.Value))
	for i, elem := range argsNode.Value {
		s, ok := elem.(*ast.String)
		if !ok {
			return cmdExecErr(":invalid", fmt.Sprintf("command arg %d must be a string", i)), nil
		}
		if strings.ContainsRune(s.Value, 0) {
			return cmdExecErr(":invalid", fmt.Sprintf("command arg %d cannot contain NUL byte", i)), nil
		}
		args = append(args, s.Value)
	}

	var hasTimeout bool
	var timeoutMs int64
	if rawTimeout := structField(req, ":timeout_ms"); rawTimeout != nil {
		inner, isSome, ok := unwrapOptionNode(rawTimeout)
		if !ok {
			return cmdExecErr(":invalid", "timeout_ms must be Option Int"), nil
		}
		if isSome {
			tNode, isNum := inner.(*ast.Number)
			if !isNum {
				return cmdExecErr(":invalid", "timeout_ms must be Option Int"), nil
			}
			if tNode.Value <= 0 {
				return cmdExecErr(":invalid", "timeout_ms must be > 0"), nil
			}
			hasTimeout = true
			timeoutMs = tNode.Value
		}
	}

	envNode, ok := structField(req, ":env").(*ast.Vector)
	if !ok {
		return cmdExecErr(":invalid", "command env must be a vector of [Str Str] pairs"), nil
	}
	envPairs := make([]string, 0, len(envNode.Value))
	for i, elem := range envNode.Value {
		pair, ok := elem.(*ast.Vector)
		if !ok || len(pair.Value) != 2 {
			return cmdExecErr(":invalid", fmt.Sprintf("env entry %d must be a [key value] pair", i)), nil
		}
		kNode, okK := pair.Value[0].(*ast.String)
		vNode, okV := pair.Value[1].(*ast.String)
		if !okK || !okV {
			return cmdExecErr(":invalid", fmt.Sprintf("env entry %d key and value must be strings", i)), nil
		}
		if kNode.Value == "" {
			return cmdExecErr(":invalid", fmt.Sprintf("env entry %d key cannot be empty", i)), nil
		}
		if strings.ContainsRune(kNode.Value, '=') {
			return cmdExecErr(":invalid", fmt.Sprintf("env entry %d key %q cannot contain '='", i, kNode.Value)), nil
		}
		if strings.ContainsRune(kNode.Value, 0) || strings.ContainsRune(vNode.Value, 0) {
			return cmdExecErr(":invalid", fmt.Sprintf("env entry %d cannot contain NUL byte", i)), nil
		}
		envPairs = append(envPairs, kNode.Value+"="+vNode.Value)
	}

	var clearEnv bool
	if bNode, ok := structField(req, ":clear_env").(*ast.Boolean); ok {
		clearEnv = bNode.Value
	}

	var hasStdin bool
	var stdinStr string
	if rawStdin := structField(req, ":stdin"); rawStdin != nil {
		inner, isSome, ok := unwrapOptionNode(rawStdin)
		if !ok {
			return cmdExecErr(":invalid", "stdin must be Option Str"), nil
		}
		if isSome {
			sNode, isStr := inner.(*ast.String)
			if !isStr {
				return cmdExecErr(":invalid", "stdin must be Option Str"), nil
			}
			hasStdin = true
			stdinStr = sNode.Value
		}
	}

	var hasDir bool
	var dirStr string
	if rawDir := structField(req, ":dir"); rawDir != nil {
		inner, isSome, ok := unwrapOptionNode(rawDir)
		if !ok {
			return cmdExecErr(":invalid", "dir must be Option Str"), nil
		}
		if isSome {
			dNode, isStr := inner.(*ast.String)
			if !isStr {
				return cmdExecErr(":invalid", "dir must be Option Str"), nil
			}
			if dNode.Value == "" {
				return cmdExecErr(":invalid", "dir cannot be empty"), nil
			}
			if strings.ContainsRune(dNode.Value, 0) {
				return cmdExecErr(":invalid", "dir cannot contain NUL byte"), nil
			}
			info, err := os.Stat(dNode.Value)
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					return cmdExecErr(":not_found", fmt.Sprintf("dir %q: %v", dNode.Value, err)), nil
				}
				if errors.Is(err, os.ErrPermission) {
					return cmdExecErr(":permission_denied", fmt.Sprintf("dir %q: %v", dNode.Value, err)), nil
				}
				return cmdExecErr(":os_error", fmt.Sprintf("dir %q: %v", dNode.Value, err)), nil
			}
			if !info.IsDir() {
				return cmdExecErr(":invalid", fmt.Sprintf("dir %q is not a directory", dNode.Value)), nil
			}
			hasDir = true
			dirStr = dNode.Value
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

	ctx := baseCtx
	if hasTimeout {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(baseCtx, time.Duration(timeoutMs)*time.Millisecond)
		defer cancel()
	}

	cmd := exec.CommandContext(ctx, program, args...)
	cmd.WaitDelay = 200 * time.Millisecond
	if hasDir {
		cmd.Dir = dirStr
	}
	if clearEnv {
		cmd.Env = make([]string, 0, len(envPairs))
	} else {
		cmd.Env = append([]string{}, os.Environ()...)
	}
	cmd.Env = append(cmd.Env, envPairs...)

	var stdoutBuf, stderrBuf bytes.Buffer
	if stream {
		cmd.Stdout = currentStdout()
		cmd.Stderr = currentStderr()
		if hasStdin {
			cmd.Stdin = strings.NewReader(stdinStr)
		} else {
			cmd.Stdin = os.Stdin
		}
	} else {
		cmd.Stdout = &stdoutBuf
		cmd.Stderr = &stderrBuf
		if hasStdin {
			cmd.Stdin = strings.NewReader(stdinStr)
		}
	}

	err := cmd.Run()
	if err == nil {
		return cmdExecResult(true, ":none", "", 0, stdoutBuf.String(), stderrBuf.String()), nil
	}
	if baseCtx.Err() != nil {
		return nil, ErrTaskCancelled
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return cmdExecResult(false, ":timeout", fmt.Sprintf("command %q timed out after %dms", program, timeoutMs), -1, stdoutBuf.String(), stderrBuf.String()), nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return cmdExecResult(true, ":none", "", int64(exitErr.ExitCode()), stdoutBuf.String(), stderrBuf.String()), nil
	}
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
		return cmdExecResult(false, ":not_found", err.Error(), -1, stdoutBuf.String(), stderrBuf.String()), nil
	}
	if errors.Is(err, os.ErrPermission) {
		return cmdExecResult(false, ":permission_denied", err.Error(), -1, stdoutBuf.String(), stderrBuf.String()), nil
	}
	return cmdExecResult(false, ":os_error", err.Error(), -1, stdoutBuf.String(), stderrBuf.String()), nil
}
