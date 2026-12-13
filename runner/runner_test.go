package runner

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/evaluator"
	"github.com/sero-lang/sero/tokens"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeTempScript(t *testing.T, name, src string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(path, []byte(src), 0o644))
	return path
}

func TestRunCLIFlagsAndErrors(t *testing.T) {
	t.Run("--help prints usage to stdout and exits 0", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := RunCLI([]string{"--help"}, &stdout, &stderr)
		assert.Equal(t, 0, code)
		assert.Contains(t, stdout.String(), "sero run <file.sr> [args...]")
		assert.Empty(t, stderr.String())
	})

	t.Run("missing file exits 2 with usage on stderr", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := RunCLI(nil, &stdout, &stderr)
		assert.Equal(t, 2, code)
		assert.Empty(t, stdout.String())
		assert.Contains(t, stderr.String(), "Missing source file argument")
	})

	t.Run("unknown flag before file exits 2", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := RunCLI([]string{"--bogus", "app.sr"}, &stdout, &stderr)
		assert.Equal(t, 2, code)
		assert.Contains(t, stderr.String(), "Unknown flag: --bogus")
	})

	t.Run("nonexistent file exits 1", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := RunCLI([]string{"/nonexistent/path/app.sr"}, &stdout, &stderr)
		assert.Equal(t, 1, code)
		assert.Contains(t, stderr.String(), "cannot read file")
	})

	t.Run("parse, type, and runtime errors write to stderr and exit 1", func(t *testing.T) {
		evaluator.RegisterNativeModulePreloader("runner_panic_mod", func(modEnv *ast.Environment) error {
			_, err := modEnv.Set("__boom", &ast.BuiltIn{
				Token: &tokens.Token{Type: "builtin", Literal: "__boom"},
				EvalFn: func(_ *ast.List) (ast.Node, error) {
					panic("synthetic runner panic")
				},
				Type: &ast.FnType{
					Args:       []ast.TypeAsserter{ast.AIntType},
					ReturnType: ast.AIntType,
				},
			})
			return err
		})
		cases := []struct {
			name    string
			src     string
			withMod bool
			wantSub string
		}{
			{name: "parse error", src: `let s "unterminated`, wantSub: "Parser error"},
			{name: "type error", src: `+ 1 "bad"`, wantSub: "TypeError:"},
			{name: "runtime panic", src: "import runner_panic_mod [boom]\nboom 1\n", withMod: true, wantSub: "Runtime panic:"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				path := writeTempScript(t, "err.sr", tc.src)
				if tc.withMod {
					modDir := filepath.Join(filepath.Dir(path), "runner_panic_mod")
					require.NoError(t, os.MkdirAll(modDir, 0o755))
					require.NoError(t, os.WriteFile(filepath.Join(modDir, "mod.sr"), []byte("anno boom [Int] Int\ndefn boom [x]\n    __boom x\n"), 0o644))
				}
				var stdout, stderr bytes.Buffer
				code := RunCLI([]string{path}, &stdout, &stderr)
				assert.Equal(t, 1, code)
				assert.Empty(t, stdout.String())
				assert.Contains(t, stderr.String(), tc.wantSub)
			})
		}
	})
}

