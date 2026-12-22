package runner

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunCLIProfilingFlags(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "hi.sr")
	require.NoError(t, os.WriteFile(script, []byte("import core/io [println]\nprintln \"ok\"\n"), 0o644))

	cpuPath := filepath.Join(dir, "cpu.prof")
	memPath := filepath.Join(dir, "mem.prof")

	var stdout, stderr bytes.Buffer
	code := RunCLI([]string{"--cpuprofile", cpuPath, "--memprofile=" + memPath, "--pprof-addr", "127.0.0.1:0", script}, &stdout, &stderr)
	assert.Equal(t, 0, code)
	assert.Equal(t, "ok\n", stdout.String())
	assert.Contains(t, stderr.String(), "pprof listening on http://127.0.0.1:")

	cpuInfo, err := os.Stat(cpuPath)
	require.NoError(t, err)
	assert.Greater(t, cpuInfo.Size(), int64(0))

	memInfo, err := os.Stat(memPath)
	require.NoError(t, err)
	assert.Greater(t, memInfo.Size(), int64(0))
}

func TestRunCLIProfilingFlagsDoNotInterceptScriptFlags(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "args.sr")
	src := `import core/io [println]
import core/os [args]
println ((args).to_str)
`
	require.NoError(t, os.WriteFile(script, []byte(src), 0o644))

	var stdout, stderr bytes.Buffer
	code := RunCLI([]string{script, "--cpuprofile", "not-a-runner-flag"}, &stdout, &stderr)
	assert.Equal(t, 0, code)
	assert.Equal(t, "[ --cpuprofile not-a-runner-flag ]\n", stdout.String())
	assert.Empty(t, stderr.String())
}

func TestRunCLIProfilingFlagMissingValue(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := RunCLI([]string{"--cpuprofile"}, &stdout, &stderr)
	assert.Equal(t, 2, code)
	assert.Contains(t, stderr.String(), "requires a value")
}
