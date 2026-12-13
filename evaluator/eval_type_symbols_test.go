package evaluator

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
	"github.com/stretchr/testify/assert"
)

func TestUnifiedTypeSymbols(t *testing.T) {
	t.Run("quoted primitive type names are equal symbols", func(t *testing.T) {
		tests := []struct {
			code     string
			expected string
		}{
			{code: `= 'Int 'Int`, expected: "true"},
			{code: `= 'Str 'Str`, expected: "true"},
			{code: `= 'Bool 'Bool`, expected: "true"},
			{code: `= 'Nil 'Nil`, expected: "true"},
			{code: `= 'Symbol 'Symbol`, expected: "true"},
			{code: `= 'Keyword 'Keyword`, expected: "true"},
			{code: `= 'Int 'Str`, expected: "false"},
			{code: `= 'List 'List`, expected: "true"},
		}
		for _, test := range tests {
			env := ast.NewEnvironment()
			mustLoadBuiltins(t, env)
			p := parser.NewParser(test.code)
			p.Parse()
			var emptyErrors []*parser.ParserError
			assert.Equal(t, emptyErrors, p.Errors)
			evaluated, err := Eval(p.Program, env, nil)
			if err != nil {
				t.Fatalf("Eval error for %q: %s", test.code, err)
			}
			assert.Equal(t, test.expected, evaluated.String(), "for %q", test.code)
		}
	})

	t.Run("Symbol type in equality, type aliases, map types, and match", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
type Status Symbol
type Headers (Map Symbol Str)

anno label [Status] Str
defn label [s]
    match (unwrap s)
        (Symbol k)
            if (= k 'ok) "good" "other"

let s (Status 'ok)
if (= 'a 'a) (label s) "fail"
`
		p := parser.NewParser(code)
		p.Parse()
		var emptyErrors []*parser.ParserError
		assert.Equal(t, emptyErrors, p.Errors)
		evaluated, err := Eval(p.Program, env, nil)
		if err != nil {
			t.Fatalf("Eval error: %s", err)
		}
		assert.Equal(t, "good", evaluated.String())
	})

	t.Run("Keyword type in equality, match, and protocol dispatch", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
type Tag Keyword
type Headers (Map Keyword Str)

protocol Printable [a]
    anno show [a] Str

impl Printable Keyword
    defn show [kw]
        kw.to_str

anno describe [Keyword] Str
defn describe [k]
    match k
        :ok
            "good"
        _
            "other"

let t1 (Tag :ok)
let kw (unwrap t1)
if (= :a :a) (":".join [(describe kw) (:id.show)]) "fail"
`
		p := parser.NewParser(code)
		p.Parse()
		var emptyErrors []*parser.ParserError
		assert.Equal(t, emptyErrors, p.Errors)
		evaluated, err := Eval(p.Program, env, nil)
		if err != nil {
			t.Fatalf("Eval error: %s", err)
		}
		assert.Equal(t, "good::id", evaluated.String())
	})

	t.Run("match on bare built-in types resolved from env", func(t *testing.T) {
		tests := []struct {
			code     string
			expected string
		}{
			{
				code: `
match 'hello
    Symbol
        "sym"
`,
				expected: "sym",
			},
			{
				code: `
match :hello
    Keyword
        "kw"
`,
				expected: "kw",
			},
			{
				code: `
match '(1 2)
    (List xs)
        xs.first
`,
				expected: "(Some 1)",
			},
			{
				code: `
match [1 2]
    Vec
        "vec"
`,
				expected: "vec",
			},
			{
				code: `
match {:a 1}
    Struct
        "struct"
`,
				expected: "struct",
			},
		}
		for _, test := range tests {
			env := ast.NewEnvironment()
			mustLoadBuiltins(t, env)
			p := parser.NewParser(test.code)
			p.Parse()
			var emptyErrors []*parser.ParserError
			assert.Equal(t, emptyErrors, p.Errors)
			evaluated, err := Eval(p.Program, env, nil)
			if err != nil {
				t.Fatalf("Eval error for %q: %s", test.code, err)
			}
			assert.Equal(t, test.expected, evaluated.String())
		}
	})

	t.Run("built-in type constructors in value position", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
let n (Int 42)
let s (Str "ok")
if (= s "ok") n 0
`
		p := parser.NewParser(code)
		p.Parse()
		var emptyErrors []*parser.ParserError
		assert.Equal(t, emptyErrors, p.Errors)
		evaluated, err := Eval(p.Program, env, nil)
		if err != nil {
			t.Fatalf("Eval error: %s", err)
		}
		assert.Equal(t, "42", evaluated.String())
	})
}
