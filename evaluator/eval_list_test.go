package evaluator

import (
	"testing"

	"github.com/sero-lang/lm/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListCoreMessages(t *testing.T) {
	t.Run("count, nth, first, rest, last, conj, peek, pop, concat, reverse, take, drop, to_vec, and Empty", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
import core [-> Empty]

let xs (list 10 20 30)
let empty_l '()
let single (list 42)
let piped
    -> (list 2 3)
        .conj 1
        .concat (list 4 5)
        .reverse
        .take 3

list
    xs.count
    empty_l.count
    xs.empty?
    empty_l.empty?
    xs.nth 0
    xs.nth 2
    xs.nth 3
    xs.nth (1.neg)
    empty_l.nth 0
    xs.first
    empty_l.first
    xs.rest
    single.rest
    empty_l.rest
    xs.last
    empty_l.last
    xs.conj 5
    empty_l.conj 1
    xs.peek
    empty_l.peek
    xs.pop
    single.pop
    empty_l.pop
    (list 1 2).concat (list 3 4)
    (list).concat (list 1 2)
    xs.reverse
    xs.take 2
    xs.take (1.neg)
    xs.take 10
    xs.drop 2
    xs.drop (1.neg)
    xs.drop 10
    xs.to_vec
    empty_l.to_vec
    piped
    xs
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t,
			"( 3 0 false true (Some 10) (Some 30) None None None (Some 10) None ( 20 30 ) ( ) ( ) (Some 30) None ( 5 10 20 30 ) ( 1 ) (Some 10) None (Some ( 20 30 )) (Some ( )) None ( 1 2 3 4 ) ( 1 2 ) ( 30 20 10 ) ( 10 20 ) ( ) ( 10 20 30 ) ( 30 ) ( 10 20 30 ) ( ) [ 10 20 30 ] [ ] ( 5 4 3 ) ( 10 20 30 ) )",
			val.String())
	})

	t.Run("legacy top-level car, cdr, cons, and append are removed", func(t *testing.T) {
		for _, code := range []string{
			`car (list 1 2)`,
			`cdr (list 1 2)`,
			`cons 1 (list 2)`,
			`append (list 1) (list 2)`,
		} {
			env := ast.NewEnvironment()
			mustLoadBuiltins(t, env)
			_, err := evalTestCode(t, env, nil, code)
			require.Error(t, err, "expected error for removed builtin: %s", code)
			assert.Contains(t, err.Error(), "Undeclared function")
		}
	})
}
