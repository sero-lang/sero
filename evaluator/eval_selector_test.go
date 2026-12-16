package evaluator

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSelectorInherentMethodsAndStructAccess(t *testing.T) {
	t.Run("concrete inherent impl, mutual calls, lexical capture, bound and unbound first-class messages", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
def sep ": "

struct User {:name Str :age Int}

impl User
    anno label [User] Str
    defn label [u]
        "".join [(u :name) "(" ((u :age).to_str) ")"]
    anno greet [User Str] Str
    defn greet [u prefix]
        "".join [prefix sep (u.label)]

anno map [(Fn [a] b) (List a)] (List b)
defn map [f xs]
    match (xs.first)
        None
            '()
        (Some head)
            (map f (xs.rest)).conj (f head)

anno join [(List Str)] Str
defn join [xs]
    match (xs.first)
        None
            ""
        (Some head)
            match ((xs.rest).first)
                None
                    head
                (Some _)
                    ",".join [head (join (xs.rest))]

def a (User {:name "alice" :age 30})
def b (User {:name "bob" :age 25})
def greet_a a.greet
def labels (join (map User.label (list a b)))
" | ".join [(a.greet "hi") (greet_a "yo") labels]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "hi: alice(30) | yo: alice(30) | alice(30),bob(25)", val.String())
	})

	t.Run("same-name struct field and inherent/protocol message coexist cleanly", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
struct User {:id Int :username Str}

impl User
    anno username [User] Str
    defn username [u]
        "@".concat (u :username)

def u (User {:id 1 :username "blah"})
"|".join [((u :id).to_str) (u :username) (u.username)]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "1|blah|@blah", val.String())
	})

	t.Run("generic inherent impl (Box t) with method-level generic", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
struct Box [t] {:val t}

impl (Box t)
    anno get [(Box t)] t
    defn get [b]
        b :val
    anno map_box [(Box t) (Fn [t] u)] (Box u)
    defn map_box [b f]
        Box {:val (f (b :val))}

def b1 (Box {:val 20})
def b2 (b1.map_box (fn [x] (x.+ 22)))
def b3 (b2.map_box (fn [x] ("n=".concat (x.to_str))))
"|".join [((b1.get).to_str) ((b2.get).to_str) (b3.get)]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "20|42|n=42", val.String())
	})

	t.Run("nested immutable field updates and callable struct fields", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
struct Profile {:city Str}
struct User {:name Str :profile Profile}
struct Button {:label Str :on_click (Fn [Str] Str)}

def u1 (User {:name "alice" :profile (Profile {:city "Paris"})})
def u2 (User {:name "carol" :profile (Profile {:city "Rome"})})

def u1_updated ((u1 :name "bob") :profile ((u1 :profile) :city "Tokyo"))

def btn (Button {:label "Save" :on_click (fn [arg] ("saved:".concat arg))})
"".join [(u1 :name) "@" ((u1 :profile) :city) "|" (u1_updated :name) "@" ((u1_updated :profile) :city) "|" (u2 :name) "@" ((u2 :profile) :city) "|" ((btn :on_click) (btn :label))]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "alice@Paris|bob@Tokyo|carol@Rome|saved:Save", val.String())
	})

	t.Run("operator protocol message = with bound partial application in filter", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
anno filter [(Fn [a] Bool) (List a)] (List a)
defn filter [pred xs]
    match (xs.first)
        None
            '()
        (Some head)
            if (pred head) ((filter pred (xs.rest)).conj head) (filter pred (xs.rest))

def eq1 1.=
def ones (filter 1.= (list 1 2 1 3 1))
":".join [((1.= 1).to_str) ((1.= 2).to_str) (("a".= "a").to_str) ((eq1 1).to_str) (ones.to_str)]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "true:false:true:true:( 1 1 1 )", val.String())
	})

	t.Run("disambiguating two protocols with identical message name via Protocol.msg", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
struct User {:name Str}

protocol Display [a]
    anno fmt [a] Str

protocol Debug [a]
    anno fmt [a] Str

impl Display Int
    defn fmt [n]
        n.to_str

impl Debug Str
    defn fmt [s]
        "".join ["[" s "]"]

impl Display User
    defn fmt [u]
        u :name

impl Debug User
    defn fmt [u]
        "".join ["User(" (u :name) ")"]

def u (User {:name "alice"})
"|".join [(42.fmt) ("hi".fmt) (Display.fmt u) (Debug.fmt u)]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, `42|[hi]|alice|User(alice)`, val.String())
	})
}

