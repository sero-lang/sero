package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/evaluator"
	"github.com/sero-lang/sero/parser"
	"github.com/sero-lang/sero/typechecker"
	"github.com/stretchr/testify/require"
)

type docBlock struct {
	file      string
	startLine int
	mode      string // "run" (default), "check", "skip"
	expect    string
	code      string
}

func collectDocFiles(t *testing.T) []string {
	t.Helper()
	var files []string
	for _, p := range []string{"readme.md", "docs/index.md", "docs/.vitepress/theme/QuickTaste.md", "docs/getting-started.md", "docs/cheatsheet.md"} {
		if _, err := os.Stat(p); err == nil {
			files = append(files, p)
		}
	}
	for _, dir := range []string{"docs/lang", "docs/std"} {
		matches, err := filepath.Glob(filepath.Join(dir, "*.md"))
		require.NoError(t, err)
		sort.Strings(matches)
		files = append(files, matches...)
	}
	return files
}

func extractSeroBlocks(file string, content string) []docBlock {
	lines := strings.Split(content, "\n")
	var blocks []docBlock

	pendingMode := "run"
	pendingExpect := ""

	for i := 0; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])

		if strings.HasPrefix(trimmed, "<!--") && strings.HasSuffix(trimmed, "-->") {
			inner := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(trimmed, "<!--"), "-->"))
			switch {
			case inner == "doc:skip":
				pendingMode = "skip"
			case inner == "doc:check":
				pendingMode = "check"
			case strings.HasPrefix(inner, "doc:expect "):
				pendingExpect = strings.TrimSpace(strings.TrimPrefix(inner, "doc:expect "))
			}
			continue
		}

		if strings.HasPrefix(trimmed, "```sero") {
			startLine := i + 2 // 1-based first code line
			var body []string
			for i++; i < len(lines); i++ {
				if strings.TrimSpace(lines[i]) == "```" {
					break
				}
				body = append(body, lines[i])
			}
			blocks = append(blocks, docBlock{
				file:      file,
				startLine: startLine,
				mode:      pendingMode,
				expect:    pendingExpect,
				code:      strings.Join(body, "\n") + "\n",
			})
			pendingMode = "run"
			pendingExpect = ""
			continue
		}

		if trimmed != "" {
			// Reset directives if prose separates comment from fence.
			pendingMode = "run"
			pendingExpect = ""
		}
	}
	return blocks
}

// TestDocExamples verifies that every runnable ```sero code block in
// readme.md and docs/ parses, macro-expands, type-checks, and evaluates cleanly.
func TestDocExamples(t *testing.T) {
	files := collectDocFiles(t)
	require.NotEmpty(t, files, "expected documentation markdown files")

	checked := 0
	for _, file := range files {
		raw, err := os.ReadFile(file)
		require.NoError(t, err)
		blocks := extractSeroBlocks(file, string(raw))

		for idx, b := range blocks {
			if b.mode == "skip" {
				continue
			}
			checked++
			name := fmt.Sprintf("%s#block%d(L%d)", file, idx+1, b.startLine)
			t.Run(name, func(t *testing.T) {
				p := parser.NewParser(b.code)
				p.Parse()
				require.Empty(t, p.Errors, "parse errors in %s:\n%s", name, b.code)

				evaluator.WithIsolatedModules(func() {
					var stdout, stderr bytes.Buffer
					ctx := evaluator.ProcessContext{
						Args:   []string{},
						Stdout: &stdout,
						Stderr: &stderr,
					}
					evaluator.WithProcessContext(ctx, func() {
						env := ast.NewEnvironment()
						_, err := evaluator.LoadBuiltins(env)
						require.NoError(t, err)
						require.NoError(t, evaluator.LoadCorePrelude(env))

						if b.mode == "check" {
							expanded, err := evaluator.MacroExpand(p.Program, env, nil)
							require.NoError(t, err, "macro expand error in %s:\n%s", name, b.code)
							tenv := typechecker.FromEnv(env)
							tc := typechecker.New(evaluator.LoadModule)
							_, _, err = tc.Check(expanded, tenv)
							require.NoError(t, err, "typecheck error in %s:\n%s", name, b.code)
							return
						}

						val, err := evaluator.Eval(p.Program, env, nil)
						require.NoError(t, err, "eval error in %s:\n%s", name, b.code)
						if b.expect != "" {
							require.Equal(t, b.expect, val.String(), "unexpected result in %s:\n%s", name, b.code)
						}
					})
				})
			})
		}
	}
	require.Greater(t, checked, 0, "expected at least one verified doc code block")
}