func TestRunCLIScriptExecution(t *testing.T) {
	t.Run("passes trailing flags including --help and -- verbatim and separates stdout/stderr", func(t *testing.T) {
		src := `
import core [format]
import core/os [args]
import core/io [println eprintln]
println (format "args={}" (args))
eprintln "stderr-line"
42
`
		path := writeTempScript(t, "echo_args.sr", src)
		var stdout, stderr bytes.Buffer
		code := RunCLI([]string{path, "--help", "-p", "8080", "--", "--raw"}, &stdout, &stderr)
		assert.Equal(t, 0, code)
		// Final expression (42) is NOT auto-printed; only explicit print/println writes to stdout.
		assert.Equal(t, "args=[ --help -p 8080 -- --raw ]\n", stdout.String())
		assert.Equal(t, "stderr-line\n", stderr.String())
	})

	t.Run("supports core/os exit codes cleanly", func(t *testing.T) {
		src := `
import core/os [exit]
import core/io [println eprintln]
eprintln "bad input"
exit 42
println "unreachable"
`
		path := writeTempScript(t, "exit_script.sr", src)
		var stdout, stderr bytes.Buffer
		code := RunCLI([]string{path}, &stdout, &stderr)
		assert.Equal(t, 42, code)
		assert.Empty(t, stdout.String())
		assert.Equal(t, "bad input\n", stderr.String())
	})

	t.Run("supports -- separator before filename starting with dash", func(t *testing.T) {
		src := "import core/io [println]\nprintln \"dash-file-ok\"\n"
		path := writeTempScript(t, "-dash.sr", src)
		var stdout, stderr bytes.Buffer
		code := RunCLI([]string{"--", path}, &stdout, &stderr)
		assert.Equal(t, 0, code)
		assert.Equal(t, "dash-file-ok\n", stdout.String())
		assert.Empty(t, stderr.String())
	})
}

