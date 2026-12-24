package evaluator

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuiltinEqPrimitivesAndContainers(t *testing.T) {
	t.Run("message .= and Eq.= across all built-in types", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
def r_int ("".join [(ToStr.to_str (1.= 1)) (ToStr.to_str (1.= 2)) (ToStr.to_str (Eq.= 42 42)) (ToStr.to_str (Eq.= 1 2))])
def r_str ("".join [(ToStr.to_str ("hi".= "hi")) (ToStr.to_str ("hi".= "yo")) (ToStr.to_str (Eq.= "a" "a")) (ToStr.to_str (Eq.= "a" "b"))])
def r_bool ("".join [(ToStr.to_str (true.= true)) (ToStr.to_str (true.= false)) (ToStr.to_str (Eq.= false false)) (ToStr.to_str (Eq.= false true))])
def r_nil ("".join [(ToStr.to_str (Nil.= Nil)) (ToStr.to_str (Eq.= Nil Nil))])
def r_sym ("".join [(ToStr.to_str ('foo.= 'foo)) (ToStr.to_str ('foo.= 'bar)) (ToStr.to_str (Eq.= 'x 'x)) (ToStr.to_str (Eq.= 'x 'y))])
def r_kw ("".join [(ToStr.to_str (:ok.= :ok)) (ToStr.to_str (:ok.= :err)) (ToStr.to_str (Eq.= :id :id)) (ToStr.to_str (Eq.= :id :age))])
def r_list ("".join [(ToStr.to_str ((list 1 2).= (list 1 2))) (ToStr.to_str ((list 1 2).= (list 1 3))) (ToStr.to_str (Eq.= (list 1 2) (list 1))) (ToStr.to_str ('().= '())) (ToStr.to_str (Eq.= '() '())) (ToStr.to_str ((list 1).= '()))])
def r_vec ("".join [(ToStr.to_str ([1 2].= [1 2])) (ToStr.to_str ([1 2].= [1 3])) (ToStr.to_str (Eq.= [1 2] [1 2 3])) (ToStr.to_str ([1 2].= [])) (ToStr.to_str ([].= [])) (ToStr.to_str (Eq.= [] [])) (ToStr.to_str ([1 "a"].= [1 "a"])) (ToStr.to_str (Eq.= [1 "a"] [1 "b"]))])
def r_struct ("".join [(ToStr.to_str ({:a 1 :b "x"}.= {:b "x" :a 1})) (ToStr.to_str ({:a 1 :b "x"}.= {:a 1 :b "y"})) (ToStr.to_str (Eq.= {:a 1} {:a 1})) (ToStr.to_str ({}.= {})) (ToStr.to_str (Eq.= {} {}))])
"|".join [r_int r_str r_bool r_nil r_sym r_kw r_list r_vec r_struct]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t,
			"truefalsetruefalse|truefalsetruefalse|truefalsetruefalse|truetrue|truefalsetruefalse|truefalsetruefalse|truefalsefalsetruetruefalse|truefalsefalsefalsetruetruetruefalse|truefalsetruetruetrue",
			val.String())
	})

	t.Run("custom impl Eq on nominal struct, wrapper, and generic Box propagates through List, Vec, Struct, and Error", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
; Custom User equality compares ONLY :id (ignoring :name) to verify containers dispatch through Eq.=
struct User {:id Int :name Str}
impl Eq User
    defn = [a b]
        (:id a).= (:id b)

struct Box [t] {:val t}
impl Eq (Box a)
    where (Eq a)
    defn = [x y]
        (:val x).= (:val y)

def u1 (User {:id 7 :name "alice"})
def u2 (User {:id 7 :name "ALICE-RENAMED"})
def u3 (User {:id 8 :name "alice"})

def direct ("".join [(ToStr.to_str (u1.= u2)) (ToStr.to_str (Eq.= u1 u2)) (ToStr.to_str (u1.= u3)) (ToStr.to_str (Eq.= u1 u3))])
def in_list ("".join [(ToStr.to_str ((list u1).= (list u2))) (ToStr.to_str (Eq.= (list u1) (list u3)))])
def in_vec ("".join [(ToStr.to_str ([u1].= [u2])) (ToStr.to_str (Eq.= [u1] [u3]))])
def in_struct ("".join [(ToStr.to_str ({:owner u1 :n 1}.= {:owner u2 :n 1})) (ToStr.to_str (Eq.= {:owner u1 :n 1} {:owner u3 :n 1}))])
def in_box ("".join [(ToStr.to_str ((Box {:val u1}).= (Box {:val u2}))) (ToStr.to_str (Eq.= (Box {:val u1}) (Box {:val u3})))])
def in_err ("".join [(ToStr.to_str ((Error u1).= (Error u2))) (ToStr.to_str (Eq.= (Error u1) (Error u3)))])
"|".join [direct in_list in_vec in_struct in_box in_err]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "truetruefalsefalse|truefalse|truefalse|truefalse|truefalse|truefalse", val.String())
	})

	t.Run("Option, Result, Union, Tree, and Expr compare same and cross variants safely", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
alias Tree [a]
    Union a (List (Tree a))

anno as_res_ok [Int] (Result Int Str)
defn as_res_ok [n]
    Ok n

anno as_res_err [Str] (Result Int Str)
defn as_res_err [msg]
    Error msg

anno eq_expr [Expr Expr] Bool
defn eq_expr [a b]
    if (a.= b) (Eq.= a b) false

anno eq_tree [(Tree Int) (Tree Int)] Bool
defn eq_tree [a b]
    Eq.= a b

def m1 ((list 10 20).first)
def m2 (List.first '())
def maybe_res ("".join [(ToStr.to_str (Eq.= m1 None)) (ToStr.to_str (m1.= None)) (ToStr.to_str (None.= m1)) (ToStr.to_str (Eq.= m1 (Some 10))) (ToStr.to_str ((Some 10).= m1)) (ToStr.to_str (Eq.= m2 None)) (ToStr.to_str (m2.= None))])

def r1 (as_res_ok 1)
def r2 (as_res_ok 1)
def r3 (as_res_ok 2)
def r4 (as_res_err "boom")
def r5 (as_res_err "boom")
def res_res ("".join [(ToStr.to_str (Eq.= r1 r2)) (ToStr.to_str (r1.= r3)) (ToStr.to_str (Eq.= r1 r4)) (ToStr.to_str (r1.= r4)) (ToStr.to_str (Eq.= r4 r5)) (ToStr.to_str (Eq.= r1 (Ok 1))) (ToStr.to_str (Eq.= r4 (Ok 1)))])

def expr_res ("".join [(ToStr.to_str (eq_expr '(1 (2 3)) '(1 (2 3)))) (ToStr.to_str (eq_expr '(1 2) 'foo)) (ToStr.to_str (Expr.= {:k [1 "a"]} {:k [1 "a"]})) (ToStr.to_str (Expr.= {:k [1 "a"]} Nil))])

def t1 (list 1 (list 2 3))
def t2 (list 1 (list 2 3))
def t3 (list 1 (list 2 4))
def tree_res ("".join [(ToStr.to_str (eq_tree t1 t2)) (ToStr.to_str (eq_tree t1 t3)) (ToStr.to_str (eq_tree 1 t1))])

"|".join [maybe_res res_res expr_res tree_res]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "falsefalsefalsetruetruetruetrue|truefalsefalsefalsetruetruefalse|truefalsetruefalse|truefalsefalse", val.String())
	})
}

