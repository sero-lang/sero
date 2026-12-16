package typechecker

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDocValidAttachments(t *testing.T) {
	code := `
;; Adds two integers.
anno add [Int Int] Int
defn add [x y]
    x.+ y

anno sub [Int Int] Int
;; Subtracts b from a.
defn sub [a b]
    a.+ b

;; A macro helper.
defmacro id_macro [x]
    x

;; A user record.
struct User {
    ;; Full name.
    :name Str
    ;; Age in years.
    :age Int
}

;; A positive identifier.
type UserId Int

;; Transparent alias.
alias Name Str

;; Primary colors.
enum Color
    ;; Red channel.
    Red
    ;; Custom RGB color.
    Rgb Int Int

;; Printable values.
protocol Show [a]
    ;; Render as string.
    anno show [a] Str

impl User
    ;; Greet the user.
    anno greet [User Str] Str
    defn greet [u prefix]
        prefix.concat (u :name)

    anno label [User] Str
    ;; Label directly on msg.
    defn label [u]
        u :name

impl Show User
    ;; Show a user by name.
    defn show [u]
        u :name

impl Show Color
    defn show [c]
        match c
            Red
                "red"
            (Rgb _ _)
                "rgb"

;; Constant answer.
def answer 42

;; Unscoped do pass-through (as emitted by derive).
do
    struct Point {
        ;; X coordinate.
        :x Int
    }
    impl Show Point
        defn show [p]
            "point"

(doc "Explicit doc form.")
def explicit_val 1
`
	p := parser.NewParser(code)
	p.Parse()
	require.Empty(t, p.Errors)

	env := newTestTypeEnv()
	_, _, err := New(nil).Check(p.Program, env)
	require.NoError(t, err)

	// Verify static metadata captured on type definitions
	userBinding, ok := env.Get("User")
	require.True(t, ok)
	userDef := userBinding.Type.(*ast.NominalType).Def
	assert.Equal(t, "A user record.", userDef.Doc)
	st := userDef.Body.(*ast.StructType)
	assert.Equal(t, "Full name.", st.Entries[":name"].Doc)
	assert.Equal(t, "Age in years.", st.Entries[":age"].Doc)

	colorBinding, ok := env.Get("Color")
	require.True(t, ok)
	colorDef := colorBinding.Type.(*ast.EnumType).Def
	assert.Equal(t, "Primary colors.", colorDef.Doc)
	assert.Equal(t, "Red channel.", colorDef.Variant("Red").Doc)
	assert.Equal(t, "Custom RGB color.", colorDef.Variant("Rgb").Doc)

	showBinding, ok := env.Get("Show")
	require.True(t, ok)
	showProto := showBinding.Def.(*ast.Protocol)
	assert.Equal(t, "Printable values.", showProto.Doc)
	assert.Equal(t, "Render as string.", showProto.Methods["show"].Doc)

	greetMethod, ok := env.GetNominalMethod(userDef, "greet")
	require.True(t, ok)
	assert.Equal(t, "Greet the user.", greetMethod.Doc)
	assert.Equal(t, "Greet the user.", greetMethod.Fn.Doc)

	labelMethod, ok := env.GetNominalMethod(userDef, "label")
	require.True(t, ok)
	assert.Equal(t, "Label directly on msg.", labelMethod.Doc)
}