func TestRunCLIMiniDefcmdFoundationSmokeTest(t *testing.T) {
	// Proves that all four foundation layers compose cleanly to implement a
	// clap-derive-style declarative macro in pure sero that generates:
	//   - a nominal typed options struct (DeployOpts)
	//   - formatted --help text with aligned docs and defaults
	//   - typed argv parsing (--flag val, --flag=val, -s val, boolean flags)
	//   - static Phase 2 checking of field accesses on `opts`
	//   - direct execution via `sero run` + `core/os`
	script := `
import core [-> cond and or format]
import core/os [args exit]
import core/io [print println eprintln]

defmacro defcmd [cmd_name ..clauses]
    let unwrap_some
        fn [m]
            match m
                None
                    Nil
                (Some v)
                    v
    let lookup_entry
        fn [self target entries]
            match (entries.first)
                None
                    None
                (Some pair)
                    match pair
                        [k v]
                            if (= k target)
                                Some v
                                self self target (entries.rest)
    let flag_field_kw
        fn [raw]
            Keyword ((raw.trim_prefix "--").replace "-" "_")
    let capitalize_str
        fn [s]
            match (s.subs 0 1)
                None
                    ""
                (Some first)
                    match (s.subs 1 (s.count))
                        None
                            first.upper_case
                        (Some rest)
                            (first.upper_case).concat rest
    let pad_right
        fn [self s width]
            if ((s.count).< width)
                self self (s.concat " ") width
                s

    let cmd_str (cmd_name.to_str)
    let struct_sym (Symbol ((capitalize_str cmd_str).concat "Opts"))
    let parse_sym (Symbol ("parse_".concat cmd_str))
    let help_sym (Symbol (cmd_str.concat "_help"))
    let run_sym (Symbol ("run_".concat cmd_str))
    let opts_tmp (gensym "opts")

    let find_doc
        fn [self cs]
            match (cs.first)
                None
                    ""
                (Some c)
                    if (= (c.first) (Some 'doc))
                        unwrap_some ((c.rest).first)
                        self self (cs.rest)

    let find_run
        fn [self cs]
            match (cs.first)
                None
                    '()
                (Some c)
                    if (= (c.first) (Some 'run))
                        c.rest
                        self self (cs.rest)

    let collect_flags
        fn [self cs]
            match (cs.first)
                None
                    '()
                (Some c)
                    if (= (c.first) (Some 'flag))
                        (self self (cs.rest)).conj (c.rest)
                        self self (cs.rest)

    let doc_text (find_doc find_doc clauses)
    let run_clause (find_run find_run clauses)
    let run_params (unwrap_some (run_clause.first))
    let run_param (unwrap_some (run_params.nth 0))
    let run_body (run_clause.rest)
    let flags (collect_flags collect_flags clauses)

    let build_struct_fields
        fn [self fs]
            match (fs.first)
                None
                    '()
                (Some f)
                    let flag_name ((unwrap_some (f.first)).to_str)
                    let flag_type (unwrap_some ((f.rest).first))
                    let kw (flag_field_kw flag_name)
                    (self self (fs.rest)).conj [kw flag_type]

    let build_defaults
        fn [self fs]
            match (fs.first)
                None
                    '()
                (Some f)
                    let flag_name ((unwrap_some (f.first)).to_str)
                    let opts_ast (unwrap_some (((f.rest).rest).first))
                    let kw (flag_field_kw flag_name)
                    let entries (opts_ast.entries)
                    let def_val (unwrap_some (lookup_entry lookup_entry :default entries))
                    (self self (fs.rest)).conj [kw def_val]

    let build_help_lines
        fn [self fs]
            match (fs.first)
                None
                    ""
                (Some f)
                    let flag_name ((unwrap_some (f.first)).to_str)
                    let opts_ast (unwrap_some (((f.rest).rest).first))
                    let entries (opts_ast.entries)
                    let short_sym (lookup_entry lookup_entry :short entries)
                    let fdoc
                        match (lookup_entry lookup_entry :doc entries)
                            None
                                ""
                            (Some d)
                                d.to_str
                    let label
                        match short_sym
                            None
                                "    ".concat flag_name
                            (Some s)
                                "".join ["  " (s.to_str) ", " flag_name]
                    "".join [(pad_right pad_right label 16) fdoc "\n" (self self (fs.rest))]

    let build_step_if
        fn [self fs tok_sym next_sym acc_sym idx_sym loop_sym]
            match (fs.first)
                None
                    ` + "`" + `(Error ("unknown flag: ".concat ~tok_sym))
                (Some f)
                    let flag_name ((unwrap_some (f.first)).to_str)
                    let flag_type (unwrap_some ((f.rest).first))
                    let opts_ast (unwrap_some (((f.rest).rest).first))
                    let kw (flag_field_kw flag_name)
                    let entries (opts_ast.entries)
                    let short_sym (lookup_entry lookup_entry :short entries)
                    let short_str
                        match short_sym
                            None
                                ""
                            (Some s)
                                s.to_str
                    let eq_prefix (flag_name.concat "=")
                    let match_flag
                        if (= short_str "")
                            ` + "`" + `(= ~tok_sym ~flag_name)
                            ` + "`" + `(or (= ~tok_sym ~flag_name) (= ~tok_sym ~short_str))
                    let rest_expr (self self (fs.rest) tok_sym next_sym acc_sym idx_sym loop_sym)
                    if (= flag_type 'Bool)
                        ` + "`" + `(if ~match_flag
                            (~loop_sym (~acc_sym ~kw true) ((. ~idx_sym +) 1))
                            ~rest_expr)
                        do
                            let eq_branch
                                ` + "`" + `(if ((. ~tok_sym starts_with?) ~eq_prefix)
                                    (match ((. ~tok_sym split_once) "=")
                                        (None (Error "bad flag"))
                                        ((Some [k v])
                                            (match ((. v parse_int))
                                                (None (Error ("".join ["invalid int for " ~flag_name ": " v])))
                                                ((Some parsed) (~loop_sym (~acc_sym ~kw parsed) ((. ~idx_sym +) 1))))))
                                    ~rest_expr)
                            ` + "`" + `(if ~match_flag
                                (match ~next_sym
                                    (None (Error ("missing value for ".concat ~flag_name)))
                                    ((Some raw)
                                        (match ((. raw parse_int))
                                            (None (Error ("".join ["invalid int for " ~flag_name ": " raw])))
                                            ((Some parsed) (~loop_sym (~acc_sym ~kw parsed) ((. ~idx_sym +) 2))))))
                                ~eq_branch)

    let struct_body (Struct (build_struct_fields build_struct_fields flags))
    let default_body (Struct (build_defaults build_defaults flags))
    let help_str ("".join ["Usage: " cmd_str " [flags]\n\n" doc_text "\n\nFlags:\n" (build_help_lines build_help_lines flags)])
    let step_body (build_step_if build_step_if flags 'tok 'next 'acc 'i 'step)

    ` + "`" + `(do
        (struct ~struct_sym ~struct_body)
        (anno ~help_sym [] Str)
        (defn ~help_sym []
            ~help_str)
        (anno ~parse_sym [(Vec Str)] (Result ~struct_sym Str))
        (defn ~parse_sym [argv]
            (anno step [~struct_sym Int] (Result ~struct_sym Str))
            (defn step [acc i]
                (match (argv.nth i)
                    (None (Ok acc))
                    ((Some tok)
                        (let next (argv.nth (i.+ 1)))
                        ~step_body)))
            (step (~struct_sym ~default_body) 0))
        (anno ~run_sym [(Vec Str)] Nil)
        (defn ~run_sym [argv]
            (let wants_help
                (and ((argv.count).> 0)
                    (or (= (argv.nth 0) (Some "--help")) (= (argv.nth 0) (Some "-h")))))
            (if wants_help
                (do
                    (print (~help_sym))
                    (exit 0))
                (match (~parse_sym argv)
                    ((Error msg)
                        (eprintln ("error: ".concat msg))
                        (exit 2))
                    ((Ok ~opts_tmp)
                        ((fn [(~struct_sym ~run_param)] ~..run_body) ~opts_tmp))))))

defcmd deploy
    doc "Deploy a service to an environment"
    flag --port Int {:short -p :default 8080 :doc "Port to listen on"}
    flag --dry-run Bool {:default false :doc "Print actions without executing"}
    run [opts]
        println (format "port={} dry_run={}" (opts :port) (opts :dry_run))

run_deploy (args)
`

	path := writeTempScript(t, "deploy.sr", script)

	t.Run("--help displays name, doc, flags, and aligned flag docs", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := RunCLI([]string{path, "--help"}, &stdout, &stderr)
		assert.Equal(t, 0, code)
		assert.Empty(t, stderr.String())
		assert.Equal(t,
			"Usage: deploy [flags]\n\nDeploy a service to an environment\n\nFlags:\n  -p, --port    Port to listen on\n    --dry-run   Print actions without executing\n",
			stdout.String(),
		)
	})

	t.Run("defaults apply when no flags given", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := RunCLI([]string{path}, &stdout, &stderr)
		assert.Equal(t, 0, code)
		assert.Equal(t, "port=8080 dry_run=false\n", stdout.String())
		assert.Empty(t, stderr.String())
	})

	t.Run("long flag, short flag, = syntax, and bool flag all parse into typed struct", func(t *testing.T) {
		cases := []struct {
			args []string
			want string
		}{
			{args: []string{path, "--port", "9090", "--dry-run"}, want: "port=9090 dry_run=true\n"},
			{args: []string{path, "-p", "3000"}, want: "port=3000 dry_run=false\n"},
			{args: []string{path, "--port=4040", "--dry-run"}, want: "port=4040 dry_run=true\n"},
		}
		for _, tc := range cases {
			var stdout, stderr bytes.Buffer
			code := RunCLI(tc.args, &stdout, &stderr)
			assert.Equal(t, 0, code, "stderr: %s", stderr.String())
			assert.Equal(t, tc.want, stdout.String())
			assert.Empty(t, stderr.String())
		}
	})

	t.Run("invalid int flag writes error to stderr and exits 2", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := RunCLI([]string{path, "--port", "abc"}, &stdout, &stderr)
		assert.Equal(t, 2, code)
		assert.Empty(t, stdout.String())
		assert.Equal(t, "error: invalid int for --port: abc\n", stderr.String())
	})

	t.Run("Phase 2 statically rejects invalid field access on generated DeployOpts", func(t *testing.T) {
		badScript := script + "\nanno check_bad [DeployOpts] Int\ndefn check_bad [o]\n    o :nonexistent\n"
		badPath := writeTempScript(t, "deploy_bad.sr", badScript)
		var stdout, stderr bytes.Buffer
		code := RunCLI([]string{badPath}, &stdout, &stderr)
		assert.Equal(t, 1, code)
		assert.Contains(t, stderr.String(), "TypeError:")
		assert.Contains(t, stderr.String(), ":nonexistent")
	})
}

