package runner

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCoreTaskEndToEnd(t *testing.T) {
	tmpDir := t.TempDir()
	scriptPath := filepath.Join(tmpDir, "tasks")
	script := `#!/usr/bin/env lm
import core/task [deftask run_cli exec]

deftask greet
    :doc "Print a greeting"
    :arg name Str "Person to greet"
    :kwarg times Int {:long "times" :short "n" :default 1 :desc "Repeat count"}
    :kwarg tag (Maybe Str) {:long "tag" :desc "Optional tag"}
    :flag loud {:long "loud" :short "l" :desc "Shout greeting"}
    println "hello " name " times=" times " tag=" tag " loud=" loud
    nil

deftask echo_cmd
    :doc "Run an echoed external command"
    :arg msg Str "Message to echo"
    exec printf "%s\\n" ~msg

deftask fail_cmd
    :doc "Run a failing external command"
    exec false

run_cli {:name "tasks" :desc "External project tasks" :default "greet"} [greet echo_cmd fail_cmd]
`
	require.NoError(t, os.WriteFile(scriptPath, []byte(script), 0o755))

	// Run from outside the lm repo to verify embedded core/ + core/task portability.
	origDir, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(tmpDir))
	defer func() { _ = os.Chdir(origDir) }()

	t.Run("--help lists tasks and description", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := RunFile(scriptPath, []string{"--help"}, &stdout, &stderr)
		assert.Equal(t, 0, code, "stderr: %s", stderr.String())
		assert.Empty(t, stderr.String())
		assert.Contains(t, stdout.String(), "External project tasks")
		assert.Contains(t, stdout.String(), "greet")
		assert.Contains(t, stdout.String(), "(default)")
	})

	t.Run("task --help documents parameter types and defaults", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := RunFile(scriptPath, []string{"greet", "--help"}, &stdout, &stderr)
		assert.Equal(t, 0, code, "stderr: %s", stderr.String())
		assert.Empty(t, stderr.String())
		assert.Contains(t, stdout.String(), "tasks greet <name: Str> [options...]")
		assert.Contains(t, stdout.String(), "-n, --times")
		assert.Contains(t, stdout.String(), "Int")
		assert.Contains(t, stdout.String(), "(default: 1)")
		assert.Contains(t, stdout.String(), "(Maybe Str)")
		assert.Contains(t, stdout.String(), "-l, --loud")
		assert.Contains(t, stdout.String(), "Bool")
	})

	t.Run("dispatches parsed typed args, kwargs, and flags hygienically", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := RunFile(scriptPath, []string{"greet", "-l", "alice", "--times", "3", "--tag=dev"}, &stdout, &stderr)
		assert.Equal(t, 0, code, "stderr: %s", stderr.String())
		assert.Empty(t, stderr.String())
		assert.Equal(t, "hello alice times=3 tag=dev loud=true\n", stdout.String())
	})

	t.Run("exec echoes command to stderr and streams stdout live", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := RunFile(scriptPath, []string{"echo_cmd", "hello world"}, &stdout, &stderr)
		assert.Equal(t, 0, code, "stderr: %s", stderr.String())
		assert.Equal(t, "hello world\n", stdout.String())
		assert.Equal(t, "+ printf %s\\n \"hello world\"\n", stderr.String())
	})

	t.Run("failing exec returns exit code 1 with error message", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := RunFile(scriptPath, []string{"fail_cmd"}, &stdout, &stderr)
		assert.Equal(t, 1, code)
		assert.Empty(t, stdout.String())
		assert.Contains(t, stderr.String(), "+ false\n")
		assert.Contains(t, stderr.String(), "error: command \"false\" exited with status 1\n")
	})

	t.Run("invalid CLI args return exit code 2 with task usage", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := RunFile(scriptPath, []string{"greet", "alice", "--times", "nope"}, &stdout, &stderr)
		assert.Equal(t, 2, code)
		assert.Empty(t, stdout.String())
		assert.Contains(t, stderr.String(), "error: invalid Int for --times: \"nope\"")
		assert.Contains(t, stderr.String(), "Usage:\n  tasks greet <name: Str> [options...]")
	})
}
