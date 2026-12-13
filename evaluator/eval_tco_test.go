package evaluator

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTailCallOptimization(t *testing.T) {
	t.Run("deep self-recursion runs in O(1) stack", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
anno sum_down [Int Int] Int
defn sum_down [n acc]
    if (= n 0)
        acc
        sum_down (n.- 1) (+ acc n)

sum_down 200000 0
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "20000100000", val.String())
	})

	t.Run("deep cross-function tail calls across two defns", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
anno bounce [Int (Fn [Int] Bool)] Bool
defn bounce [n k]
    if (= n 0)
        false
        k (n.- 1)

anno is_even [Int] Bool
defn is_even [n]
    if (= n 0)
        true
        bounce (n.- 1) is_even

list (is_even 100000) (is_even 100001)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "( true false )", val.String())
	})

	t.Run("TCO through match, local, do, and parenthesized indented calls", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
anno loop_match [Int Int] Int
defn loop_match [n acc]
    match n
        0
            acc
        k
            local [next (k.- 1)
                   total (+ acc 1)]
                (loop_match next total)

loop_match 150000 0
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "150000", val.String())
	})

	t.Run("TCO through inherent impl msg and protocol impl msg", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
struct Counter {:n Int :acc Int}

impl Counter
    anno drain [Counter] Int
    defn drain [c]
        if (= (c :n) 0)
            c :acc
            local [next (c :n ((c :n).- 1))]
                (next :acc (+ (next :acc) 1)).drain

protocol Stepper [a]
    anno run_steps [a Int Int] Int

impl Stepper Int
    defn run_steps [step n acc]
        if (= n 0)
            acc
            step.run_steps (n.- 1) (+ acc step)

list ((Counter {:n 100000 :acc 0}).drain) (2.run_steps 100000 0)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "( 100000 200000 )", val.String())
	})

	t.Run("non-tail recursion still evaluates accurately", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		code := `
anno fib [Int] Int
defn fib [n]
    if (n.<= 1)
        n
        + (fib (n.- 1)) (fib (n.- 2))

fib 12
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "144", val.String())
	})
}