func TestRunCLIWithCoreCLI(t *testing.T) {
	script := `
import core [format]
import core/os os
import core/io [println]
import core/cli [args flags kwargs]

let raw (os/args)
let pos (args)
let fl (flags)
let kw (kwargs)
let env
    match (kw.get "env")
        None
            "none"
        (Some v)
            v
let missing
    match (kw.get "missing")
        None
            "none"
        (Some v)
            v
println (format "raw={}" raw)
println (format "args={}" pos)
println (format "dry={} v={}" (fl.has? "dry-run") (fl.count "v"))
println (format "env={} tags={} keys={} missing={}" env (kw.get_all "tag") (kw.keys) missing)
`
	path := writeTempScript(t, "cli_demo.sr", script)

	var stdout, stderr bytes.Buffer
	code := RunCLI([]string{
		path,
		"deploy",
		"--env", "prod",
		"--dry-run",
		"-vv",
		"--tag=web",
		"--tag", "api",
		"--",
		"--extra",
	}, &stdout, &stderr)

	assert.Equal(t, 0, code, "stderr: %s", stderr.String())
	assert.Empty(t, stderr.String())
	assert.Equal(t,
		"raw=[ deploy --env prod --dry-run -vv --tag=web --tag api -- --extra ]\n"+
			"args=[ deploy --extra ]\n"+
			"dry=true v=2\n"+
			"env=prod tags=[ web api ] keys=[ env tag ] missing=none\n",
		stdout.String(),
	)
}

