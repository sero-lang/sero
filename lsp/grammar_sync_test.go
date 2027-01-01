package lsp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/evaluator"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type tmRule struct {
	Name          string            `json:"name"`
	Match         string            `json:"match"`
	Begin         string            `json:"begin"`
	End           string            `json:"end"`
	Include       string            `json:"include"`
	Patterns      []tmRule          `json:"patterns"`
	Captures      map[string]tmRule `json:"captures"`
	BeginCaptures map[string]tmRule `json:"beginCaptures"`
	EndCaptures   map[string]tmRule `json:"endCaptures"`
}

type tmGrammar struct {
	Name       string            `json:"name"`
	ScopeName  string            `json:"scopeName"`
	FileTypes  []string          `json:"fileTypes"`
	Patterns   []tmRule          `json:"patterns"`
	Repository map[string]tmRule `json:"repository"`
}

func loadGrammar(t *testing.T, relPath string) tmGrammar {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", relPath))
	require.NoError(t, err, "read %s", relPath)
	var g tmGrammar
	require.NoError(t, json.Unmarshal(data, &g), "parse JSON %s", relPath)
	require.NotEmpty(t, g.ScopeName)
	require.NotEmpty(t, g.Patterns)
	require.NotEmpty(t, g.Repository)
	return g
}

// extractWordAlternatives pulls every literal branch out of `(?:a|b|c)` groups
// in a TextMate regex pattern.
func extractWordAlternatives(pattern string) map[string]bool {
	out := make(map[string]bool)
	re := regexp.MustCompile(`\(\?:([^()]+)\)`)
	for _, m := range re.FindAllStringSubmatch(pattern, -1) {
		for _, alt := range strings.Split(m[1], "|") {
			if alt != "" {
				out[alt] = true
			}
		}
	}
	return out
}

func collectAlternatives(rule tmRule) map[string]bool {
	out := extractWordAlternatives(rule.Match)
	for _, sub := range rule.Patterns {
		for k := range collectAlternatives(sub) {
			out[k] = true
		}
	}
	return out
}

func checkIncludes(t *testing.T, repo map[string]tmRule, rules []tmRule) {
	t.Helper()
	for _, r := range rules {
		if strings.HasPrefix(r.Include, "#") {
			key := strings.TrimPrefix(r.Include, "#")
			_, ok := repo[key]
			assert.True(t, ok, "repository missing referenced include %q", r.Include)
		}
		checkIncludes(t, repo, r.Patterns)
	}
}

func TestTextMateGrammarsValidAndIncludesResolve(t *testing.T) {
	for _, path := range []string{
		"editors/vscode/syntaxes/sero.tmLanguage.json",
		"editors/vscode/syntaxes/xdn.tmLanguage.json",
	} {
		t.Run(path, func(t *testing.T) {
			g := loadGrammar(t, path)
			checkIncludes(t, g.Repository, g.Patterns)
			for _, rule := range g.Repository {
				checkIncludes(t, g.Repository, rule.Patterns)
			}
		})
	}
}

func TestSeroGrammarSyncedWithSpecialFormsAndPrelude(t *testing.T) {
	g := loadGrammar(t, "editors/vscode/syntaxes/sero.tmLanguage.json")

	specialFormWords := collectAlternatives(g.Repository["special-forms"])
	quoteOps := g.Repository["quote-operators"]
	dotSel := g.Repository["dot-selector"]

	hasQuoteBacktick := false
	for _, p := range quoteOps.Patterns {
		if p.Match == "`" {
			hasQuoteBacktick = true
		}
	}
	hasDotOp := false
	for _, p := range dotSel.Patterns {
		if strings.Contains(p.Match, `(\.)`) {
			hasDotOp = true
		}
	}

	for _, form := range ast.SpecialForms {
		switch form {
		case ".":
			assert.True(t, hasDotOp, "sero.tmLanguage.json dot-selector must cover '.'")
		case "`":
			assert.True(t, hasQuoteBacktick, "sero.tmLanguage.json quote-operators must cover '`'")
		default:
			assert.True(t, specialFormWords[form], "sero.tmLanguage.json special-forms missing ast.SpecialForms entry %q", form)
		}
	}
	assert.True(t, specialFormWords["where"], "sero.tmLanguage.json special-forms missing contextual keyword 'where'")

	preludeCovered := make(map[string]bool)
	for _, key := range []string{"prelude-macros", "prelude-functions", "builtin-types", "prelude-variants"} {
		for w := range collectAlternatives(g.Repository[key]) {
			preludeCovered[w] = true
		}
	}
	for _, name := range evaluator.CorePreludeNames {
		assert.True(t, preludeCovered[name], "sero.tmLanguage.json missing evaluator.CorePreludeNames entry %q", name)
	}
}

func TestVSCodeLanguageConfiguration(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "editors/vscode/language-configuration.json"))
	require.NoError(t, err)

	var cfg struct {
		Comments struct {
			LineComment string `json:"lineComment"`
		} `json:"comments"`
		AutoClosingPairs []struct {
			Open  string `json:"open"`
			Close string `json:"close"`
		} `json:"autoClosingPairs"`
		IndentationRules struct {
			IncreaseIndentPattern string `json:"increaseIndentPattern"`
			DecreaseIndentPattern string `json:"decreaseIndentPattern"`
		} `json:"indentationRules"`
	}
	require.NoError(t, json.Unmarshal(data, &cfg))
	assert.Equal(t, ";", cfg.Comments.LineComment)
	for _, pair := range cfg.AutoClosingPairs {
		assert.NotEqual(t, "'", pair.Open, "single quote must not auto-close because 'sym is Lisp quote")
	}
	_, err = regexp.Compile(cfg.IndentationRules.IncreaseIndentPattern)
	assert.NoError(t, err, "increaseIndentPattern should be a valid regex")
	_, err = regexp.Compile(cfg.IndentationRules.DecreaseIndentPattern)
	assert.NoError(t, err, "decreaseIndentPattern should be a valid regex")
}

func TestVSCodePackageManifest(t *testing.T) {
	vscodeDir := filepath.Join("..", "editors", "vscode")
	data, err := os.ReadFile(filepath.Join(vscodeDir, "package.json"))
	require.NoError(t, err)

	var pkg struct {
		Contributes struct {
			Languages []struct {
				ID            string   `json:"id"`
				Extensions    []string `json:"extensions"`
				Configuration string   `json:"configuration"`
			} `json:"languages"`
			Grammars []struct {
				Language  string `json:"language"`
				ScopeName string `json:"scopeName"`
				Path      string `json:"path"`
			} `json:"grammars"`
		} `json:"contributes"`
	}
	require.NoError(t, json.Unmarshal(data, &pkg))
	require.Len(t, pkg.Contributes.Languages, 2)
	require.Len(t, pkg.Contributes.Grammars, 2)

	for _, lang := range pkg.Contributes.Languages {
		_, err := os.Stat(filepath.Join(vscodeDir, lang.Configuration))
		assert.NoError(t, err, "language %q configuration file must exist", lang.ID)
	}
	for _, g := range pkg.Contributes.Grammars {
		_, err := os.Stat(filepath.Join(vscodeDir, g.Path))
		assert.NoError(t, err, "grammar %q path must exist", g.ScopeName)
	}
}
