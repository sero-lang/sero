package evaluator

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEvalDocAttachments(t *testing.T) {
	code := `
;; Adds two integers.
;;
;;   add 1 2 ; => 3
anno add [Int Int] Int
defn add [x y]
    + x y

anno double [Int] Int
;; Doubles an integer.
defn double [x]
    + x x

;; Identity macro.
defmacro id_m [x]
    x

;; A user record.
struct User {
    ;; Display name.
    :name Str
    ;; Age in years.
    :age Int
}

;; Generic box wrapper.
struct Box [t] {
    ;; Inner payload.
    :val t
}

;; Nominal integer wrapper.
type Score Int

;; Name alias.
alias DisplayName Str

;; Traffic light states.
enum Light
    ;; Stop immediately.
    Red
    ;; Proceed with caution for N seconds.
    Yellow Int
    Green

;; Printable values.
protocol Show [a]
    ;; Render a value as Str.
    anno show [a] Str

impl User
    ;; Greet the user with a prefix.
    anno greet [User Str] Str
    defn greet [u prefix]
        prefix.concat (u :name)

    anno raw_name [User] Str
    ;; Return the user's raw name.
    defn raw_name [u]
        u :name

impl Show User
    ;; Custom User formatting.
    defn show [u]
        u :name

impl Show Light
    defn show [l]
        match l
            Red
                "red"
            (Yellow _)
                "yellow"
            Green
                "green"

;; The universal constant.
def answer 42

;; Destructured pair coordinates.
def [cx cy] [10 20]
`
	env := ast.NewEnvironment()
	mustLoadBuiltins(t, env)
	mod := ast.NewModule("doc_test")

	p := parser.NewParser(code)
	p.Parse()
	require.Empty(t, p.Errors)

	_, err := Eval(p.Program, env, mod)
	require.NoError(t, err)

	// defn above anno
	addNode, ok := env.Get("add")
	require.True(t, ok)
	addFn := addNode.(*ast.Fn)
	assert.Equal(t, "Adds two integers.\n\n  add 1 2 ; => 3", addFn.Doc)
	assert.Equal(t, addFn.Doc, mod.Docs["add"])

	// defn directly above defn
	doubleNode, ok := env.Get("double")
	require.True(t, ok)
	assert.Equal(t, "Doubles an integer.", doubleNode.(*ast.Fn).Doc)

	// defmacro
	macroNode, ok := env.Get("id_m")
	require.True(t, ok)
	assert.Equal(t, "Identity macro.", macroNode.(*ast.Macro).Doc)
	assert.Equal(t, "Identity macro.", mod.Docs["id_m"])

	// struct + field docs
	userNode, ok := env.Get("User")
	require.True(t, ok)
	userDef := userNode.(*ast.NominalType).Def
	assert.Equal(t, "A user record.", userDef.Doc)
	assert.Equal(t, "A user record.", mod.Docs["User"])
	userStruct := userDef.Body.(*ast.StructType)
	assert.Equal(t, "Display name.", userStruct.Entries[":name"].Doc)
	assert.Equal(t, "Age in years.", userStruct.Entries[":age"].Doc)

	// generic struct preserves field docs across SubstituteType / InstantiatedBody
	boxNode, ok := env.Get("Box")
	require.True(t, ok)
	boxDef := boxNode.(*ast.NominalDef)
	assert.Equal(t, "Generic box wrapper.", boxDef.Doc)
	boxInt := &ast.NominalType{Def: boxDef, TypeArgs: []ast.TypeAsserter{ast.AIntType}}
	boxInst := boxInt.InstantiatedBody().(*ast.StructType)
	assert.Equal(t, "Inner payload.", boxInst.Entries[":val"].Doc)

	// type
	scoreNode, ok := env.Get("Score")
	require.True(t, ok)
	assert.Equal(t, "Nominal integer wrapper.", scoreNode.(*ast.NominalType).Def.Doc)

	// alias
	aliasNode, ok := env.Get("DisplayName")
	require.True(t, ok)
	assert.Equal(t, "Name alias.", aliasNode.(*ast.TypeAlias).Doc)

	// enum + variants
	lightNode, ok := env.Get("Light")
	require.True(t, ok)
	lightDef := lightNode.(*ast.EnumType).Def
	assert.Equal(t, "Traffic light states.", lightDef.Doc)
	assert.Equal(t, "Stop immediately.", lightDef.Variant("Red").Doc)
	assert.Equal(t, "Proceed with caution for N seconds.", lightDef.Variant("Yellow").Doc)
	assert.Equal(t, "", lightDef.Variant("Green").Doc)
	assert.Equal(t, "Stop immediately.", mod.Docs["Red"])

	// protocol + method spec
	showNode, ok := env.Get("Show")
	require.True(t, ok)
	showProto := showNode.(*ast.Protocol)
	assert.Equal(t, "Printable values.", showProto.Doc)
	assert.Equal(t, "Render a value as Str.", showProto.Methods["show"].Doc)

	// inherent impl methods
	greetMethod := userDef.Methods["greet"]
	require.NotNil(t, greetMethod)
	assert.Equal(t, "Greet the user with a prefix.", greetMethod.Doc)
	assert.Equal(t, "Greet the user with a prefix.", greetMethod.Fn.Doc)

	rawNameMethod := userDef.Methods["raw_name"]
	require.NotNil(t, rawNameMethod)
	assert.Equal(t, "Return the user's raw name.", rawNameMethod.Doc)
	assert.Equal(t, "Return the user's raw name.", rawNameMethod.Fn.Doc)

	// protocol impl override vs fallback
	showPF := showProto.Fns["show"]
	require.Len(t, showPF.AllImpls, 2)
	assert.Equal(t, "Custom User formatting.", showPF.AllImpls[0].Fn.Doc)
	assert.Equal(t, "", showPF.AllImpls[1].Fn.Doc)

	// let binding docs (env + module)
	ansDoc, hasAnsDoc := env.GetBindingDoc("answer")
	assert.True(t, hasAnsDoc)
	assert.Equal(t, "The universal constant.", ansDoc)
	assert.Equal(t, "The universal constant.", mod.Docs["answer"])

	cxDoc, hasCx := env.GetBindingDoc("cx")
	cyDoc, hasCy := env.GetBindingDoc("cy")
	assert.True(t, hasCx)
	assert.True(t, hasCy)
	assert.Equal(t, "Destructured pair coordinates.", cxDoc)
	assert.Equal(t, "Destructured pair coordinates.", cyDoc)
}

