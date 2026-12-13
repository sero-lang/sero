package evaluator

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
	"github.com/sero-lang/sero/typechecker"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolvedDotsSideTableAndFastPath(t *testing.T) {
	t.Run("populates DotNominalFn, DotBuiltinFn, DotProtocolFn with ExactKey and DispatchKey", func(t *testing.T) {
		env := setupTestEnv(t)

		// Pre-define User, Box, and Printable in an earlier pass so their live hosts/protocols exist in env.
		setupCode := `
struct User {:name Str}
impl User
    anno greet [User Str] Str
    defn greet [u prefix]
        " ".join [prefix (u :name)]

struct Box [t] {:val t}

protocol Printable [a]
    anno show [a] Str

impl Printable User
    defn show [u]
        "User:".concat (u :name)

impl Printable Int
    defn show [n]
        n.to_str

impl Printable (Box a)
    where (Printable a)
    defn show [b]
        "".join ["Box(" ((b :val).show) ")"]
`
		_, err := evalTestCode(t, env, nil, setupCode)
		require.NoError(t, err)

		code := `
anno show_generic [a] Str
    where (Printable a)
defn show_generic [x]
    x.show

anno show_exist [Printable] Str
defn show_exist [p]
    p.show

let u (User {:name "ada"})
let b (Box {:val 7})
let xs [1 2 3]
let eq_ok (3.= 4)
let sum (3.+ 4)
let sum2 (Int.+ 3 4)
let g1 (u.greet "hi")
let g2 (User.greet u "yo")
let s1 (u.show)
let s2 (Printable.show u)
let s3 (b.show)
let e1 (xs.empty?)
let sg (show_generic 42)
let se (show_exist u)
"|".join [(eq_ok.to_str) (sum.to_str) (sum2.to_str) g1 g2 s1 s2 s3 (e1.to_str) sg se]
`
		p := parser.NewParser(code)
		p.Parse()
		require.Empty(t, p.Errors)

		expanded, err := MacroExpand(p.Program, env, nil)
		require.NoError(t, err)

		checker := typechecker.New(LoadModule)
		_, err = checker.Check(expanded, typechecker.FromEnv(env))
		require.NoError(t, err)

		resolved := checker.ResolvedDots()
		require.NotNil(t, resolved)
		require.NotEmpty(t, resolved.Entries)

		var sawBuiltinVal, sawBuiltinType, sawNominalVal, sawNominalType bool
		var sawExactEq, sawExactUserShow, sawBlanketBoxShow, sawBlanketEmpty, sawDynamicProto bool
		for _, r := range resolved.Entries {
			if r == nil {
				continue
			}
			switch {
			case r.Kind == ast.DotBuiltinFn && !r.IsTypeTarget && r.BuiltinTag == "Int" && r.Name == "+":
				sawBuiltinVal = true
			case r.Kind == ast.DotBuiltinFn && r.IsTypeTarget && r.BuiltinTag == "Int" && r.Name == "+":
				sawBuiltinType = true
			case r.Kind == ast.DotNominalFn && !r.IsTypeTarget && r.Name == "greet":
				sawNominalVal = true
			case r.Kind == ast.DotNominalFn && r.IsTypeTarget && r.Name == "greet" && r.Host != nil:
				sawNominalType = true
			case r.Kind == ast.DotProtocolFn && r.Name == "=" && r.LiveProto != nil && r.ExactKey == "Int|Int":
				sawExactEq = true
			case r.Kind == ast.DotProtocolFn && r.Name == "show" && r.LiveProto != nil && r.ExactKey == "Nominal:User":
				sawExactUserShow = true
			case r.Kind == ast.DotProtocolFn && r.Name == "show" && r.LiveProto != nil && r.ExactKey == "" && r.DispatchKey == "Nominal:Box[Var:a]":
				sawBlanketBoxShow = true
			case r.Kind == ast.DotProtocolFn && r.Name == "empty?" && r.LiveProto != nil && r.ExactKey == "" && r.DispatchKey == "(Vec Var:a)":
				sawBlanketEmpty = true
			case r.Kind == ast.DotProtocolFn && r.Name == "show" && r.LiveProto != nil && r.ExactKey == "" && r.DispatchKey == "":
				sawDynamicProto = true
			}
		}

		assert.True(t, sawBuiltinVal, "expected cached DotBuiltinFn for 3.+ 4")
		assert.True(t, sawBuiltinType, "expected cached DotBuiltinFn for Int.+ 3 4")
		assert.True(t, sawNominalVal, "expected cached DotNominalFn for u.greet")
		assert.True(t, sawNominalType, "expected cached DotNominalFn with live Host for User.greet")
		assert.True(t, sawExactEq, "expected cached ExactKey Int|Int for 3.= 4")
		assert.True(t, sawExactUserShow, "expected cached ExactKey Nominal:User for u.show / Printable.show u")
		assert.True(t, sawBlanketBoxShow, "expected cached DispatchKey Nominal:Box[Var:a] for b.show")
		assert.True(t, sawBlanketEmpty, "expected cached DispatchKey (Vec Var:a) for xs.empty?")
		assert.True(t, sawDynamicProto, "expected live proto without static key for generic/existential show")

		val, err := EvalExpandedWithResolutions(expanded, env, nil, resolved)
		require.NoError(t, err)
		assert.Equal(t, "false|7|7|hi ada|yo ada|User:ada|User:ada|Box(7)|false|42|User:ada", val.String())
	})

	t.Run("shared macro AST pointer with divergent types invalidates safely and dispatches dynamically", func(t *testing.T) {
		env := setupTestEnv(t)
		code := "defmacro run_both [expr]\n    `(\"|\".join [(local [v 1] ~expr) (local [v \"hi\"] ~expr)])\n\nrun_both (v.to_str)\n"
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "1|hi", val.String())
	})

	t.Run("partial application values and bare-indent calls", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
let xs [10 20 30]
let get_count xs.count
let add10 10.+
let n (xs.count)
let m (add10 5)
anno bare_count [(Vec Int)] Int
defn bare_count [ys]
    ys.count
"|".join [((get_count).to_str) (n.to_str) (m.to_str) ((bare_count xs).to_str)]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "3|3|15|3", val.String())

		// Value position `let f [1 2].count` binds PartialFn whose String() prints "fn <name>" (not "msg <name>").
		pfVal, err := evalTestCode(t, env, nil, `let f [1 2].count`)
		require.NoError(t, err)
		assert.Equal(t, "fn count", pfVal.String())

		// Standalone bare line `[1 2].count` invokes the 0-arg partial function directly.
		callVal, err := evalTestCode(t, env, nil, `[1 2].count`)
		require.NoError(t, err)
		assert.Equal(t, "2", callVal.String())
	})

	t.Run("rejects removed msg keyword inside impl blocks", func(t *testing.T) {
		env := setupTestEnv(t)
		_, err := evalTestCode(t, env, nil, `
struct Counter {:n Int}
impl Counter
    anno val [Counter] Int
    msg val [c]
        c :n
`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "impl Counter clauses must be (anno ...) and (defn name [args...] body...)")

		_, err = evalTestCode(t, env, nil, `
protocol P [a]
    anno f [a] Int
impl P Int
    msg f [x]
        x
`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "impl P clauses must be (defn name [args...] body...)")
	})
}
