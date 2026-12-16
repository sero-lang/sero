package evaluator

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListCoreMessages(t *testing.T) {
	t.Run("count, nth, first, rest, last, conj, peek, pop, concat, reverse, take, drop, to_vec, and Empty", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
import core [-> Empty]

def xs (list 10 20 30)
def empty_l '()
def single (list 42)
def piped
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

	t.Run("HOFs: map, filter, reduce, and each", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
import core [->]
import core/conc [Chan]

protocol Printable [a]
    anno show [a] Str
impl Printable Int
    defn show [n]
        "#".concat (n.to_str)

anno inc [Int] Int
defn inc [x] (x.+ 1)

anno even? [Int] Bool
defn even? [x]
    match (x.rem 2)
        (Some r)
            r.= 0
        None
            false

def xs (list 1 2 3 4)
def mapped (xs.map (fn [x] (x.* 2)))
def mapped_str (xs.map Printable.show)
def mapped_bound (xs.map 10.+)
def mapped_some ((list 1 2).map Some)
def mapped_empty (List.map '() inc)
def filtered (xs.filter even?)
def filtered_empty (List.filter '() even?)
def sum (xs.reduce 0 Int.+)
def sum_empty ((list).reduce 42 Int.+)
def built (xs.reduce '() (fn [acc x] (acc.conj (x.+ 10))))
def last_opt (xs.reduce None (fn [_ x] (Some x)))
def piped
    -> (list 1 2 3 4 5)
        .filter (fn [x] (x.> 1))
        .map (fn [x] (x.* 10))
        .reduce 0 Int.+

def ch ((Chan Int) 4)
anno send_one [Int] Nil
defn send_one [x]
    def _ (ch.send x)
    Nil
def each_res
    (list 10 20 30).each
        fn [x]
            def _ (ch.send x)
            Nil
def empty_each (List.each '() send_one)
def _ (ch.close)
def seen [(ch.recv) (ch.recv) (ch.recv) (ch.recv)]

list mapped mapped_str mapped_bound mapped_some mapped_empty filtered filtered_empty sum sum_empty built last_opt piped each_res empty_each seen xs
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t,
			`( ( 2 4 6 8 ) ( #1 #2 #3 #4 ) ( 11 12 13 14 ) ( (Some 1) (Some 2) ) ( ) ( 2 4 ) ( ) 10 42 ( 14 13 12 11 ) (Some 4) 140 Nil Nil [ (Some 10) (Some 20) (Some 30) None ] ( 1 2 3 4 ) )`,
			val.String())
	})
}