func TestEvalDocWithDeriveAndMacros(t *testing.T) {
	code := `
import core [derive]

;; A derived enum with documented variants.
derive [Eq ToStr]
    enum Status
        ;; Operation succeeded.
        OkStatus
        ;; Operation failed with a code.
        FailStatus Int

;; A derived struct with documented fields.
derive [Eq ToStr]
    struct Config {
        ;; Hostname.
        :host Str
        ;; Port number.
        :port Int
    }

;; Macro that synthesizes a documented function dynamically.
defmacro def_const_fn [name desc val]
    ` + "`" + `(do
        (doc ~desc)
        (anno ~name [] Int)
        (defn ~name [] ~val))

def_const_fn get_port "Returns the default port." 8080

;; Macro that synthesizes a documented struct via quasiquote.
defmacro def_tagged [name]
    ` + "`" + `(struct ~name {
        ;; The tag label.
        :tag Str
    })

def_tagged Tag

def ok_eq (= OkStatus OkStatus)
def fail_eq (= (FailStatus 1) (FailStatus 1))
def fail_str ((FailStatus 7).to_str)
def cfg_str ((Config {:host "localhost" :port 80}).to_str)
def port_val (get_port)
[ok_eq fail_eq fail_str cfg_str port_val]
`
	env := setupTestEnv(t)
	p := parser.NewParser(code)
	p.Parse()
	require.Empty(t, p.Errors)

	val, err := Eval(p.Program, env, nil)
	require.NoError(t, err)
	assert.Equal(t, `[ true true (FailStatus 7) (Config {:host localhost :port 80}) 8080 ]`, val.String())

	// Verify derive attached docs to Status + variants and Config + fields
	statusNode, ok := env.Get("Status")
	require.True(t, ok)
	statusDef := statusNode.(*ast.EnumType).Def
	assert.Equal(t, "A derived enum with documented variants.", statusDef.Doc)
	assert.Equal(t, "Operation succeeded.", statusDef.Variant("OkStatus").Doc)
	assert.Equal(t, "Operation failed with a code.", statusDef.Variant("FailStatus").Doc)

	cfgNode, ok := env.Get("Config")
	require.True(t, ok)
	cfgDef := cfgNode.(*ast.NominalType).Def
	assert.Equal(t, "A derived struct with documented fields.", cfgDef.Doc)
	cfgStruct := cfgDef.Body.(*ast.StructType)
	assert.Equal(t, "Hostname.", cfgStruct.Entries[":host"].Doc)
	assert.Equal(t, "Port number.", cfgStruct.Entries[":port"].Doc)

	// Verify macro-generated doc
	portFnNode, ok := env.Get("get_port")
	require.True(t, ok)
	assert.Equal(t, "Returns the default port.", portFnNode.(*ast.Fn).Doc)

	// Verify quasiquote-generated struct field doc
	tagNode, ok := env.Get("Tag")
	require.True(t, ok)
	tagStruct := tagNode.(*ast.NominalType).Def.Body.(*ast.StructType)
	assert.Equal(t, "The tag label.", tagStruct.Entries[":tag"].Doc)
}