func TestSelectorCrossModuleMessages(t *testing.T) {
	tmpRoot := t.TempDir()
	protoModName := "proto_mod"
	protoDir := filepath.Join(tmpRoot, protoModName)
	require.NoError(t, os.MkdirAll(protoDir, 0o755))

	modelModName := "model_mod"
	modelDir := filepath.Join(tmpRoot, modelModName)
	require.NoError(t, os.MkdirAll(modelDir, 0o755))

	protoSrc := `protocol Printable [a]
    anno show [a] Str

impl Printable Int
    defn show [n]
        "Int#".concat (n.to_str)
`
	require.NoError(t, os.WriteFile(filepath.Join(protoDir, "printable.sr"), []byte(protoSrc), 0o644))

	modelSrc := `import ` + protoModName + ` [Printable]

struct User {:name Str}

impl User
    anno greet [User Str] Str
    defn greet [u prefix]
        " ".join [prefix (u :name)]

impl Printable User
    defn show [u]
        "User:".concat (u :name)

struct Box [t] {:val t}

impl (Box t)
    anno get [(Box t)] t
    defn get [b]
        b :val

enum Shape
    Point
    Circle Int

anno make_user [Str] User
defn make_user [name]
    User {:name name}
`
	require.NoError(t, os.WriteFile(filepath.Join(modelDir, "user.sr"), []byte(modelSrc), 0o644))

	WithIsolatedModules(func() {
		WithProcessContext(ProcessContext{ScriptDir: tmpRoot}, func() {
			t.Run("importing only [User] carries inherent and protocol messages without importing Printable", func(t *testing.T) {
				env := setupTestEnv(t)
				code := `
import ` + modelModName + ` [User]

anno map [(Fn [a] b) (List a)] (List b)
defn map [f xs]
    match (xs.first)
        None
            '()
        (Some head)
            (map f (xs.rest)).conj (f head)

def u1 (User {:name "alice"})
def u2 (User {:name "bob"})
def shown (map User.show (list u1 u2))
" | ".join [(u1.greet "hi") (u1.show) (shown.to_str)]
`
				val, err := evalTestCode(t, env, nil, code)
				require.NoError(t, err)
				assert.Equal(t, "hi alice | User:alice | ( User:alice User:bob )", val.String())
			})

			t.Run("aliased module qualifier mod/name for types, constructors, enum variants, functions, macros, match patterns, and messages", func(t *testing.T) {
				env := setupTestEnv(t)
				code := `
import core c
import ` + protoModName + ` p
import ` + modelModName + ` m

anno read_user [m/User] Str
defn read_user [u]
    match u
        (m/User inner)
            inner :name

anno describe_shape [m/Shape] Str
defn describe_shape [s]
    match s
        m/Point
            "pt"
        (m/Circle r)
            "r=".concat (r.to_str)

def u (m/make_user "alice")
def b (m/Box {:val u})
def piped (c/-> 10 (.+ 5))
"|".join [(read_user u) ((b :val).show) ((b.get).show) (m/User.greet u "yo") (42.show) (p/Printable.show 7) (describe_shape m/Point) (describe_shape (m/Circle 9)) (piped.to_str)]
`
				val, err := evalTestCode(t, env, nil, code)
				require.NoError(t, err)
				assert.Equal(t, "alice|User:alice|User:alice|yo alice|Int#42|Int#7|pt|r=9|15", val.String())
			})
		})
	})

	t.Run("associated Type.fn functions and parameterized (Type Args...).fn selectors", func(t *testing.T) {
		env := setupTestEnv(t)
		code := `
struct User {:name Str}
impl User
    anno guest [] User
    defn guest []
        User {:name "guest"}
    anno from_name [Str] User
    defn from_name [name]
        User {:name name}
    anno label [User] Str
    defn label [u]
        u :name

struct Box [a] {:val a}
impl (Box a)
    anno wrap [a] (Box a)
    defn wrap [x]
        Box {:val x}
    anno get [(Box a)] a
    defn get [b]
        b :val

anno make_guest [] User
defn make_guest []
    User.guest

def g (make_guest)
def u (User.from_name "alice")
def b1 (Box.wrap 42)
def b2 ((Box Str).wrap "hi")
def count_ints (Vec Int).count
def cp_ok (Str.from_codepoint 65)
def cp_emoji (Str.from_codepoint 128640)
def cp_bad (Str.from_codepoint 55296)
def cp_neg (Str.from_codepoint (1.neg))
def mapped ([65 66].map Str.from_codepoint)
"|".join [(g.label) (u.label) ((b1.get).to_str) (b2.get) ((count_ints [1 2 3]).to_str) (cp_ok.unwrap_or "?") (cp_emoji.unwrap_or "?") (cp_bad.unwrap_or "none") (cp_neg.unwrap_or "none") (mapped.to_str)]
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "guest|alice|42|hi|3|A|🚀|none|none|[ (Some A) (Some B) ]", val.String())
	})
}
