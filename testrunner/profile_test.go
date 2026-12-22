package testrunner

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
	testFile := filepath.Join(dir, "sample_test.sr")
	src := `import core/testing [describe test eq]

describe "prof"
    test "adds"
        eq (1.+ 2) 3
`
	require.NoError(t, os.WriteFile(testFile, []byte(src), 0o644))

	cpuPath := filepath.Join(dir, "test_cpu.prof")
	memPath := filepath.Join(dir, "test_mem.prof")

	var stdout, stderr bytes.Buffer
	code := RunCLI([]string{"--cpuprofile", cpuPath, "--memprofile", memPath, testFile}, &stdout, &stderr)
	assert.Equal(t, 0, code, "stderr: %s", stderr.String())

	cpuInfo, err := os.Stat(cpuPath)
	require.NoError(t, err)
	assert.Greater(t, cpuInfo.Size(), int64(0))

	memInfo, err := os.Stat(memPath)
	require.NoError(t, err)
	assert.Greater(t, memInfo.Size(), int64(0))
}
