package evaluator

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/tokens"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestHelperProcess is a deterministic subprocess target invoked via os.Args[0]
// with GO_WANT_HELPER_PROCESS=1 so core/cmd tests do not rely on external binaries.
func TestHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}
	args := os.Args
	sep := -1
	for i, a := range args {
		if a == "--" {
			sep = i
			break
		}
	}
	if sep == -1 || sep+1 >= len(args) {
		os.Exit(2)
	}
	cmdArgs := args[sep+1:]
	switch cmdArgs[0] {
	case "echo":
		_, _ = os.Stdout.WriteString(strings.Join(cmdArgs[1:], "|"))
		os.Exit(0)
	case "streams":
		if len(cmdArgs) < 4 {
			os.Exit(2)
		}
		_, _ = os.Stdout.WriteString(cmdArgs[1])
		_, _ = os.Stderr.WriteString(cmdArgs[2])
		code, _ := strconv.Atoi(cmdArgs[3])
		os.Exit(code)
	case "stdin":
		data, _ := io.ReadAll(os.Stdin)
		_, _ = os.Stdout.WriteString("stdin:" + string(data))
		os.Exit(0)
	case "pwd":
		wd, err := os.Getwd()
		if err != nil {
			_, _ = os.Stderr.WriteString(err.Error())
			os.Exit(1)
		}
		_, _ = os.Stdout.WriteString(wd)
		os.Exit(0)
	case "env":
		if len(cmdArgs) < 2 {
			os.Exit(2)
		}
		parts := make([]string, 0, len(cmdArgs)-1)
		for _, k := range cmdArgs[1:] {
			parts = append(parts, k+"="+os.Getenv(k))
		}
		_, _ = os.Stdout.WriteString(strings.Join(parts, "|"))
		os.Exit(0)
	case "sleep":
		if len(cmdArgs) < 4 {
			os.Exit(2)
		}
		ms, _ := strconv.Atoi(cmdArgs[1])
		_, _ = os.Stdout.WriteString(cmdArgs[2])
		_, _ = os.Stderr.WriteString(cmdArgs[3])
		time.Sleep(time.Duration(ms) * time.Millisecond)
		os.Exit(0)
	case "upper":
		data, _ := io.ReadAll(os.Stdin)
		_, _ = os.Stdout.WriteString(strings.ToUpper(string(data)))
		os.Exit(0)
	case "binary":
		_, _ = os.Stdout.Write([]byte{0x00, 0xff, 0xfe, 0x80, 'o', 'k'})
		os.Exit(0)
	case "cat":
		_, _ = io.Copy(os.Stdout, os.Stdin)
		os.Exit(0)
	case "spam":
		chunk := bytes.Repeat([]byte("spam-line\n"), 256)
		for {
			_, err := os.Stdout.Write(chunk)
			if err != nil {
				// Fallback if SIGPIPE did not already terminate the process
				os.Exit(141)
			}
		}
	case "head1":
		r := bufio.NewReader(os.Stdin)
		line, _ := r.ReadString('\n')
		_, _ = os.Stdout.WriteString(line)
		os.Exit(0)
	case "stage":
		if len(cmdArgs) < 5 {
			os.Exit(2)
		}
		stderrMsg := cmdArgs[1]
		exitCode, _ := strconv.Atoi(cmdArgs[2])
		copyStdin := cmdArgs[3] == "1"
		extraOut := cmdArgs[4]
		if stderrMsg != "" {
			_, _ = os.Stderr.WriteString(stderrMsg)
		}
		if copyStdin {
			_, _ = io.Copy(os.Stdout, os.Stdin)
		}
		if extraOut != "" {
			_, _ = os.Stdout.WriteString(extraOut)
		}
		os.Exit(exitCode)
	default:
		_, _ = fmt.Fprintf(os.Stderr, "unknown helper subcommand: %s", cmdArgs[0])
		os.Exit(2)
	}
}

