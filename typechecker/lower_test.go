package typechecker

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
	"github.com/sero-lang/sero/tokens"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func checkAndLowerCode(t *testing.T, code string, env *TypeEnv) (ast.Node, ast.TypeAsserter, error) {
	t.Helper()
	p := parser.NewParser(code)
	p.Parse()
	require.Empty(t, p.Errors, "parse errors for:\n%s", code)
	if env == nil {
		env = newTestTypeEnv()
	}
	return New(nil).Check(p.Program, env)
}

func countUnloweredDots(node ast.Node) int {
	count := 0
	var walk func(ast.Node)
	walk = func(n ast.Node) {
		switch v := n.(type) {
		case *ast.PartialExpr:
			walk(v.Ref)
			walk(v.Receiver)
		case *ast.List:
			if len(v.Value) > 0 {
				if _, isQ := v.Value[0].(*ast.Quote); isQ {
					return
				}
				if sym, ok := v.Value[0].(*ast.Symbol); ok {
					if sym.Value == "quote" || sym.Value == "`" {
						return
					}
					if sym.Value == "." {
						count++
					}
				}
			}
			for _, el := range v.Value {
				walk(el)
			}
		case *ast.Vector:
			for _, el := range v.Value {
				walk(el)
			}
		case *ast.Struct:
			for _, kv := range v.Entries {
				walk(kv.Value)
			}
		}
	}
	walk(node)
	return count
}

func TestPhase2ASTLowering(t *testing.T) {
	t.Run("method call 3.+ 2 and qualified call Int.+ 3 2 both lower to uniform (Int.+ 3 2)", func(t *testing.T) {
		lowered, _, err := checkAndLowerCode(t, "3.+ 2\nInt.+ 3 2", nil)
		require.NoError(t, err)
		assert.Equal(t, 0, countUnloweredDots(lowered))

		prog := lowered.(*ast.List)
		require.Len(t, prog.Value, 3) // (do call1 call2)

		call1, ok := prog.Value[1].(*ast.List)
		require.True(t, ok)
		require.Len(t, call1.Value, 3)
		ref1, ok := call1.Value[0].(*ast.ResolvedRef)
		require.True(t, ok)
		assert.Equal(t, ast.ResolvedBuiltinFn, ref1.Kind)
		assert.Equal(t, "Int", ref1.BuiltinTag)
		assert.Equal(t, "+", ref1.Name)
		assert.Equal(t, "Int.+", ref1.String())
		assert.Equal(t, "3", call1.Value[1].String())
		assert.Equal(t, "2", call1.Value[2].String())

		call2, ok := prog.Value[2].(*ast.List)
		require.True(t, ok)
		require.Len(t, call2.Value, 3)
		ref2, ok := call2.Value[0].(*ast.ResolvedRef)
		require.True(t, ok)
		assert.Equal(t, "Int.+", ref2.String())
		assert.Equal(t, "3", call2.Value[1].String())
		assert.Equal(t, "2", call2.Value[2].String())
	})

	t.Run("bare-indented 0-arg dot call lowers to explicit call; non-0-arg dot lowers to PartialExpr or ResolvedRef", func(t *testing.T) {
		code := `
anno len_of [(Vec Int)] Int
defn len_of [xs]
    xs.count

anno make_add1 [] (Fn [Int] Int)
defn make_add1 []
    1.+

anno get_add [] (Fn [Int Int] Int)
defn get_add []
    Int.+
`
		lowered, _, err := checkAndLowerCode(t, code, nil)
		require.NoError(t, err)
		assert.Equal(t, 0, countUnloweredDots(lowered))

		prog := lowered.(*ast.List)
		// defn len_of -> body expr should be explicit call (Vec.count xs)
		defnLen := prog.Value[2].(*ast.List)
		lenBody, ok := defnLen.Value[3].(*ast.List)
		require.True(t, ok, "expected explicit call list for bare-indented xs.count, got %T", defnLen.Value[3])
		assert.Equal(t, tokens.LPAREN, lenBody.Token.Type)
		lenRef, ok := lenBody.Value[0].(*ast.ResolvedRef)
		require.True(t, ok)
		assert.Equal(t, "Vec.count", lenRef.String())
		require.Len(t, lenBody.Value, 2)

		// defn make_add1 -> body expr should be *ast.PartialExpr (not a call list)
		defnAdd1 := prog.Value[4].(*ast.List)
		pe, ok := defnAdd1.Value[3].(*ast.PartialExpr)
		require.True(t, ok, "expected *ast.PartialExpr for bare-indented 1.+, got %T", defnAdd1.Value[3])
		assert.Equal(t, "Int.+", pe.Ref.String())
		assert.Equal(t, "1", pe.Receiver.String())

		// defn get_add -> body expr should be bare *ast.ResolvedRef (not a call list)
		defnGetAdd := prog.Value[6].(*ast.List)
		ref, ok := defnGetAdd.Value[3].(*ast.ResolvedRef)
		require.True(t, ok, "expected bare *ast.ResolvedRef for bare-indented Int.+, got %T", defnGetAdd.Value[3])
		assert.Equal(t, "Int.+", ref.String())
	})

	t.Run("module-qualified value references and type methods lower to ResolvedRef", func(t *testing.T) {
		env := newTestTypeEnv()
		mod := ast.NewModule("math")
		mod.ModuleKey = "pkg:app@local::math"
		addFn := &ast.BuiltIn{
			Token: &tokens.Token{Type: "builtin", Literal: "add"},
			Type: &ast.FnType{
				Args:       []ast.TypeAsserter{ast.AIntType, ast.AIntType},
				ReturnType: ast.AIntType,
			},
		}
		mod.Exports["add"] = addFn
		env.SetReplace("math", Binding{Kind: BindModule, Def: mod})

		lowered, typ, err := checkAndLowerCode(t, "math/add (1.+ 2) 3", env)
		require.NoError(t, err)
		assert.Equal(t, "Int", ast.TypeName(typ))
		assert.Equal(t, 0, countUnloweredDots(lowered))

		prog := lowered.(*ast.List)
		call := prog.Value[1].(*ast.List)
		modRef, ok := call.Value[0].(*ast.ResolvedRef)
		require.True(t, ok)
		assert.Equal(t, ast.ResolvedModuleMember, modRef.Kind)
		assert.Equal(t, "math/add", modRef.String())
		assert.Equal(t, "pkg:app@local::math", modRef.ModuleKey)
		assert.Equal(t, addFn, modRef.ModuleValue)
	})

	t.Run("quasiquote unquotes lower inner expressions while keeping template dots raw", func(t *testing.T) {
		code := `
def xs (list 1 2)
` + "`((. ToStr to_str) ~(xs.count))"
		lowered, _, err := checkAndLowerCode(t, code, nil)
		require.NoError(t, err)

		prog := lowered.(*ast.List)
		qqForm := prog.Value[2].(*ast.List) // (` template)
		tmpl := qqForm.Value[1].(*ast.List) // ((. ToStr to_str) ~ (Vec.count xs))
		// First element is still raw (. ToStr to_str)
		rawDot := tmpl.Value[0].(*ast.List)
		assert.Equal(t, ".", rawDot.Value[0].(*ast.Symbol).Value)
		// Unquoted argument is lowered to (List.count xs)
		unquotedCall := tmpl.Value[2].(*ast.List)
		ref, ok := unquotedCall.Value[0].(*ast.ResolvedRef)
		require.True(t, ok)
		assert.Equal(t, "List.count", ref.String())
	})
}