func TestBuiltinEqHigherOrderAndPipelines(t *testing.T) {
	t.Run("higher-order Eq.=, Type.=, bound value.=, and -> / ->> pipelines", func(t *testing.T) {
		env := setupTestEnv(t)
		coreMod, err := LoadModule("core")
		require.NoError(t, err)
		for _, name := range []string{"->", "->>"} {
			if exp, ok := coreMod.Exports[name]; ok {
				env.Set(name, exp)
			}
		}

		code := `
anno filter [(Fn [a] Bool) (List a)] (List a)
defn filter [pred xs]
    match (xs.first)
        None
            '()
        (Some head)
            if (pred head) ((filter pred (xs.rest)).conj head) (filter pred (xs.rest))

anno zip_with [(Fn [a b] c) (List a) (List b)] (List c)
defn zip_with [f xs ys]
    match (xs.first)
        None
            '()
        (Some x)
            match (ys.first)
                None
                    '()
                (Some y)
                    (zip_with f (xs.rest) (ys.rest)).conj (f x y)

struct User {:id Int :name Str}
impl Eq User
    defn = [a b]
        (:id a).= (:id b)

anno as_ok [Int] (Result Int Str)
defn as_ok [n]
    Ok n

anno as_err [Str] (Result Int Str)
defn as_err [s]
    Error s

def my_eq Eq.=
def z1 (zip_with Eq.= (list 1 2 3) (list 1 9 3))
def z2 (zip_with Eq.= (list "a" "b") (list "a" "c"))
def z3 (zip_with Int.= (list 4 5) (list 4 5))
def z4 (zip_with List.= (list (list 1 2) (list 3)) (list (list 1 2) (list 4)))
def z5 (zip_with Eq.= (list (User {:id 1 :name "a"})) (list (User {:id 1 :name "b"})))
def z6 (zip_with Eq.= (list (as_ok 1) (as_err "e")) (list (as_ok 1) (as_ok 1)))

def f1 (->> (list 1 2 1 3 1) (filter 1.=))
def f2 (->> (list (list 1 2) (list 3) (list 1 2)) (filter (list 1 2).=))
def f3 (->> (list {:x 1} {:x 2} {:x 1}) (filter {:x 1}.=))
def p1 (-> 10 (.= 10))
def p2 (-> (User {:id 5 :name "x"}) (User.= (User {:id 5 :name "y"})))

"|".join [(ToStr.to_str z1) (ToStr.to_str z2) (ToStr.to_str z3) (ToStr.to_str z4) (ToStr.to_str z5) (ToStr.to_str z6) (ToStr.to_str f1) (ToStr.to_str f2) (ToStr.to_str f3) (ToStr.to_str p1) (ToStr.to_str p2) (ToStr.to_str (my_eq "k" "k"))]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t,
			"( true false true )|( true false )|( true true )|( true false )|( true )|( true false )|( 1 1 1 )|( ( 1 2 ) ( 1 2 ) )|( {:x 1} {:x 1} )|true|true|true",
			val.String())
	})

	t.Run("runtime match on Eq checks struct fields and nominal impls accurately", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
type Secret Int
struct User {:id Int}
impl Eq User
    defn = [a b]
        (:id a).= (:id b)

alias EqProbe (Union Int (List Int) {:a Int} User Secret (Fn [Int] Int) {:f (Fn [Int] Int)} {:s Secret})

anno is_eq [EqProbe] Bool
defn is_eq [v]
    match v
        (Eq _)
            true
        _
            false

anno id_int [Int] Int
defn id_int [x] x

"".join [(ToStr.to_str (is_eq 1)) (ToStr.to_str (is_eq (list 1 2))) (ToStr.to_str (is_eq {:a 1})) (ToStr.to_str (is_eq (User {:id 1}))) (ToStr.to_str (is_eq (Secret 1))) (ToStr.to_str (is_eq id_int)) (ToStr.to_str (is_eq {:f id_int})) (ToStr.to_str (is_eq {:s (Secret 1)}))]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "truetruetruetruefalsefalsefalsefalse", val.String())
	})
}

func TestBuiltinEqCrossModule(t *testing.T) {
	tmpRoot := t.TempDir()
	modName := "eq_mod"
	modDir := filepath.Join(tmpRoot, modName)
	require.NoError(t, os.MkdirAll(modDir, 0o755))

	modSrc := `struct RemoteUser {:id Int :name Str}

impl Eq RemoteUser
    defn = [a b]
        (:id a).= (:id b)

anno all_eq [(List a) (List a)] Bool
    where (Eq a)
defn all_eq [xs ys]
    Eq.= xs ys

anno same_dot [a a] Bool
    where (Eq a)
defn same_dot [x y]
    x.= y
`
	require.NoError(t, os.WriteFile(filepath.Join(modDir, "eq_mod.sr"), []byte(modSrc), 0o644))

	WithIsolatedModules(func() {
		WithProcessContext(ProcessContext{ScriptDir: tmpRoot}, func() {
			t.Run("imported nominal Eq impl works locally and imported generic helpers dispatch to caller-defined Eq impls", func(t *testing.T) {
				env := setupTestEnv(t)
				code := `
import ` + modName + ` [RemoteUser all_eq same_dot]

struct LocalItem {:code Int :label Str}
impl Eq LocalItem
    defn = [a b]
        (:code a).= (:code b)

def r1 (RemoteUser {:id 1 :name "a"})
def r2 (RemoteUser {:id 1 :name "b"})
def r3 (RemoteUser {:id 2 :name "a"})

def l1 (LocalItem {:code 9 :label "x"})
def l2 (LocalItem {:code 9 :label "y"})
def l3 (LocalItem {:code 10 :label "x"})

"".join [(ToStr.to_str (r1.= r2)) (ToStr.to_str (Eq.= r1 r2)) (ToStr.to_str (Eq.= r1 r3)) (ToStr.to_str ((list r1).= (list r2))) (ToStr.to_str (RemoteUser.= r1 r2)) "|" (ToStr.to_str (all_eq (list l1) (list l2))) (ToStr.to_str (all_eq (list l1) (list l3))) (ToStr.to_str (same_dot l1 l2)) (ToStr.to_str (same_dot l1 l3))]
`
				val, err := evalTestCode(t, env, nil, code)
				require.NoError(t, err)
				assert.Equal(t, "true"+"true"+"false"+"true"+"true"+"|"+"true"+"false"+"true"+"false", val.String())
			})

			t.Run("aliased module import does not create duplicate Eq ambiguity", func(t *testing.T) {
				env := setupTestEnv(t)
				code := `
import ` + modName + ` m

def r1 (m/RemoteUser {:id 3 :name "a"})
def r2 (m/RemoteUser {:id 3 :name "b"})
"".join [(ToStr.to_str (r1.= r2)) (ToStr.to_str (Eq.= r1 r2)) (ToStr.to_str (1.= 1)) (ToStr.to_str (Eq.= (Error 1) (Error 1)))]
`
				val, err := evalTestCode(t, env, nil, code)
				require.NoError(t, err)
				assert.Equal(t, "truetruetruetrue", val.String())
			})
		})
	})
}