func TestCoreModulesHaveDocComments(t *testing.T) {
	coreMod, err := LoadModule("core")
	require.NoError(t, err)
	assert.NotEmpty(t, coreMod.Exports["cond"].(*ast.Macro).Doc)
	assert.NotEmpty(t, coreMod.Exports["derive"].(*ast.Macro).Doc)
	assert.NotEmpty(t, coreMod.Exports["format"].(*ast.Macro).Doc)
	emptyProto := coreMod.Exports["Empty"].(*ast.Protocol)
	assert.NotEmpty(t, emptyProto.Doc)
	assert.NotEmpty(t, emptyProto.Methods["empty?"].Doc)

	fsMod, err := LoadModule("core/fs")
	require.NoError(t, err)
	assert.NotEmpty(t, fsMod.Exports["read_file"].(*ast.Fn).Doc)
	assert.NotEmpty(t, fsMod.Exports["exists?"].(*ast.Fn).Doc)

	cmdMod, err := LoadModule("core/cmd")
	require.NoError(t, err)
	cmdDef := cmdMod.Exports["Command"].(*ast.NominalType).Def
	assert.NotEmpty(t, cmdDef.Doc)
	assert.NotEmpty(t, cmdDef.Body.(*ast.StructType).Entries[":program"].Doc)
	assert.NotEmpty(t, cmdDef.Methods["run"].Doc)
	assert.NotEmpty(t, cmdMod.Exports["$"].(*ast.Macro).Doc)

	concMod, err := LoadModule("core/conc")
	require.NoError(t, err)
	assert.NotEmpty(t, concMod.Docs["with_scope"])
	assert.NotEmpty(t, concMod.Exports["scope"].(*ast.Macro).Doc)
	assert.NotEmpty(t, concMod.Exports["pmap"].(*ast.Fn).Doc)

	testingMod, err := LoadModule("core/testing")
	require.NoError(t, err)
	assert.NotEmpty(t, testingMod.Exports["Test"].(*ast.TypeAlias).Doc)
	assert.NotEmpty(t, testingMod.Exports["test"].(*ast.Macro).Doc)
}
