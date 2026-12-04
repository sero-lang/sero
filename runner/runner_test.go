package runner

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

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
		assert.Contains(t, stdout.String(), "lm run <file.x> [args...]")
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
		code := RunCLI([]string{"--bogus", "app.x"}, &stdout, &stderr)
		assert.Equal(t, 2, code)
		assert.Contains(t, stderr.String(), "Unknown flag: --bogus")
	})

	t.Run("nonexistent file exits 1", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := RunCLI([]string{"/nonexistent/path/app.x"}, &stdout, &stderr)
		assert.Equal(t, 1, code)
		assert.Contains(t, stderr.String(), "cannot read file")
	})

	t.Run("parse, type, and runtime errors write to stderr and exit 1", func(t *testing.T) {
		cases := []struct {
			name    string
			src     string
			wantSub string
		}{
			{name: "parse error", src: `let s "unterminated`, wantSub: "Parser error"},
			{name: "type error", src: `+ 1 "bad"`, wantSub: "TypeError:"},
			{name: "runtime panic", src: "match 1\n    2\n        \"two\"", wantSub: "Runtime panic:"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				path := writeTempScript(t, "err.x", tc.src)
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
import core/os [args eprintln]
println "args=" (args)
eprintln "stderr-line"
42
`
		path := writeTempScript(t, "echo_args.x", src)
		var stdout, stderr bytes.Buffer
		code := RunCLI([]string{path, "--help", "-p", "8080", "--", "--raw"}, &stdout, &stderr)
		assert.Equal(t, 0, code)
		// Final expression (42) is NOT auto-printed; only explicit print/println writes to stdout.
		assert.Equal(t, "args=[ --help -p 8080 -- --raw ]\n", stdout.String())
		assert.Equal(t, "stderr-line\n", stderr.String())
	})

	t.Run("supports core/os exit codes cleanly", func(t *testing.T) {
		src := `
import core/os [eprintln exit]
eprintln "bad input"
exit 42
println "unreachable"
`
		path := writeTempScript(t, "exit_script.x", src)
		var stdout, stderr bytes.Buffer
		code := RunCLI([]string{path}, &stdout, &stderr)
		assert.Equal(t, 42, code)
		assert.Empty(t, stdout.String())
		assert.Equal(t, "bad input\n", stderr.String())
	})

	t.Run("supports -- separator before filename starting with dash", func(t *testing.T) {
		src := `println "dash-file-ok"`
		path := writeTempScript(t, "-dash.x", src)
		var stdout, stderr bytes.Buffer
		code := RunCLI([]string{"--", path}, &stdout, &stderr)
		assert.Equal(t, 0, code)
		assert.Equal(t, "dash-file-ok\n", stdout.String())
		assert.Empty(t, stderr.String())
	})
}

func TestRunCLIMiniDefcmdFoundationSmokeTest(t *testing.T) {
	// Proves that all four foundation layers compose cleanly to implement a
	// clap-derive-style declarative macro in pure lm that generates:
	//   - a nominal typed options struct (DeployOpts)
	//   - formatted --help text with aligned docs and defaults
	//   - typed argv parsing (--flag val, --flag=val, -s val, boolean flags)
	//   - static Phase 2 checking of field accesses on `opts`
	//   - direct execution via `lm run` + `core/os`
	script := `
import core [-> cond and or Maybe Result Err]
import core/os [args eprintln exit]

defmacro defcmd [cmd_name ..clauses]
    let lookup_entry
        fn [self target entries fallback]
            match (car entries)
                Nil
                    fallback
                pair
                    match pair
                        [k v]
                            if (= k target)
                                v
                                self self target (cdr entries) fallback
    let flag_field_kw
        fn [raw]
            Keyword ((raw.trim_prefix "--").replace "-" "_")
    let capitalize_str
        fn [s]
            match (s.slice 0 1)
                Nil
                    ""
                first
                    match (s.slice 1 (s.len))
                        Nil
                            first.upper
                        rest
                            concat (first.upper) rest
    let pad_right
        fn [self s width]
            if ((s.len).< width)
                self self (concat s " ") width
                s

    let cmd_str (str cmd_name)
    let struct_sym (Symbol (concat (capitalize_str cmd_str) "Opts"))
    let parse_sym (Symbol (concat "parse_" cmd_str))
    let help_sym (Symbol (concat cmd_str "_help"))
    let run_sym (Symbol (concat "run_" cmd_str))
    let opts_tmp (gensym "opts")

    let find_doc
        fn [self cs]
            match (car cs)
                Nil
                    ""
                c
                    if (= (car c) 'doc)
                        car (cdr c)
                        self self (cdr cs)

    let find_run
        fn [self cs]
            match (car cs)
                Nil
                    '()
                c
                    if (= (car c) 'run)
                        cdr c
                        self self (cdr cs)

    let collect_flags
        fn [self cs]
            match (car cs)
                Nil
                    '()
                c
                    if (= (car c) 'flag)
                        cons (cdr c) (self self (cdr cs))
                        self self (cdr cs)

    let doc_text (find_doc find_doc clauses)
    let run_clause (find_run find_run clauses)
    let run_params (car run_clause)
    let run_param (run_params.get 0)
    let run_body (cdr run_clause)
    let flags (collect_flags collect_flags clauses)

    let build_struct_fields
        fn [self fs]
            match (car fs)
                Nil
                    '()
                f
                    let flag_name (str (car f))
                    let flag_type (car (cdr f))
                    let kw (flag_field_kw flag_name)
                    cons [kw flag_type] (self self (cdr fs))

    let build_defaults
        fn [self fs]
            match (car fs)
                Nil
                    '()
                f
                    let flag_name (str (car f))
                    let opts_ast (car (cdr (cdr f)))
                    let kw (flag_field_kw flag_name)
                    let entries (opts_ast.entries)
                    let def_val (lookup_entry lookup_entry :default entries nil)
                    cons [kw def_val] (self self (cdr fs))

    let build_help_lines
        fn [self fs]
            match (car fs)
                Nil
                    ""
                f
                    let flag_name (str (car f))
                    let opts_ast (car (cdr (cdr f)))
                    let entries (opts_ast.entries)
                    let short_sym (lookup_entry lookup_entry :short entries nil)
                    let fdoc (str (lookup_entry lookup_entry :doc entries ""))
                    let label
                        match short_sym
                            Nil
                                concat "    " flag_name
                            s
                                concat "  " (str s) ", " flag_name
                    concat (pad_right pad_right label 16) fdoc "\n" (self self (cdr fs))

    let build_step_if
        fn [self fs tok_sym next_sym acc_sym idx_sym loop_sym]
            match (car fs)
                Nil
                    ` + "`" + `(Err (concat "unknown flag: " ~tok_sym))
                f
                    let flag_name (str (car f))
                    let flag_type (car (cdr f))
                    let opts_ast (car (cdr (cdr f)))
                    let kw (flag_field_kw flag_name)
                    let entries (opts_ast.entries)
                    let short_sym (lookup_entry lookup_entry :short entries nil)
                    let short_str
                        match short_sym
                            Nil
                                ""
                            s
                                str s
                    let eq_prefix (concat flag_name "=")
                    let match_flag
                        if (= short_str "")
                            ` + "`" + `(= ~tok_sym ~flag_name)
                            ` + "`" + `(or (= ~tok_sym ~flag_name) (= ~tok_sym ~short_str))
                    let rest_expr (self self (cdr fs) tok_sym next_sym acc_sym idx_sym loop_sym)
                    if (= flag_type 'Bool)
                        ` + "`" + `(if ~match_flag
                            (~loop_sym (~acc_sym ~kw true) ((. ~idx_sym +) 1))
                            ~rest_expr)
                        do
                            let eq_branch
                                ` + "`" + `(if ((. ~tok_sym starts_with?) ~eq_prefix)
                                    (match ((. ~tok_sym split_once) "=")
                                        (Nil (Err "bad flag"))
                                        ([k v]
                                            (match ((. v parse_int))
                                                (Nil (Err (concat "invalid int for " ~flag_name ": " v)))
                                                (parsed (~loop_sym (~acc_sym ~kw parsed) ((. ~idx_sym +) 1))))))
                                    ~rest_expr)
                            ` + "`" + `(if ~match_flag
                                (match ~next_sym
                                    (Nil (Err (concat "missing value for " ~flag_name)))
                                    (raw
                                        (match ((. raw parse_int))
                                            (Nil (Err (concat "invalid int for " ~flag_name ": " raw)))
                                            (parsed (~loop_sym (~acc_sym ~kw parsed) ((. ~idx_sym +) 2))))))
                                ~eq_branch)

    let struct_body (Struct (build_struct_fields build_struct_fields flags))
    let default_body (Struct (build_defaults build_defaults flags))
    let help_str (concat "Usage: " cmd_str " [flags]\n\n" doc_text "\n\nFlags:\n" (build_help_lines build_help_lines flags))
    let step_body (build_step_if build_step_if flags 'tok 'next 'acc 'i 'step)

    ` + "`" + `(do
        (struct ~struct_sym ~struct_body)
        (anno ~help_sym [] Str)
        (defn ~help_sym []
            ~help_str)
        (anno ~parse_sym [(Vec Str)] (Result Str ~struct_sym))
        (defn ~parse_sym [argv]
            (anno step [~struct_sym Int] (Result Str ~struct_sym))
            (defn step [acc i]
                (match (argv.get i)
                    (Nil acc)
                    (tok
                        (let next (argv.get (i.+ 1)))
                        ~step_body)))
            (step (~struct_sym ~default_body) 0))
        (anno ~run_sym [(Vec Str)] Nil)
        (defn ~run_sym [argv]
            (let wants_help
                (and ((argv.len).> 0)
                    (or (= (argv.get 0) "--help") (= (argv.get 0) "-h"))))
            (if wants_help
                (do
                    (print (~help_sym))
                    (exit 0))
                (match (~parse_sym argv)
                    ((Err msg)
                        (eprintln "error: " msg)
                        (exit 2))
                    (~opts_tmp
                        ((fn [(~struct_sym ~run_param)] ~..run_body) ~opts_tmp))))))

defcmd deploy
    doc "Deploy a service to an environment"
    flag --port Int {:short -p :default 8080 :doc "Port to listen on"}
    flag --dry-run Bool {:default false :doc "Print actions without executing"}
    run [opts]
        println "port=" (opts :port) " dry_run=" (opts :dry_run)

run_deploy (args)
`

	path := writeTempScript(t, "deploy.x", script)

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
		badPath := writeTempScript(t, "deploy_bad.x", badScript)
		var stdout, stderr bytes.Buffer
		code := RunCLI([]string{badPath}, &stdout, &stderr)
		assert.Equal(t, 1, code)
		assert.Contains(t, stderr.String(), "TypeError:")
		assert.Contains(t, stderr.String(), ":nonexistent")
	})
}

func TestRunCLIWithCoreCLI(t *testing.T) {
	script := `
import core/os os
import core/cli [args flags kwargs]

let raw (os.args)
let pos (args)
let fl (flags)
let kw (kwargs)
let env
    match (kw.get "env")
        Nil
            "none"
        v
            v
let missing
    match (kw.get "missing")
        Nil
            "nil"
        v
            v
println "raw=" raw
println "args=" pos
println "dry=" (fl.has? "dry-run") " v=" (fl.count "v")
println "env=" env " tags=" (kw.get_all "tag") " keys=" (kw.keys) " missing=" missing
`
	path := writeTempScript(t, "cli_demo.x", script)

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
			"env=prod tags=[ web api ] keys=[ env tag ] missing=nil\n",
		stdout.String(),
	)
}