func TestCoreCmdExecution(t *testing.T) {
	helperBin := os.Args[0]

	t.Run("captures stdout and stderr as Bytes, fails fast on non-zero exit, and supports allow_nonzero", func(t *testing.T) {
		t.Setenv("GO_WANT_HELPER_PROCESS", "1")
		env := setupTestEnv(t)
		code := fmt.Sprintf(`
import core [->]
import core/cmd [command run Exit]

def ok_res (run %q ["-test.run=^TestHelperProcess$" "--" "streams" "hello-out" "hello-err" "0"])
def ok_summary
    match ok_res
        (Error e)
            "ERR:".concat (e.message)
        (Ok out)
            "|".join [((out.ok?).to_str) ((:code out).to_str) ((:stdout out).to_utf8_lossy) ((:stderr out).to_utf8_lossy)]

def fail_res
    -> (command %q ["-test.run=^TestHelperProcess$" "--"])
        .push_arg "streams"
        .push_args ["bad-out" "bad-err" "42"]
        .run

def fail_summary
    match fail_res
        (Error (Exit _ out))
            "|".join ["EXIT" ((out.ok?).to_str) ((:code out).to_str) ((:stdout out).to_utf8_lossy) ((:stderr out).to_utf8_lossy)]
        (Error e)
            "OTHER:".concat (e.message)
        (Ok _)
            "UNEXPECTED_OK"

def allowed_res
    -> (command %q ["-test.run=^TestHelperProcess$" "--" "streams" "ok-out" "ok-err" "7"])
        :allow_nonzero true
        .run

def allowed_summary
    match allowed_res
        (Error e)
            "ERR:".concat (e.message)
        (Ok out)
            "|".join ["ALLOW" ((out.ok?).to_str) ((:code out).to_str) ((:stdout out).to_utf8_lossy) ((:stderr out).to_utf8_lossy)]

" || ".join [ok_summary fail_summary allowed_summary]
`, helperBin, helperBin, helperBin)

		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "true|0|hello-out|hello-err || EXIT|false|42|bad-out|bad-err || ALLOW|false|7|ok-out|ok-err", val.String())
	})

	t.Run("stdin_str and stdin_bytes pass Bytes directly to subprocess", func(t *testing.T) {
		t.Setenv("GO_WANT_HELPER_PROCESS", "1")
		env := setupTestEnv(t)
		code := fmt.Sprintf(`
import core [->]
import core/cmd [command]

def r1
    -> (command %q ["-test.run=^TestHelperProcess$" "--" "stdin"])
        .stdin_str "hello from sero"
        .run
        .map (fn [out] ((:stdout out).to_utf8_lossy))

def raw ((Bytes.from_vec [0 255 254 128]).unwrap_or ("".to_bytes))
def r2
    -> (command %q ["-test.run=^TestHelperProcess$" "--" "cat"])
        .stdin_bytes raw
        .run
        .map (fn [out] ((:stdout out).= raw))

[r1 r2]
`, helperBin, helperBin)

		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "[ (Ok stdin:hello from sero) (Ok true) ]", val.String())
	})

	t.Run("dir sets working directory and validates missing or non-directory paths", func(t *testing.T) {
		t.Setenv("GO_WANT_HELPER_PROCESS", "1")
		tmpDir := t.TempDir()
		resolvedTmpDir, err := filepath.EvalSymlinks(tmpDir)
		require.NoError(t, err)

		tmpFile := filepath.Join(tmpDir, "not_a_dir.txt")
		require.NoError(t, os.WriteFile(tmpFile, []byte("hi"), 0o644))
		missingDir := filepath.Join(tmpDir, "does_not_exist")

		env := setupTestEnv(t)
		code := fmt.Sprintf(`
import core [->]
import core/cmd [command NotFound Invalid]

def dir %q
def push_arg "pwd"
def ok_wd
    match (-> (command %q ["-test.run=^TestHelperProcess$" "--"]) (.push_arg push_arg) (:dir (Some dir)) (.run))
        (Error e)
            "ERR:".concat (e.message)
        (Ok out)
            (:stdout out).to_utf8_lossy

def missing_kind
    match (-> (command %q ["-test.run=^TestHelperProcess$" "--" "pwd"]) (:dir (Some %q)) (.run))
        (Error (NotFound _))
            "not_found"
        _
            "UNEXPECTED"

def file_kind
    match (-> (command %q ["-test.run=^TestHelperProcess$" "--" "pwd"]) (:dir (Some %q)) (.run))
        (Error (Invalid _))
            "invalid"
        _
            "UNEXPECTED"

"|".join [ok_wd missing_kind file_kind]
`, tmpDir, helperBin, helperBin, missingDir, helperBin, tmpFile)

		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, resolvedTmpDir+"|not_found|invalid", val.String())
	})

	t.Run("env layers over os.Environ and clear_env isolates environment", func(t *testing.T) {
		t.Setenv("SERO_CMD_INHERITED", "parent-val")
		t.Setenv("SERO_CMD_OVERRIDE", "old-val")
		env := setupTestEnv(t)
		code := fmt.Sprintf(`
import core [->]
import core/cmd [command]

def layered
    -> (command %q ["-test.run=^TestHelperProcess$" "--" "env" "SERO_CMD_INHERITED" "SERO_CMD_OVERRIDE" "SERO_CMD_ADDED"])
        .push_env "GO_WANT_HELPER_PROCESS" "1"
        .push_env "SERO_CMD_OVERRIDE" "new-val"
        .push_env "SERO_CMD_ADDED" "extra"
        .run

def cleared
    -> (command %q ["-test.run=^TestHelperProcess$" "--" "env" "SERO_CMD_INHERITED" "SERO_CMD_ADDED"])
        :clear_env true
        .push_env "GO_WANT_HELPER_PROCESS" "1"
        .push_env "SERO_CMD_ADDED" "only-this"
        .run

def s1
    match layered
        (Error e)
            "ERR:".concat (e.message)
        (Ok out)
            (:stdout out).to_utf8_lossy

def s2
    match cleared
        (Error e)
            "ERR:".concat (e.message)
        (Ok out)
            (:stdout out).to_utf8_lossy

" || ".join [s1 s2]
`, helperBin, helperBin)

		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "SERO_CMD_INHERITED=parent-val|SERO_CMD_OVERRIDE=new-val|SERO_CMD_ADDED=extra || SERO_CMD_INHERITED=|SERO_CMD_ADDED=only-this", val.String())
	})

	t.Run("timeout_ms kills slow process with Timeout and preserves partial Bytes output", func(t *testing.T) {
		t.Setenv("GO_WANT_HELPER_PROCESS", "1")
		env := setupTestEnv(t)
		code := fmt.Sprintf(`
import core [->]
import core/cmd [command Timeout]

def res
    -> (command %q ["-test.run=^TestHelperProcess$" "--" "sleep" "5000" "part-out" "part-err"])
        :timeout_ms (Some 150)
        .run

match res
    (Error (Timeout out))
        "|".join ["timeout" ((:code out).to_str) ((:stdout out).to_utf8_lossy) ((:stderr out).to_utf8_lossy)]
    _
        "UNEXPECTED"
`, helperBin)

		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "timeout|-1|part-out|part-err", val.String())
	})

	t.Run("validation errors and missing binary classification", func(t *testing.T) {
		env := setupTestEnv(t)
		code := fmt.Sprintf(`
import core [->]
import core/cmd [command run Output ExecError Invalid NotFound]

anno tag_err [(Result Output ExecError)] Str
defn tag_err [r]
    match r
        (Error (Invalid _))
            "invalid"
        (Error (NotFound _))
            "not_found"
        _
            "other"

def k_empty (tag_err (run "" []))
def k_zero_timeout (tag_err (-> (command %q []) (:timeout_ms (Some 0)) (.run)))
def k_empty_env_key (tag_err (-> (command %q []) (.push_env "" "v") (.run)))
def k_eq_env_key (tag_err (-> (command %q []) (.push_env "A=B" "v") (.run)))
def k_empty_dir (tag_err (-> (command %q []) (:dir (Some "")) (.run)))
def k_not_found (tag_err (run "lm_definitely_nonexistent_binary_9f8e7d6c" []))

"|".join [k_empty k_zero_timeout k_empty_env_key k_eq_env_key k_empty_dir k_not_found]
`, helperBin, helperBin, helperBin, helperBin)

		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "invalid|invalid|invalid|invalid|invalid|not_found", val.String())
	})

	t.Run("__cmd_exec is module-private and WithIsolatedModules cleanly reloads core/cmd", func(t *testing.T) {
		mod, err := LoadModule("core/cmd")
		require.NoError(t, err)
		_, exported := mod.Exports["__cmd_exec"]
		assert.False(t, exported, "__cmd_exec must not be exported by core/cmd")
		_, streamExported := mod.Exports["__cmd_exec_stream"]
		assert.False(t, streamExported, "__cmd_exec_stream must not be exported by core/cmd")
		for _, expected := range []string{
			"Stdin", "Default", "Inherit", "Null", "FromBytes", "FromPipe",
			"Command", "Output",
			"ExecError", "Exit", "NotFound", "PermissionDenied", "Timeout", "Invalid", "OsError",
			"command", "run", "exec", "$", "$!", "build_cmd_ast",
		} {
			assert.Contains(t, mod.Exports, expected)
		}

		// Importing __cmd_exec explicitly must fail.
		env := setupTestEnv(t)
		_, err = evalTestCode(t, env, nil, `import core/cmd [__cmd_exec]`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "does not export '__cmd_exec'")

		// Calling __cmd_exec directly without import must fail.
		env2 := setupTestEnv(t)
		_, err = evalTestCode(t, env2, nil, `
import core/cmd [command]
__cmd_exec []
`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "__cmd_exec")

		// WithIsolatedModules must re-invoke the native preloader cleanly.
		t.Setenv("GO_WANT_HELPER_PROCESS", "1")
		WithIsolatedModules(func() {
			isoEnv := setupTestEnv(t)
			val, isoErr := evalTestCode(t, isoEnv, nil, fmt.Sprintf(`
import core/cmd [run]

match (run %q ["-test.run=^TestHelperProcess$" "--" "echo" "isolated"])
    (Error e)
        "ERR:".concat (e.message)
    (Ok out)
        (:stdout out).to_utf8_lossy
`, helperBin))
			require.NoError(t, isoErr)
			assert.Equal(t, "isolated", val.String())
		})
	})

	t.Run("low-level cmdExec rejects negative timeout and NUL bytes", func(t *testing.T) {
		mkReq := func(program string, args []string, dir *string, envPairs [][2]string, timeout *int64) *ast.List {
			argNodes := make([]ast.Node, len(args))
			for i, a := range args {
				argNodes[i] = &ast.String{Value: a, Type: ast.AStrType}
			}
			envNodes := make([]ast.Node, len(envPairs))
			for i, kv := range envPairs {
				envNodes[i] = &ast.Vector{
					Value: []ast.Node{
						&ast.String{Value: kv[0], Type: ast.AStrType},
						&ast.String{Value: kv[1], Type: ast.AStrType},
					},
				}
			}
			var dirNode ast.Node = ast.NoneValue()
			if dir != nil {
				dirNode = ast.SomeValue(&ast.String{Value: *dir, Type: ast.AStrType})
			}
			var timeoutNode ast.Node = ast.NoneValue()
			if timeout != nil {
				timeoutNode = ast.SomeValue(&ast.Number{Value: *timeout, Type: ast.AIntType})
			}
			entry := func(k string, v ast.Node) *ast.StructField {
				return &ast.StructField{Key: &ast.Keyword{Value: k, Type: ast.AKeywordType}, Value: v}
			}
			stage := &ast.Struct{
				Token: &tokens.Token{Type: tokens.STRUCT, Literal: "{}"},
				Entries: map[string]*ast.StructField{
					":program":       entry(":program", &ast.String{Value: program, Type: ast.AStrType}),
					":args":          entry(":args", &ast.Vector{Value: argNodes}),
					":dir":           entry(":dir", dirNode),
					":env":           entry(":env", &ast.Vector{Value: envNodes}),
					":clear_env":     entry(":clear_env", &ast.Boolean{Value: false, Type: ast.ABoolType}),
					":stdin_mode":    entry(":stdin_mode", &ast.Keyword{Value: ":default", Type: ast.AKeywordType}),
					":stdin_bytes":   entry(":stdin_bytes", ast.NewBytesOwned(nil)),
					":timeout_ms":    entry(":timeout_ms", timeoutNode),
					":allow_nonzero": entry(":allow_nonzero", &ast.Boolean{Value: false, Type: ast.ABoolType}),
				},
			}
			return &ast.List{Value: []ast.Node{&ast.Vector{Value: []ast.Node{stage}}}}
		}

		neg := int64(-5)
		badDir := "a\x00b"
		cases := []struct {
			name string
			req  *ast.List
		}{
			{"negative timeout", mkReq("echo", nil, nil, nil, &neg)},
			{"NUL in program", mkReq("ec\x00ho", nil, nil, nil, nil)},
			{"NUL in arg", mkReq("echo", []string{"a\x00b"}, nil, nil, nil)},
			{"NUL in env key", mkReq("echo", nil, nil, [][2]string{{"K\x001", "v"}}, nil)},
			{"NUL in env val", mkReq("echo", nil, nil, [][2]string{{"K1", "v\x001"}}, nil)},
			{"NUL in dir", mkReq("echo", nil, &badDir, nil, nil)},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				resNode, err := cmdExec(tc.req)
				require.NoError(t, err)
				res, ok := resNode.(*ast.Struct)
				require.True(t, ok)
				assert.Equal(t, false, res.Entries[":ok"].Value.(*ast.Boolean).Value)
				assert.Equal(t, ":invalid", res.Entries[":err_kind"].Value.String())
			})
		}
	})
}

