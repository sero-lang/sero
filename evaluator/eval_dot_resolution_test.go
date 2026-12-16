package evaluator

import (
	"os"
	"path/filepath"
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

def u (User {:name "ada"})
def b (Box {:val 7})
def xs [1 2 3]
def eq_ok (3.= 4)
def sum (3.+ 4)
def sum2 (Int.+ 3 4)
def g1 (u.greet "hi")
def g2 (User.greet u "yo")
def s1 (u.show)
def s2 (Printable.show u)
def s3 (b.show)
def e1 (xs.empty?)
def sg (show_generic 42)
def se (show_exist u)
"|".join [(eq_ok.to_str) (sum.to_str) (sum2.to_str) g1 g2 s1 s2 s3 (e1.to_str) sg se]
`
		p := parser.NewParser(code)
		p.Parse()
		require.Empty(t, p.Errors)

		expanded, err := MacroExpand(p.Program, env, nil)
		require.NoError(t, err)

		checker := typechecker.New(LoadModule)
		lowered, _, err := checker.Check(expanded, typechecker.FromEnv(env))
		require.NoError(t, err)

		var refs []*ast.ResolvedRef
		var unloweredDots int
		var walk func(ast.Node)
		walk = func(n ast.Node) {
			switch v := n.(type) {
			case *ast.ResolvedRef:
				refs = append(refs, v)
			case *ast.PartialExpr:
				walk(v.Ref)
				walk(v.Receiver)
			case *ast.List:
				if len(v.Value) > 0 {
					if sym, ok := v.Value[0].(*ast.Symbol); ok && sym.Value == "." {
						unloweredDots++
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
		walk(lowered)
		assert.Zero(t, unloweredDots, "expected zero unlowered '.' forms in lowered AST")
		require.NotEmpty(t, refs)

		var sawBuiltinIntPlus, sawNominalGreetLiveHost bool
		var sawExactEq, sawExactUserShow, sawBlanketBoxShow, sawBlanketEmpty, sawDynamicProto bool
		for _, r := range refs {
			switch {
			case r.Kind == ast.ResolvedBuiltinFn && r.BuiltinTag == "Int" && r.Name == "+" && r.String() == "Int.+":
				sawBuiltinIntPlus = true
			case r.Kind == ast.ResolvedNominalFn && r.Name == "greet" && r.Host != nil && r.String() == "User.greet":
				sawNominalGreetLiveHost = true
			case r.Kind == ast.ResolvedProtocolFn && r.Name == "=" && r.LiveProto != nil && r.ExactKey == "Int|Int":
				sawExactEq = true
			case r.Kind == ast.ResolvedProtocolFn && r.Name == "show" && r.LiveProto != nil && r.ExactKey == "Nominal:User":
				sawExactUserShow = true
			case r.Kind == ast.ResolvedProtocolFn && r.Name == "show" && r.LiveProto != nil && r.ExactKey == "" && r.DispatchKey == "Nominal:Box[Var:a]":
				sawBlanketBoxShow = true
			case r.Kind == ast.ResolvedProtocolFn && r.Name == "empty?" && r.LiveProto != nil && r.ExactKey == "" && r.DispatchKey == "(Vec Var:a)":
				sawBlanketEmpty = true
			case r.Kind == ast.ResolvedProtocolFn && r.Name == "show" && r.LiveProto != nil && r.ExactKey == "" && r.DispatchKey == "":
				sawDynamicProto = true
			}
		}

		assert.True(t, sawBuiltinIntPlus, "expected lowered ResolvedBuiltinFn Int.+ for 3.+ 4 and Int.+ 3 4")
		assert.True(t, sawNominalGreetLiveHost, "expected lowered ResolvedNominalFn with live Host for u.greet / User.greet")
		assert.True(t, sawExactEq, "expected cached ExactKey Int|Int for 3.= 4")
		assert.True(t, sawExactUserShow, "expected cached ExactKey Nominal:User for u.show / Printable.show u")
		assert.True(t, sawBlanketBoxShow, "expected cached DispatchKey Nominal:Box[Var:a] for b.show")
		assert.True(t, sawBlanketEmpty, "expected cached DispatchKey (Vec Var:a) for xs.empty?")
		assert.True(t, sawDynamicProto, "expected live proto without static key for generic/existential show")

		val, err := EvalExpanded(lowered, env, nil)
		require.NoError(t, err)
		assert.Equal(t, "false|7|7|hi ada|yo ada|User:ada|User:ada|Box(7)|false|42|User:ada", val.String())
	})

	t.Run("shared macro AST pointer with divergent types invalidates safely and dispatches dynamically", func(t *testing.T) {
		env := setupTestEnv(t)
		code := "defmacro run_both [expr]\n    `(\"|\".join [(let [v 1] ~expr) (let [v \"hi\"] ~expr)])\n\nrun_both (v.to_str)\n"
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "1|hi", val.String())
	})

	t.Run("partial application values and bare-indent calls", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
def xs [10 20 30]
def get_count xs.count
def add10 10.+
def n (xs.count)
def m (add10 5)
anno bare_count [(Vec Int)] Int
defn bare_count [ys]
    ys.count
"|".join [((get_count).to_str) (n.to_str) (m.to_str) ((bare_count xs).to_str)]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "3|3|15|3", val.String())

		// Value position `let f [1 2].count` binds PartialFn whose String() prints "fn <name>" (not "msg <name>").
		pfVal, err := evalTestCode(t, env, nil, `def f [1 2].count`)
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

	t.Run("unimported module type method works even when caller shadows module name", func(t *testing.T) {
		tmpRoot := t.TempDir()
		WithIsolatedModules(func() {
			modADir := filepath.Join(tmpRoot, "m_user")
			modBDir := filepath.Join(tmpRoot, "m_factory")
			require.NoError(t, os.MkdirAll(modADir, 0o755))
			require.NoError(t, os.MkdirAll(modBDir, 0o755))
			require.NoError(t, os.WriteFile(filepath.Join(modADir, "user.sr"), []byte(`
struct User {:name Str}
impl User
    anno label [User] Str
    defn label [u]
        "user:".concat (u :name)
`), 0o644))
			require.NoError(t, os.WriteFile(filepath.Join(modBDir, "factory.sr"), []byte(`
import m_user [User]
anno make_user [Str] User
defn make_user [n]
    User {:name n}
`), 0o644))

			origWd, err := os.Getwd()
			require.NoError(t, err)
			require.NoError(t, os.Chdir(tmpRoot))
			defer func() { _ = os.Chdir(origWd) }()

			env := setupTestEnv(t)
			// Caller imports ONLY m_factory (never m_user or User) and shadows `m_user` with an Int.
			code := `
import m_factory [make_user]
def m_user 99
def u (make_user "ada")
def get_label u.label
"|".join [(u.label) (get_label) (m_user.to_str)]
`
			val, err := evalTestCode(t, env, nil, code)
			require.NoError(t, err)
			assert.Equal(t, "user:ada|user:ada|99", val.String())
		})
	})

	t.Run("same-file statically typed defmacro using dots and cond expands and lowers cleanly", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
defmacro describe_lit [x]
    cond
        (= x 'yes)
            "YES"
        else
            "lit:".concat (x.to_str)

"|".join [(describe_lit yes) (describe_lit 42)]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "YES|lit:42", val.String())
	})

	t.Run("EvalExpanded rejects unlowered dot selector defensively", func(t *testing.T) {
		env := ast.NewEnvironment()
		mustLoadBuiltins(t, env)
		p := parser.NewParser(`1.+ 2`)
		p.Parse()
		require.Empty(t, p.Errors)
		_, err := EvalExpanded(p.Program, env, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unlowered '.' selector reached Phase 3")
	})
}
