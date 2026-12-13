package repl

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func toRuneLines(s string) [][]rune {
	parts := strings.Split(s, "\n")
	out := make([][]rune, len(parts))
	for i, p := range parts {
		out[i] = []rune(p)
	}
	return out
}

func TestShouldSubmitSingleLine(t *testing.T) {
	cases := []struct {
		name   string
		input  string
		submit bool
	}{
		{"simple addition", "+ 1 2", true},
		{"complete let", "let x 10", true},
		{"complete anno", "anno add [Int Int] Int", true},
		{"complete inline defn", "defn add [x y] (+ x y)", true},
		{"complete tuple type", "type Point [Int Int]", true},
		{"complete parameterized type inline", "type Maybe [t] (Union Nil t)", true},
		{"complete inline impl", "impl Printable Int (defn show [n] (str n))", true},
		{"unclosed paren", "+ 1 (+ 2 3", false},
		{"unclosed bracket", "[1 2", false},
		{"unclosed brace", "type User {", false},
		{"unclosed string", `let s "hello`, false},
		{"defn header", "defn add [x y]", false},
		{"bare defn submits for immediate error", "defn", true},
		{"defmacro header", "defmacro unless [c ..body]", false},
		{"bare defmacro submits for immediate error", "defmacro", true},
		{"protocol header", "protocol Printable [a]", false},
		{"impl header", "impl Printable Int", false},
		{"multi-param impl header", "impl Merge Str Int Str", false},
		{"match header", "match x", false},
		{"thread-first header", "-> auser", false},
		{"thread-first inline", "-> auser :id", true},
		{"thread-last header", "->> xs", false},
		{"cond header", "cond", false},
		{"do header", "do", false},
		{"let without value", "let greeting", false},
		{"local header", "local [x 1]", false},
		{"local inline", "local [x 1] (+ x 2)", true},
		{"derive header", "derive [Eq]", false},
		{"anno without type", "anno greet", false},
		{"type without body", "type ExprTree", false},
		{"parameterized type without body", "type Maybe [t]", false},
		{"two-param type without body", "type Result [e t]", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lines := toRuneLines(tc.input)
			got := ShouldSubmit(lines, 0, len(lines[0]))
			assert.Equal(t, tc.submit, got)
		})
	}
}

func TestShouldSubmitMultiLineAndNextLineIndent(t *testing.T) {
	// defn header auto-indents to 1 level (4 spaces)
	lines := toRuneLines("defn add [x y]")
	assert.Equal(t, 1, NextLineIndent(lines, 0))

	// inside defn body: non-empty indented line stays at 1 level and does not submit yet
	lines = toRuneLines("defn add [x y]\n    + x y")
	assert.False(t, ShouldSubmit(lines, 1, len(lines[1])))
	assert.Equal(t, 1, NextLineIndent(lines, 1))

	// trailing blank/whitespace-only line submits
	lines = toRuneLines("defn add [x y]\n    + x y\n    ")
	assert.True(t, ShouldSubmit(lines, 2, len(lines[2])))

	// cursor not on last line never submits
	assert.False(t, ShouldSubmit(lines, 1, len(lines[1])))

	// impl -> defn -> body indentation levels
	lines = toRuneLines("impl Printable Int\n    defn show [n]")
	assert.Equal(t, 2, NextLineIndent(lines, 1))

	// inherent impl -> defn -> body indentation levels
	lines = toRuneLines("impl User\n    defn greet [u prefix]")
	assert.Equal(t, 2, NextLineIndent(lines, 1))

	// match pattern arm auto-indents to level 2, inline arm stays at level 1
	lines = toRuneLines("match x\n    (Int n)")
	assert.Equal(t, 2, NextLineIndent(lines, 1))

	lines = toRuneLines("match x\n    (Str s) s")
	assert.Equal(t, 1, NextLineIndent(lines, 1))

	// struct block opens with `{` (+1 level) and submits on closing `}` at column 0
	lines = toRuneLines("struct User {")
	assert.Equal(t, 1, NextLineIndent(lines, 0))

	lines = toRuneLines("struct User {\n    name Str\n}")
	assert.True(t, ShouldSubmit(lines, 2, len(lines[2])))

	// digit-grouped int as match pattern stays a single token and auto-indents the arm body
	lines = toRuneLines("match n\n    1,000")
	assert.Equal(t, 2, NextLineIndent(lines, 1))

	// leading-comma continuation line does not open a new block even if followed by a block keyword
	lines = toRuneLines("defn f []\n    list a\n    , do")
	assert.Equal(t, 1, NextLineIndent(lines, 2))
}
