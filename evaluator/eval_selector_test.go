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
let sep ": "

struct User {:name Str :age Int}

impl User
    anno label [User] Str
    msg label [u]
        concat (u :name) "(" ((u :age).to_str) ")"
    anno greet [User Str] Str
    msg greet [u prefix]
        concat prefix sep (u.label)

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
                    concat head "," (join (xs.rest))

let a (User {:name "alice" :age 30})
let b (User {:name "bob" :age 25})
let greet_a a.greet
let labels (join (map User.label (list a b)))
concat (a.greet "hi") " | " (greet_a "yo") " | " labels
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
    msg username [u]
        concat "@" (u :username)

let u (User {:id 1 :username "blah"})
concat ((u :id).to_str) "|" (u :username) "|" (u.username)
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
    msg get [b]
        b :val
    anno map_box [(Box t) (Fn [t] u)] (Box u)
    msg map_box [b f]
        Box {:val (f (b :val))}

let b1 (Box {:val 20})
let b2 (b1.map_box (fn [x] (+ x 22)))
let b3 (b2.map_box (fn [x] (concat "n=" (x.to_str))))
concat ((b1.get).to_str) "|" ((b2.get).to_str) "|" (b3.get)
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

let u1 (User {:name "alice" :profile (Profile {:city "Paris"})})
let u2 (User {:name "carol" :profile (Profile {:city "Rome"})})

let u1_updated ((u1 :name "bob") :profile ((u1 :profile) :city "Tokyo"))

let btn (Button {:label "Save" :on_click (fn [arg] (concat "saved:" arg))})
concat (u1 :name) "@" ((u1 :profile) :city) "|" (u1_updated :name) "@" ((u1_updated :profile) :city) "|" (u2 :name) "@" ((u2 :profile) :city) "|" ((btn :on_click) (btn :label))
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

let eq1 1.=
let ones (filter 1.= (list 1 2 1 3 1))
concat ((1.= 1).to_str) ":" ((1.= 2).to_str) ":" (("a".= "a").to_str) ":" ((eq1 1).to_str) ":" (ones.to_str)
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
    msg fmt [n]
        n.to_str

impl Debug Str
    msg fmt [s]
        concat "[" s "]"

impl Display User
    msg fmt [u]
        u :name

impl Debug User
    msg fmt [u]
        concat "User(" (u :name) ")"

let u (User {:name "alice"})
concat (42.fmt) "|" ("hi".fmt) "|" (Display.fmt u) "|" (Debug.fmt u)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, `42|[hi]|alice|User(alice)`, val.String())
	})
}

func TestSelectorCrossModuleMessages(t *testing.T) {
	root, err := GetProjectRoot()
	require.NoError(t, err)

	protoDir, err := os.MkdirTemp(root, "tmp_proto_mod_*")
	require.NoError(t, err)
	protoModName := filepath.Base(protoDir)

	modelDir, err := os.MkdirTemp(root, "tmp_model_mod_*")
	require.NoError(t, err)
	modelModName := filepath.Base(modelDir)

	t.Cleanup(func() {
		delete(moduleRegistery, protoModName)
		delete(moduleRegistery, modelModName)
		_ = os.RemoveAll(protoDir)
		_ = os.RemoveAll(modelDir)
	})

	protoSrc := `protocol Printable [a]
    anno show [a] Str

impl Printable Int
    msg show [n]
        concat "Int#" (n.to_str)
`
	require.NoError(t, os.WriteFile(filepath.Join(protoDir, "printable.x"), []byte(protoSrc), 0644))

	modelSrc := `import ` + protoModName + ` [Printable]

struct User {:name Str}

impl User
    anno greet [User Str] Str
    msg greet [u prefix]
        concat prefix " " (u :name)

impl Printable User
    msg show [u]
        concat "User:" (u :name)

struct Box [t] {:val t}

impl (Box t)
    anno get [(Box t)] t
    msg get [b]
        b :val

enum Shape
    Point
    Circle Int

anno make_user [Str] User
defn make_user [name]
    User {:name name}
`
	require.NoError(t, os.WriteFile(filepath.Join(modelDir, "user.x"), []byte(modelSrc), 0644))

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

let u1 (User {:name "alice"})
let u2 (User {:name "bob"})
let shown (map User.show (list u1 u2))
concat (u1.greet "hi") " | " (u1.show) " | " (shown.to_str)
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
            concat "r=" (r.to_str)

let u (m/make_user "alice")
let b (m/Box {:val u})
let piped (c/-> 10 (.+ 5))
concat (read_user u) "|" ((b :val).show) "|" ((b.get).show) "|" (m/User.greet u "yo") "|" (42.show) "|" (p/Printable.show 7) "|" (describe_shape m/Point) "|" (describe_shape (m/Circle 9)) "|" (piped.to_str)
`
		val, err := evalTestCode(t, env, nil, code)
		require.NoError(t, err)
		assert.Equal(t, "alice|User:alice|User:alice|yo alice|Int#42|Int#7|pt|r=9|15", val.String())
	})
}