func TestDocErrors(t *testing.T) {
	cases := []struct {
		name      string
		code      string
		wantError string
	}{
		{
			name:      "doc with wrong arity",
			code:      "(doc \"a\" \"b\")\ndef x 1",
			wantError: "doc requires exactly 1 string literal argument",
		},
		{
			name:      "doc with non-string literal",
			code:      "(doc 123)\ndef x 1",
			wantError: "doc argument must be a string literal",
		},
		{
			name:      "duplicate doc comments before declaration",
			code:      ";; First.\n\n;; Second.\ndef x 1",
			wantError: "duplicate doc comment; previous doc comment was not attached to a declaration",
		},
		{
			name:      "doc on both anno and defn",
			code:      ";; On anno.\nanno f [Int] Int\n;; On defn.\ndefn f [x]\n    x",
			wantError: "duplicate doc comment; previous doc comment was not attached to a declaration",
		},
		{
			name:      "doc on anno followed by different defn",
			code:      ";; On f.\nanno f [Int] Int\nanno g [Int] Int\ndefn g [x]\n    x",
			wantError: "doc comment before 'anno f' must be followed by 'defn f'",
		},
		{
			name:      "doc on anno followed by non-matching defn",
			code:      "anno g [Int] Int\n;; On f.\nanno f [Int] Int\ndefn g [x]\n    x",
			wantError: "doc comment before 'anno f' does not match 'defn g'",
		},
		{
			name:      "doc on anno followed by def",
			code:      ";; On f.\nanno f [Int] Int\ndef x 1",
			wantError: "doc comment before 'anno f' must be followed by 'defn f'",
		},
		{
			name:      "doc before expression call",
			code:      ";; Stray.\n1.+ 2",
			wantError: "doc comment must precede a declaration",
		},
		{
			name:      "doc before impl block",
			code:      "struct S {:x Int}\n;; Not allowed on impl.\nimpl S\n    anno f [S] Int\n    defn f [s]\n        s :x",
			wantError: "doc comment must precede a declaration",
		},
		{
			name:      "doc before if expression",
			code:      ";; Stray.\nif true\n    1\n    2",
			wantError: "doc comment must precede a declaration",
		},
		{
			name:      "doc before let expression",
			code:      ";; Stray.\nlet [x 1]\n    x",
			wantError: "doc comment must precede a declaration",
		},
		{
			name:      "doc on wildcard def",
			code:      ";; Cannot doc wildcard.\ndef _ 1",
			wantError: "doc comment cannot attach to wildcard def binding",
		},
		{
			name:      "dangling doc at end of file",
			code:      "def x 1\n;; Dangling.",
			wantError: "dangling doc comment not followed by a declaration",
		},
		{
			name:      "dangling doc at end of defn body",
			code:      "anno f [Int] Int\ndefn f [x]\n    def y x\n    ;; Dangling.",
			wantError: "dangling doc comment at end of block",
		},
		{
			name:      "dangling doc inside if branch",
			code:      "if true\n    ;; Dangling.\ndef x 1",
			wantError: "dangling doc comment at end of if branch",
		},
		{
			name:      "dangling doc in protocol",
			code:      "protocol P [a]\n    anno f [a] Int\n    ;; Dangling.",
			wantError: "dangling doc comment at end of protocol P",
		},
		{
			name:      "duplicate doc in protocol",
			code:      "protocol P [a]\n    ;; One.\n\n    ;; Two.\n    anno f [a] Int",
			wantError: "duplicate doc comment in protocol P",
		},
		{
			name:      "dangling doc in enum",
			code:      "enum E\n    A\n    ;; Dangling.",
			wantError: "dangling doc comment at end of enum E",
		},
		{
			name:      "duplicate doc in enum",
			code:      "enum E\n    ;; One.\n\n    ;; Two.\n    A",
			wantError: "duplicate doc comment in enum E",
		},
		{
			name:      "dangling doc in inherent impl",
			code:      "struct S {:x Int}\nimpl S\n    anno f [S] Int\n    defn f [s]\n        s :x\n    ;; Dangling.",
			wantError: "dangling doc comment at end of impl S",
		},
		{
			name:      "duplicate doc on inherent impl anno and msg",
			code:      "struct S {:x Int}\nimpl S\n    ;; On anno.\n    anno f [S] Int\n    ;; On msg.\n    defn f [s]\n        s :x",
			wantError: "duplicate doc comment for function 'f' in impl S",
		},
		{
			name:      "dangling doc in protocol impl",
			code:      "protocol P [a]\n    anno f [a] Int\nimpl P Int\n    defn f [x]\n        x\n    ;; Dangling.",
			wantError: "dangling doc comment at end of impl P",
		},
		{
			name:      "doc comment inside struct value literal",
			code:      "def s {\n    ;; Not allowed in values.\n    :a 1\n}",
			wantError: "doc comments are not allowed inside struct value literals",
		},
		{
			name:      "doc comment inside struct value literal with expected type",
			code:      "struct S {:a Int}\ndef s (S {\n    ;; Not allowed.\n    :a 1\n})",
			wantError: "doc comments are not allowed inside struct value literals",
		},
		{
			name:      "doc comment inside struct destructuring pattern",
			code:      "def s {:a 1}\ndef {\n    ;; Not allowed.\n    :a x\n} s",
			wantError: "doc comments are not allowed inside struct patterns",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := parser.NewParser(tc.code)
			p.Parse()
			require.Empty(t, p.Errors, "unexpected parse error for %s", tc.name)
			_, _, err := New(nil).Check(p.Program, newTestTypeEnv())
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantError)
		})
	}
}

func TestDocAllowTrailingForREPL(t *testing.T) {
	p := parser.NewParser(";; Pending doc for next prompt.")
	p.Parse()
	require.Empty(t, p.Errors)

	env := newTestTypeEnv()
	checker := New(nil)
	checker.AllowTrailingDoc = true
	_, typ, err := checker.Check(p.Program, env)
	require.NoError(t, err)
	assert.Equal(t, ast.ANilType, typ)
	require.NotNil(t, env.PendingDoc())
	assert.Equal(t, "Pending doc for next prompt.", env.PendingDoc().Text)
}