func TestStaticDefMacroTypeCheckingAndLowering(t *testing.T) {
	t.Run("valid defmacro typechecks against implicit Expr / (List Expr) / &form / &doc and lowers its body", func(t *testing.T) {
		code := `
defmacro my_pair [a ..rest]
    def n ((rest.count).+ (&form.count))
    def d (&doc.unwrap_or "")
    ` + "`(list ~a ~n ~d)"
		lowered, _, err := checkAndLowerCode(t, code, nil)
		require.NoError(t, err)
		assert.Equal(t, 0, countUnloweredDots(lowered))
	})

	t.Run("rejects type error inside defmacro body", func(t *testing.T) {
		code := `
defmacro bad_add [x]
    Int.+ x 1
`
		_, _, err := checkAndLowerCode(t, code, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expected Int, got Expr")
	})

	t.Run("rejects non-Expr return type from defmacro", func(t *testing.T) {
		code := `
defmacro bad_ret [x]
    fn [] 1
`
		_, _, err := checkAndLowerCode(t, code, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "defmacro bad_ret: return type mismatch: expected Expr or (Result Expr (Vec MacroError)), got (Fn [] Int)")
	})

	t.Run("accepts defmacro returning (Result Expr (Vec MacroError))", func(t *testing.T) {
		code := `
defmacro checked [x]
    match x
        (Int n)
            Ok n
        (Symbol s)
            Ok ` + "`(list ~s)" + `
        other
            Error [(MacroError {:msg "expected Int or Symbol" :at other})]

defmacro ok_only [x]
    Ok x

defmacro err_only [x]
    Error [(MacroError {:msg "always fails"})]
`
		lowered, _, err := checkAndLowerCode(t, code, nil)
		require.NoError(t, err)
		assert.Equal(t, 0, countUnloweredDots(lowered))
	})

	t.Run("rejects defmacro mixing bare Expr with Error or returning bare MacroError", func(t *testing.T) {
		tests := []struct {
			name string
			code string
		}{
			{
				name: "mixed bare Expr and Error vec (forgot Ok)",
				code: `
defmacro forgot_ok [x]
    if (x.= 'a)
        1
        Error [(MacroError {:msg "bad" :at x})]
`,
			},
			{
				name: "bare MacroError without Vec brackets",
				code: `
defmacro bare_err [x]
    if (x.= 'a)
        Ok x
        Error (MacroError {:msg "bad" :at x})
`,
			},
			{
				name: "Ok wrapping non-Expr value",
				code: `
defmacro ok_fn [x]
    Ok (fn [] 1)
`,
			},
			{
				name: "Error vec with wrong element type",
				code: `
defmacro wrong_err_elem [x]
    Error ["not a MacroError"]
`,
			},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				_, _, err := checkAndLowerCode(t, tc.code, nil)
				require.Error(t, err)
				assert.Contains(t, err.Error(), "return type mismatch: expected Expr or (Result Expr (Vec MacroError))")
			})
		}
	})

	t.Run("rejects non-exhaustive match inside defmacro", func(t *testing.T) {
		code := `
defmacro bad_match [..xs]
    match xs
        (list)
            Nil
`
		_, _, err := checkAndLowerCode(t, code, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "non-exhaustive match on List")
	})
}