func TestCorePreludeAutoImportedInScriptsAndModules(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "helper"), 0o755))

	// Module using derive, format, ->, cond, and, or, try, Empty with ZERO `import core [...]`.
	modSrc := `
derive [Eq ToStr]
    struct Item {:name Str :qty Int}

anno describe_item [Item] Str
defn describe_item [it]
    let status
        cond
            (and (= (it :qty) 0) (((it :name).empty?).not)) "out"
            (or ((it :qty).> 0) false) "in"
            else "empty"
    -> it
        :name
        (fn [n] (format "{}:{}({})" n (it :qty) status))
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "helper", "helper.sr"), []byte(modSrc), 0o644))

	// Script using prelude directly + idempotent explicit `import core [...]`.
	scriptSrc := `
import core [-> format derive Empty]
import core/io [println]
import "./helper" [Item describe_item]

anno ok_qty [Int] (Result Int Str)
defn ok_qty [n]
    if (n.>= 0) (Ok n) (Error "neg")

let res
    try [q (ok_qty 3)]
        Ok (describe_item (Item {:name "tea" :qty q}))

match res
    (Ok s)
        println (format "{} empty={}" s ([].empty?))
    (Error e)
        println e
`
	scriptPath := filepath.Join(dir, "main.sr")
	require.NoError(t, os.WriteFile(scriptPath, []byte(scriptSrc), 0o644))

	var stdout, stderr bytes.Buffer
	code := RunCLI([]string{scriptPath}, &stdout, &stderr)
	assert.Equal(t, 0, code, "stderr: %s", stderr.String())
	assert.Empty(t, stderr.String())
	assert.Equal(t, "tea:3(in) empty=true\n", stdout.String())
}
