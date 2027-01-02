package testrunner

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeTempTestFile(t *testing.T, dir, relPath, content string) string {
	t.Helper()
	full := filepath.Join(dir, relPath)
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
	require.NoError(t, os.WriteFile(full, []byte(content), 0o644))
	return full
}

func TestDiscoverPatterns(t *testing.T) {
	tmp := t.TempDir()
	f1 := writeTempTestFile(t, tmp, "a_test.sr", "")
	f2 := writeTempTestFile(t, tmp, "sub/b_test.sr", "")
	f3 := writeTempTestFile(t, tmp, "sub/nested/c_test.sr", "")
	_ = writeTempTestFile(t, tmp, "sub/lib.sr", "")
	_ = writeTempTestFile(t, tmp, ".hidden/ignored_test.sr", "")

	t.Run("default empty pattern discovers recursively and skips hidden dirs", func(t *testing.T) {
		got, err := Discover(tmp, nil)
		require.NoError(t, err)
		assert.Equal(t, []string{f1, f2, f3}, got)
	})

	t.Run("exact directory discovers only direct *_test.sr files", func(t *testing.T) {
		got, err := Discover(tmp, []string{"sub"})
		require.NoError(t, err)
		assert.Equal(t, []string{f2}, got)
	})

	t.Run("dir/... discovers recursively under subdir", func(t *testing.T) {
		got, err := Discover(tmp, []string{"sub/..."})
		require.NoError(t, err)
		assert.Equal(t, []string{f2, f3}, got)
	})

	t.Run("single file path runs directly and deduplicates", func(t *testing.T) {
		got, err := Discover(tmp, []string{"sub/b_test.sr", "sub"})
		require.NoError(t, err)
		assert.Equal(t, []string{f2}, got)
	})

	t.Run("missing path returns error", func(t *testing.T) {
		_, err := Discover(tmp, []string{"does_not_exist"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cannot resolve test path")
	})
}

func TestRunFileExecutionFailuresAndPanicIsolation(t *testing.T) {
	tmp := t.TempDir()

	t.Run("passing nested suite with -run filter and verbose formatting", func(t *testing.T) {
		path := writeTempTestFile(t, tmp, "pass_test.sr", `
import core/testing [describe test all eq ok]

describe "math"
    describe "addition"
        test "adds ints"
            eq (1.+ 2) 3
        test "multiple checks"
            all
                eq (2.+ 2) 4
                ok (5.= 5)
    test "unrelated"
        ok true
`)
		full := RunFile(path, Options{})
		require.Empty(t, full.Error)
		assert.True(t, full.Passed())
		assert.Equal(t, 3, full.PassedCount())
		assert.Equal(t, 0, full.FailedCount())
		assert.Equal(t, "math/addition/adds ints", full.Cases[0].Name)
		assert.Equal(t, "math/addition/multiple checks", full.Cases[1].Name)
		assert.Equal(t, "math/unrelated", full.Cases[2].Name)

		filtered := RunFile(path, Options{RunPattern: "addition/"})
		require.Empty(t, filtered.Error)
		assert.Equal(t, 2, len(filtered.Cases))
		assert.Equal(t, "math/addition/adds ints", filtered.Cases[0].Name)

		var buf bytes.Buffer
		WriteFileReport(&buf, filtered, true)
		out := buf.String()
		assert.Contains(t, out, "=== RUN   math/addition/adds ints")
		assert.Contains(t, out, "--- PASS: math/addition/adds ints")
		assert.Contains(t, out, "ok  \t")
		assert.Contains(t, out, "(2 passed)")
	})

	t.Run("collects every failure from all and isolates panics per test case", func(t *testing.T) {
		path := writeTempTestFile(t, tmp, "fail_and_panic_test.sr", `
import core/testing [describe test all eq ok label]
import core/os [exit]

anno boom [Int] Int
defn boom [n]
    exit n
    0

describe "mixed"
    test "multi failure"
        all
            eq (1.+ 1) 3
            label "second" (ok false)
    test "panics cleanly"
        eq (boom 99) 0
    test "still runs after panic"
        eq (2.+ 3) 5
`)
		report := RunFile(path, Options{})
		require.Empty(t, report.Error)
		assert.False(t, report.Passed())
		assert.Equal(t, 1, report.PassedCount())
		assert.Equal(t, 2, report.FailedCount())
		require.Len(t, report.Cases, 3)

		assert.Equal(t, []Failure{
			{Message: "expected 3, got 2", Line: 13, Col: 13},
			{Message: "second: expected true, got false", Line: 14, Col: 28},
		}, report.Cases[0].Failures)
		assert.Equal(t, 11, report.Cases[0].Line)

		assert.Contains(t, report.Cases[1].Panic, "process exited with code 99")
		assert.Equal(t, 15, report.Cases[1].Line)
		assert.False(t, report.Cases[1].Passed())

		assert.True(t, report.Cases[2].Passed())

		var buf bytes.Buffer
		WriteFileReport(&buf, report, false)
		out := buf.String()
		assert.Contains(t, out, "--- FAIL: mixed/multi failure")
		assert.Contains(t, out, path+":13:13: expected 3, got 2\n"+
			"      12 |         all\n"+
			"    > 13 |             eq (1.+ 1) 3\n"+
			"         |             ^\n"+
			"      14 |             label \"second\" (ok false)\n")
		assert.Contains(t, out, path+":14:28: second: expected true, got false\n"+
			"      13 |             eq (1.+ 1) 3\n"+
			"    > 14 |             label \"second\" (ok false)\n"+
			"         |                            ^\n"+
			"      15 |     test \"panics cleanly\"\n")
		assert.Contains(t, out, "--- FAIL: mixed/panics cleanly")
		assert.Contains(t, out, ":15:")
		assert.Contains(t, out, "panic: process exited with code 99")
		assert.Contains(t, out, "    > 15 |     test \"panics cleanly\"\n")
		assert.Contains(t, out, "      16 |         eq (boom 99) 0\n")
		assert.NotContains(t, out, "still runs after panic")
		assert.Contains(t, out, "(1 passed, 2 failed)")
	})

	t.Run("captures per-assertion locations in pipelines, helpers, and file boundaries", func(t *testing.T) {
		path := writeTempTestFile(t, tmp, "locs_test.sr", `import core [->]
import core/testing [describe test all eq eq_at Check]

anno helper_eq [Int Int] Check
defn helper_eq [a b]
    eq a b

describe "locs"
    test "pipeline and helper"
        all
            -> 10
                .+ 5
                eq 99
            helper_eq 1 2
    test "zero loc falls back to test line"
        eq_at 1 2 0 0`)

		report := RunFile(path, Options{})
		require.Empty(t, report.Error)
		require.Len(t, report.Cases, 2)

		assert.Equal(t, []Failure{
			{Message: "expected 99, got 15", Line: 13, Col: 17},
			{Message: "expected 2, got 1", Line: 6, Col: 5},
		}, report.Cases[0].Failures)

		assert.Equal(t, []Failure{
			{Message: "expected 2, got 1", Line: 0, Col: 0},
		}, report.Cases[1].Failures)
		assert.Equal(t, 15, report.Cases[1].Line)

		var buf bytes.Buffer
		WriteFileReport(&buf, report, false)
		out := buf.String()
		assert.Contains(t, out, path+":13:17: expected 99, got 15\n"+
			"      12 |                 .+ 5\n"+
			"    > 13 |                 eq 99\n"+
			"         |                 ^\n"+
			"      14 |             helper_eq 1 2\n")
		assert.Contains(t, out, path+":6:5: expected 2, got 1\n"+
			"      5 | defn helper_eq [a b]\n"+
			"    > 6 |     eq a b\n"+
			"        |     ^\n"+
			"      7 | \n")
		assert.Contains(t, out, path+":15:")
		assert.Contains(t, out, "    > 15 |     test \"zero loc falls back to test line\"\n")
		assert.Contains(t, out, "      16 |         eq_at 1 2 0 0\n")
	})

	t.Run("writeSnippet clamps cleanly on first and last lines of file", func(t *testing.T) {
		lines := []string{"first line", "second line", "last line"}

		var firstBuf bytes.Buffer
		writeSnippet(&firstBuf, lines, 1, 7)
		assert.Equal(t, ""+
			"    > 1 | first line\n"+
			"        |       ^\n"+
			"      2 | second line\n", firstBuf.String())

		var lastBuf bytes.Buffer
		writeSnippet(&lastBuf, lines, 3, 1)
		assert.Equal(t, ""+
			"      2 | second line\n"+
			"    > 3 | last line\n"+
			"        | ^\n", lastBuf.String())
	})

	t.Run("rejects file that does not evaluate to a core/testing Test", func(t *testing.T) {
		path := writeTempTestFile(t, tmp, "non_test_test.sr", `
1.+ 2
`)
		report := RunFile(path, Options{})
		assert.False(t, report.Passed())
		assert.Contains(t, report.Error, "expected file to evaluate to a core/testing Test")
	})

	t.Run("surfaces Phase 2 static type error when test body does not return Check", func(t *testing.T) {
		path := writeTempTestFile(t, tmp, "bad_type_test.sr", `
import core/testing [describe test]

describe "bad"
    test "returns int instead of Check"
        1.+ 2
`)
		report := RunFile(path, Options{})
		assert.False(t, report.Passed())
		assert.Contains(t, report.Error, "TypeError:")
		assert.Contains(t, report.Error, "expected (Fn [] Check), got (Fn [] Int)")
	})
}

func TestRunCLIExitCodes(t *testing.T) {
	tmp := t.TempDir()
	passFile := writeTempTestFile(t, tmp, "ok_test.sr", `
import core/testing [describe test eq]

describe "cli"
    test "passes"
        eq 1 1
`)
	failFile := writeTempTestFile(t, tmp, "fail_test.sr", `
import core/testing [describe test eq]

describe "cli"
    test "fails"
        eq 1 2
`)

	var out, errBuf bytes.Buffer
	code := RunCLI([]string{passFile}, &out, &errBuf)
	assert.Equal(t, 0, code)
	assert.Empty(t, errBuf.String())
	assert.Contains(t, out.String(), "ok  \t")

	out.Reset()
	errBuf.Reset()
	code = RunCLI([]string{failFile}, &out, &errBuf)
	assert.Equal(t, 1, code)
	assert.Contains(t, out.String(), "FAIL\t")

	out.Reset()
	errBuf.Reset()
	code = RunCLI([]string{"-h"}, &out, &errBuf)
	assert.Equal(t, 0, code)
	assert.Contains(t, errBuf.String(), "Usage: sero test")

	out.Reset()
	errBuf.Reset()
	code = RunCLI([]string{"-run", "["}, &out, &errBuf)
	assert.Equal(t, 2, code)
	assert.Contains(t, errBuf.String(), "invalid -run regexp")
}

func TestRunFileLoadsPackageDevDepsAndRelativeImports(t *testing.T) {
	ws := t.TempDir()
	_ = writeTempTestFile(t, ws, "mocklib/pkg.xdn", "name \"mocklib\"\nuri \"https://github.com/org/mocklib\"\n")
	_ = writeTempTestFile(t, ws, "mocklib/src/mock.sr", "def stub_val 77\n")

	_ = writeTempTestFile(t, ws, "app/pkg.xdn", `name "app"
uri "https://github.com/alice/app"
dev_deps
    mock {:path "../mocklib"}
`)
	_ = writeTempTestFile(t, ws, "app/src/root.sr", "def root_bonus 5\n")
	_ = writeTempTestFile(t, ws, "app/src/sub/helper/h.sr", "def bonus 3\n")
	testPath := writeTempTestFile(t, ws, "app/src/sub/app_test.sr", `
import core/testing [describe test eq]
import app
import mock
import "./helper"

describe "pkg test"
    test "uses dev_deps, self package import, and relative import"
        eq ((mock/stub_val.+ helper/bonus).+ app/root_bonus) 85
`)

	report := RunFile(testPath, Options{})
	require.Empty(t, report.Error)
	assert.True(t, report.Passed())
	assert.Equal(t, 1, report.PassedCount())
}

func TestCoreStdlibTestsIgnoreParentPkgManifest(t *testing.T) {
	ws := t.TempDir()
	// Parent repo has a pkg.xdn with an uncached remote dev_dep (like sero repo + chore).
	_ = writeTempTestFile(t, ws, "pkg.xdn", `name "sero"
dev_deps
    chore {:git "github.com/sero-lang/chore" :version "v0.1.0"}
`)
	_ = writeTempTestFile(t, ws, "core/embed.go", "package core\n")
	testPath := writeTempTestFile(t, ws, "core/sample_test.sr", `
import core/testing [describe test eq]

describe "core offline"
    test "ignores parent repo pkg.xdn"
        eq (1.+ 2) 3
`)

	report := RunFile(testPath, Options{})
	require.Empty(t, report.Error)
	assert.True(t, report.Passed())
	assert.Equal(t, 1, report.PassedCount())
}
