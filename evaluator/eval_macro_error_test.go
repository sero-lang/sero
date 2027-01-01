package evaluator

import (
	"errors"
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func evalMacroErrCode(t *testing.T, code string) (ast.Node, error) {
	t.Helper()
	p := parser.NewParser(code)
	p.Parse()
	require.Empty(t, p.Errors, "unexpected parse errors for:\n%s", code)
	env := ast.NewEnvironment()
	mustLoadBuiltins(t, env)
	require.NoError(t, LoadCorePrelude(env))
	return Eval(p.Program, env, nil)
}

func TestMacroError(t *testing.T) {
	t.Run("MacroError struct defaults, field access, Eq, ToStr, and core export", func(t *testing.T) {
		code := `
import core [MacroError]

def e1 (MacroError {:msg "oops"})
def e2 (MacroError {:msg "oops" :at 'bad_sym})
def e3 (MacroError {:msg "oops" :at 'bad_sym})
def e4 (MacroError {:msg "other" :at 'bad_sym})

[
    (:msg e1)
    (:at e1)
    (:at e2)
    (e2.= e3)
    (e2.= e4)
    (e1.= e2)
    (e1.to_str)
    (e2.to_str)
]
`
		res, err := evalMacroErrCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, `[ oops Nil bad_sym true false false (MacroError {:at Nil :msg oops}) (MacroError {:at bad_sym :msg oops}) ]`, res.String())
	})

	t.Run("defmacro returning Ok expands normally", func(t *testing.T) {
		code := `
defmacro checked_add [a b]
    match [a b]
        [(Int x) (Int y)]
            Ok ` + "`(~x.+ ~y)" + `
        _
            Error [(MacroError {:msg "checked_add requires two Int literals" :at &form})]

checked_add 10 32
`
		res, err := evalMacroErrCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "42", res.String())
	})

	t.Run("omitted :at falls back to macro call site token", func(t *testing.T) {
		code := `defmacro fail_here [x]
    Error [(MacroError {:msg "bad call"})]

fail_here 123
`
		_, err := evalMacroErrCode(t, code)
		require.Error(t, err)
		assert.Equal(t, "Eval: 4:1: bad call\n", err.Error())
	})

	t.Run("explicit :at pins exact child node including postfix dot, indented list, and literal Nil", func(t *testing.T) {
		t.Run("postfix dot expression starts at receiver and spans full chain", func(t *testing.T) {
			code := `defmacro check_ref [target]
    Error [(MacroError {:msg "unknown ref" :at target})]

check_ref worker.typo
`
			_, err := evalMacroErrCode(t, code)
			require.Error(t, err)
			var evalErr *EvalError
			require.True(t, errors.As(err, &evalErr))
			assert.Equal(t, "Eval: 4:11: unknown ref\n", err.Error())
			require.NotNil(t, evalErr.Token)
			assert.Equal(t, 4, evalErr.Token.Line)
			assert.Equal(t, 11, evalErr.Token.Col)
			assert.Equal(t, 4, evalErr.Token.EndLine)
			assert.Equal(t, 22, evalErr.Token.EndCol)
		})

		t.Run("explicit source-written Nil literal keeps its own line/col instead of falling back", func(t *testing.T) {
			code := `defmacro reject_nil [x]
    Error [(MacroError {:msg "Nil not allowed" :at x})]

reject_nil
    Nil
`
			_, err := evalMacroErrCode(t, code)
			require.Error(t, err)
			assert.Equal(t, "Eval: 5:5: Nil not allowed\n", err.Error())
		})
	})

	t.Run("multiple MacroErrors return MultiEvalError with all diagnostics in order", func(t *testing.T) {
		code := `defmacro check_items [..items]
    anno validate [(List Expr) (Vec MacroError)] (Result Expr (Vec MacroError))
    defn validate [xs errs]
        match xs
            (list)
                if (errs.empty?)
                    Ok Nil
                    Error errs
            (list (Symbol _) ..more)
                validate more errs
            (list bad ..more)
                validate more (errs.conj (MacroError {:msg (format "expected symbol, got {}" bad) :at bad}))
    validate items []

check_items good_a
    ,123
    ,good_b
    ,"oops"
    ,worker.bad
`
		_, err := evalMacroErrCode(t, code)
		require.Error(t, err)

		var multi *MultiEvalError
		require.True(t, errors.As(err, &multi), "expected *MultiEvalError, got %T: %v", err, err)
		require.Len(t, multi.Errors, 3)

		assert.Equal(t, 16, multi.Errors[0].Token.Line)
		assert.Equal(t, 6, multi.Errors[0].Token.Col)
		assert.Equal(t, "expected symbol, got 123", multi.Errors[0].ErrorMsg)

		assert.Equal(t, 18, multi.Errors[1].Token.Line)
		assert.Equal(t, 6, multi.Errors[1].Token.Col)
		assert.Equal(t, "expected symbol, got oops", multi.Errors[1].ErrorMsg)

		assert.Equal(t, 19, multi.Errors[2].Token.Line)
		assert.Equal(t, 6, multi.Errors[2].Token.Col)
		assert.Equal(t, 16, multi.Errors[2].Token.EndCol)
		assert.Contains(t, multi.Errors[2].ErrorMsg, "expected symbol")

		// Formatted output lists every error on its own Eval: L:C: line.
		assert.Equal(t,
			multi.Errors[0].Error()+multi.Errors[1].Error()+multi.Errors[2].Error(),
			err.Error(),
		)

		// errors.As unwraps to the first *EvalError for single-error callers (e.g. testrunner).
		var firstEval *EvalError
		require.True(t, errors.As(err, &firstEval))
		assert.Equal(t, multi.Errors[0], firstEval)
	})

	t.Run("empty Error [] is rejected defensively at macro expansion time", func(t *testing.T) {
		code := `defmacro bad_empty [x]
    Error []

bad_empty 1
`
		_, err := evalMacroErrCode(t, code)
		require.Error(t, err)
		assert.Equal(t, "Eval: 4:1: macro bad_empty: returned empty Error []\n", err.Error())
	})

	t.Run("helper defns returning (Result a (Vec MacroError)) compose cleanly with try inside defmacro", func(t *testing.T) {
		code := `
defmacro named_label [name label]
    anno expect_sym [Expr] (Result Symbol (Vec MacroError))
    defn expect_sym [x]
        match x
            (Symbol s)
                Ok s
            other
                Error [(MacroError {:msg "expected symbol name" :at other})]

    anno expect_str [Expr] (Result Str (Vec MacroError))
    defn expect_str [x]
        match x
            (Str s)
                Ok s
            other
                Error [(MacroError {:msg "expected string label" :at other})]

    try [n (expect_sym name)
        ,l (expect_str label)]
        Ok ` + "`(def ~n ~l)" + `

named_label greeting "hello"
greeting
`
		res, err := evalMacroErrCode(t, code)
		require.NoError(t, err)
		assert.Equal(t, "hello", res.String())
	})

	t.Run("core macros pinpoint exact offending child node and collect multiple errors", func(t *testing.T) {
		t.Run("derive collects all invalid protocol entries", func(t *testing.T) {
			code := `derive [Eq 123 "bad"]
    struct Foo {:x Int}
`
			_, err := evalMacroErrCode(t, code)
			require.Error(t, err)
			var multi *MultiEvalError
			require.True(t, errors.As(err, &multi), "expected MultiEvalError, got %T: %v", err, err)
			require.Len(t, multi.Errors, 2)
			assert.Equal(t, "Eval: 1:12: derive: expected protocol symbol, got 123\n", multi.Errors[0].Error())
			assert.Equal(t, "Eval: 1:16: derive: expected protocol symbol, got bad\n", multi.Errors[1].Error())
		})

		t.Run("thread-first collects multiple invalid pipeline steps at exact lines", func(t *testing.T) {
			code := `-> 1
    ,()
    ,bad_atom
`
			_, err := evalMacroErrCode(t, code)
			require.Error(t, err)
			var multi *MultiEvalError
			require.True(t, errors.As(err, &multi), "expected MultiEvalError, got %T: %v", err, err)
			require.Len(t, multi.Errors, 2)
			assert.Equal(t, 2, multi.Errors[0].Token.Line)
			assert.Equal(t, 6, multi.Errors[0].Token.Col)
			assert.Contains(t, multi.Errors[0].ErrorMsg, "empty ()")
			assert.Equal(t, 3, multi.Errors[1].Token.Line)
			assert.Equal(t, 6, multi.Errors[1].Token.Col)
			assert.Contains(t, multi.Errors[1].ErrorMsg, "each pipeline step must be a call form")
		})

		t.Run("get_in collects multiple non-keyword path elements at exact columns", func(t *testing.T) {
			code := `def u {:a {:b 1}}
get_in u [:a 42 "nope"]
`
			_, err := evalMacroErrCode(t, code)
			require.Error(t, err)
			var multi *MultiEvalError
			require.True(t, errors.As(err, &multi), "expected MultiEvalError, got %T: %v", err, err)
			require.Len(t, multi.Errors, 2)
			assert.Equal(t, "Eval: 2:14: get_in: path elements must be :keyword literals\n", multi.Errors[0].Error())
			assert.Equal(t, "Eval: 2:17: get_in: path elements must be :keyword literals\n", multi.Errors[1].Error())
		})

		t.Run("cond pins invalid non-list clause to exact line", func(t *testing.T) {
			code := `cond (false 1)
    ,bad_clause
`
			_, err := evalMacroErrCode(t, code)
			require.Error(t, err)
			assert.Equal(t, "Eval: 2:6: cond: each clause must be a (test expr...) list\n", err.Error())
		})

		t.Run("cond rejects empty cond, empty clause, bodyless clause, and non-final true", func(t *testing.T) {
			_, err := evalMacroErrCode(t, `(cond)`)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "cond: requires at least one (test expr...) clause")

			_, err = evalMacroErrCode(t, `(cond () (true 1))`)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "cond: empty clause; expected (test expr...)")

			_, err = evalMacroErrCode(t, `cond
    (1.= 1)
    "forgot-indent"
`)
			require.Error(t, err)
			var multi *MultiEvalError
			require.ErrorAs(t, err, &multi)
			require.Len(t, multi.Errors, 2)
			assert.Contains(t, multi.Errors[0].Error(), "cond: clause requires a test and at least one body expression")
			assert.Contains(t, multi.Errors[1].Error(), "cond: clause requires a test and at least one body expression")

			_, err = evalMacroErrCode(t, `cond
    (1.= 2) "a"
    true "b"
    (1.= 1) "c"
`)
			require.Error(t, err)
			assert.Equal(t, "Eval: 3:5: cond: 'true' default clause must be the final clause\n", err.Error())
		})

		t.Run("cond without trailing true rejects non-Nil branches and unbound else", func(t *testing.T) {
			// Single non-Nil branch without `true`
			_, err := evalMacroErrCode(t, `cond
    (1.= 1) "str"
`)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "1-armed if body must have type Nil, got Str")

			// Non-Nil first branch, Nil second branch without `true`
			_, err = evalMacroErrCode(t, `cond
    (1.= 2) "str"
    (1.= 1) Nil
`)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "1-armed if body must have type Nil, got Str")

			// Nil first branch, non-Nil second branch without `true`
			_, err = evalMacroErrCode(t, `cond
    (1.= 2) Nil
    (1.= 1) 42
`)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "1-armed if body must have type Nil, got Int")

			// Bare `else` is no longer special-cased by `cond`
			_, err = evalMacroErrCode(t, `cond
    (1.= 2) Nil
    else Nil
`)
			require.Error(t, err)
			assert.Equal(t, "TypeError: 3:5: Undeclared symbol else\n", err.Error())

			_, err = evalMacroErrCode(t, `cond
    else "a"
    true "b"
`)
			require.Error(t, err)
			assert.Equal(t, "TypeError: 2:5: Undeclared symbol else\n", err.Error())
		})

		t.Run("core private __macro_error is completely removed", func(t *testing.T) {
			mod, err := LoadModule("core")
			require.NoError(t, err)
			_, exported := mod.Exports["__macro_error"]
			assert.False(t, exported)
			_, hasMacroErr := mod.Exports["MacroError"]
			assert.True(t, hasMacroErr)
		})
	})
}