func TestCoreCmdDollarMacro(t *testing.T) {
	helperBin := os.Args[0]

	t.Run("standalone import core/cmd [$!] works hygienically with words, flags, ints, strings, and dot-chains", func(t *testing.T) {
		t.Setenv("GO_WANT_HELPER_PROCESS", "1")
		env := setupTestEnv(t)
		code := fmt.Sprintf(`
import core/cmd [$!]

def res ($! %q -test.run=^TestHelperProcess$ -- echo hello -n 5 "with spaces" "a|b" "|" main.go app.tar.gz .gitignore ./script.sh "~")
match res
    (Error e)
        "ERR:".concat (e.message)
    (Ok out)
        (:stdout out).to_utf8_lossy
`, helperBin)

		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "hello|-n|5|with spaces|a|b|||main.go|app.tar.gz|.gitignore|./script.sh|~", val.String())
	})

	t.Run("interpolation ~var, ~expr, ~(struct :field), ~..flags, and dynamic ~prog in $!", func(t *testing.T) {
		t.Setenv("GO_WANT_HELPER_PROCESS", "1")
		env := setupTestEnv(t)
		code := fmt.Sprintf(`
import core/cmd [$!]

struct User {:name Str}

def bin %q
def msg "initial commit"
def u (User {:name "alice"})
def flags ["-n" "5" "--oneline"]
def empty_flags []

def res ($! ~bin -test.run=^TestHelperProcess$ -- echo -m ~msg ~(1.+ 2) ~(:name u) ~..flags ~..empty_flags end)
match res
    (Error e)
        "ERR:".concat (e.message)
    (Ok out)
        (:stdout out).to_utf8_lossy
`, helperBin)

		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "-m|initial commit|3|alice|-n|5|--oneline|end", val.String())
	})

	t.Run("$ streams stdout and stderr live to ProcessContext and fails fast on non-zero exit", func(t *testing.T) {
		t.Setenv("GO_WANT_HELPER_PROCESS", "1")
		var outBuf, errBuf bytes.Buffer
		WithProcessContext(ProcessContext{Stdout: &outBuf, Stderr: &errBuf}, func() {
			env := setupTestEnv(t)
			code := fmt.Sprintf(`
import core/cmd [$ Exit]

def r1 ($ %q -test.run=^TestHelperProcess$ -- echo live stream)
def r2 ($ %q -test.run=^TestHelperProcess$ -- streams "" boom-stderr 7)
def s1
    match r1
        (Ok Nil)
            "ok"
        (Error _)
            "err"
def c2
    match r2
        (Ok Nil)
            0
        (Error (Exit _ {:code code}))
            code
        (Error _)
            0.- 1
[s1 c2]
`, helperBin, helperBin)
			val, err := evalTestCode(t, env, nil, code)
			require.NoError(t, err)
			assert.Equal(t, "[ ok 7 ]", val.String())
		})
		assert.Equal(t, "live|stream", outBuf.String())
		assert.Equal(t, "boom-stderr", errBuf.String())
	})

	t.Run("empty ($), ($!), and empty pipe stages return Invalid ExecError", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
import core/cmd [$ $! ExecError Invalid]

anno is_invalid [(Result a ExecError)] Bool
defn is_invalid [r]
    match r
        (Error (Invalid _))
            true
        _
            false

[
    (is_invalid ($))
    (is_invalid ($!))
    (is_invalid ($! | echo hi))
    (is_invalid ($! echo hi |))
    (is_invalid ($! echo hi | | echo bye))
]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "[ true true true true true ]", val.String())
	})

	t.Run("user macro emitting quasiquoted ($! ...) preserves normal ~ semantics", func(t *testing.T) {
		t.Setenv("GO_WANT_HELPER_PROCESS", "1")
		env := setupTestEnv(t)
		code := fmt.Sprintf(`
import core/cmd [$!]

defmacro run_helper [bin arg]
    `+"`"+`($! ~bin -test.run=^TestHelperProcess$ -- echo ~arg)

match (run_helper %q hello-from-macro)
    (Error e)
        "ERR:".concat (e.message)
    (Ok out)
        (:stdout out).to_utf8_lossy
`, helperBin)

		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "hello-from-macro", val.String())
	})

	t.Run("Phase 2 static type errors in $ and Command builders", func(t *testing.T) {
		cases := []struct {
			name    string
			code    string
			wantSub string
		}{
			{
				name: "undeclared variable in ~missing",
				code: `
import core/cmd [$]
$ echo ~missing
`,
				wantSub: "missing",
			},
			{
				name: "non-(Vec Str) spliced in ~..xs",
				code: `
import core/cmd [$]
def xs [1 2 3]
$ echo ~..xs
`,
				wantSub: "expected (Vec Str)",
			},
			{
				name: "wrong argument type to :timeout_ms",
				code: `
import core [->]
import core/cmd [command]
-> (command "echo" [])
    :timeout_ms "fast"
`,
				wantSub: "field :timeout_ms: expected (Option Int), got Str",
			},
			{
				name: "wrong argument type to :dir",
				code: `
import core [->]
import core/cmd [command]
-> (command "echo" [])
    :dir 123
`,
				wantSub: "field :dir: expected (Option Str), got Int",
			},
			{
				name: "wrong argument type to .push_arg",
				code: `
import core [->]
import core/cmd [command]
-> (command "echo" [])
    .push_arg 123
`,
				wantSub: "expected Str, got Int",
			},
			{
				name: "reading :stdout without narrowing Result via match",
				code: `
import core/cmd [$!]
def res ($! echo hi)
:stdout res
`,
				wantSub: "TypeError:",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				env := setupTestEnv(t)
				_, err := evalTestCode(t, env, nil, tc.code)
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantSub)
			})
		}
	})
}
