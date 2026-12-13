package parser

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParserDocComments(t *testing.T) {
	t.Run("top-level doc comment lowers to (doc ...)", func(t *testing.T) {
		code := ";; Adds two numbers.\n;; Returns their sum.\nanno add [Int Int] Int\ndefn add [x y]\n    + x y"
		p := NewParser(code)
		p.Parse()
		require.Empty(t, p.Errors)
		require.Len(t, p.Program.Value, 4) // do, (doc ...), (anno ...), (defn ...)

		docForm, ok := p.Program.Value[1].(*ast.List)
		require.True(t, ok)
		require.Len(t, docForm.Value, 2)
		assert.Equal(t, "doc", docForm.Value[0].TokenLiteral())
		strNode, ok := docForm.Value[1].(*ast.String)
		require.True(t, ok)
		assert.Equal(t, "Adds two numbers.\nReturns their sum.", strNode.Value)
		assert.Equal(t, 1, docForm.Token.Line)
		assert.Equal(t, 1, docForm.Token.Col)
	})

	t.Run("indented doc comment inside protocol and enum lowers to (doc ...)", func(t *testing.T) {
		code := `protocol Show [a]
    ;; Render a value.
    anno show [a] Str

enum Color
    ;; Primary red.
    Red
    ;; Primary green.
    Green`
		p := NewParser(code)
		p.Parse()
		require.Empty(t, p.Errors)
		require.Len(t, p.Program.Value, 3)

		protoForm := p.Program.Value[1].(*ast.List)
		require.Len(t, protoForm.Value, 5) // protocol, Show, [a], (doc ...), (anno ...)
		protoDoc := protoForm.Value[3].(*ast.List)
		assert.Equal(t, "doc", protoDoc.Value[0].TokenLiteral())
		assert.Equal(t, "Render a value.", protoDoc.Value[1].(*ast.String).Value)

		enumForm := p.Program.Value[2].(*ast.List)
		require.Len(t, enumForm.Value, 6) // enum, Color, (doc ...), (Red), (doc ...), (Green)
		assert.Equal(t, "doc", enumForm.Value[2].(*ast.List).Value[0].TokenLiteral())
		assert.Equal(t, "Primary red.", enumForm.Value[2].(*ast.List).Value[1].(*ast.String).Value)
		assert.Equal(t, "doc", enumForm.Value[4].(*ast.List).Value[0].TokenLiteral())
		assert.Equal(t, "Primary green.", enumForm.Value[4].(*ast.List).Value[1].(*ast.String).Value)
	})

	t.Run("doc comment inside quasiquoted block lowers to (doc ...)", func(t *testing.T) {
		code := "`do\n    ;; Generated doc.\n    let x 1"
		p := NewParser(code)
		p.Parse()
		require.Empty(t, p.Errors)
		require.Len(t, p.Program.Value, 2)
		qq := p.Program.Value[1].(*ast.List)
		require.Len(t, qq.Value, 2)
		doBody := qq.Value[1].(*ast.List)
		require.Len(t, doBody.Value, 3)
		docForm := doBody.Value[1].(*ast.List)
		assert.Equal(t, "doc", docForm.Value[0].TokenLiteral())
		assert.Equal(t, "Generated doc.", docForm.Value[1].(*ast.String).Value)
	})

	t.Run("struct field doc comments attach to StructField.Doc", func(t *testing.T) {
		code := `struct User {
    ;; Full display name.
    ;; Must be UTF-8.
    :name Str
    :age Int
}`
		p := NewParser(code)
		p.Parse()
		require.Empty(t, p.Errors)
		require.Len(t, p.Program.Value, 2)

		structForm := p.Program.Value[1].(*ast.List)
		st := structForm.Value[2].(*ast.Struct)
		nameField := st.Entries[":name"]
		require.NotNil(t, nameField)
		assert.Equal(t, "Full display name.\nMust be UTF-8.", nameField.Doc)
		require.NotNil(t, nameField.DocToken)
		assert.Equal(t, 2, nameField.DocToken.Line)
		assert.Equal(t, 5, nameField.DocToken.Col)

		ageField := st.Entries[":age"]
		require.NotNil(t, ageField)
		assert.Equal(t, "", ageField.Doc)
		assert.Nil(t, ageField.DocToken)
	})

	t.Run("struct doc comment errors", func(t *testing.T) {
		t.Run("duplicate doc before field", func(t *testing.T) {
			code := "struct User {\n    ;; First.\n\n    ;; Second.\n    :name Str\n}"
			p := NewParser(code)
			p.Parse()
			require.NotEmpty(t, p.Errors)
			assert.Contains(t, p.Errors[0].Error, "Duplicate doc comment before struct field")
		})

		t.Run("dangling doc at end of struct", func(t *testing.T) {
			code := "struct User {\n    :name Str\n    ;; Trailing.\n}"
			p := NewParser(code)
			p.Parse()
			require.NotEmpty(t, p.Errors)
			assert.Contains(t, p.Errors[0].Error, "Dangling doc comment at end of struct")
		})

		t.Run("doc between key and value", func(t *testing.T) {
			code := "struct User {\n    :name\n    ;; Between.\n    Str\n}"
			p := NewParser(code)
			p.Parse()
			require.NotEmpty(t, p.Errors)
			assert.Contains(t, p.Errors[0].Error, "Doc comment is not allowed between struct key and value")
		})
	})

	t.Run("cannot continue doc comment line with comma", func(t *testing.T) {
		code := ";; Hello\n, world"
		p := NewParser(code)
		p.Parse()
		require.NotEmpty(t, p.Errors)
		assert.Contains(t, p.Errors[0].Error, "Cannot continue a doc comment line with ','")
	})
}
