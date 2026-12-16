package typechecker

import (
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func checkWithPackage(t *testing.T, pkgID, modKey string, env *TypeEnv, code string) (ast.TypeAsserter, error) {
	t.Helper()
	p := parser.NewParser(code)
	p.Parse()
	require.Empty(t, p.Errors, "unexpected parse errors: %v", p.Errors)
	c := New(nil)
	c.CurrentPackageID = pkgID
	c.CurrentModuleKey = modKey
	_, typ, err := c.Check(p.Program, env)
	return typ, err
}

func makeForeignNominal(pkgID, modKey, name string) *ast.NominalDef {
	sym := &ast.Symbol{Value: name}
	def := &ast.NominalDef{
		Name:      sym,
		PackageID: pkgID,
		ModuleKey: modKey,
		IsStruct:  false,
		Body:      ast.AIntType,
	}
	def.ZeroType = &ast.NominalType{Def: def}
	return def
}

func makeForeignProtocol(t *testing.T, pkgID, modKey, code string) *ast.Protocol {
	t.Helper()
	env := newTestTypeEnv()
	res, err := checkWithPackage(t, pkgID, modKey, env, code)
	require.NoError(t, err)
	proto, ok := res.(*ast.Protocol)
	require.True(t, ok)
	return proto
}

func TestInherentImplPackageOwnership(t *testing.T) {
	t.Run("allows inherent impl on type defined in same package (even across modules)", func(t *testing.T) {
		env := newTestTypeEnv()
		samePkgType := makeForeignNominal("github.com/alice/app", "pkg:github.com/alice/app@local/models", "Widget")
		require.NoError(t, bindNominalToEnv(samePkgType, env))

		_, err := checkWithPackage(t, "github.com/alice/app", "pkg:github.com/alice/app@local/extra", env, `
impl Widget
    anno val [Widget] Int
    defn val [w]
        unwrap w
`)
		assert.NoError(t, err)
	})

	t.Run("rejects inherent impl on type from external package", func(t *testing.T) {
		env := newTestTypeEnv()
		extType := makeForeignNominal("github.com/bob/lib", "pkg:github.com/bob/lib@local", "Widget")
		require.NoError(t, bindNominalToEnv(extType, env))

		_, err := checkWithPackage(t, "github.com/alice/app", "", env, `
impl Widget
    anno val [Widget] Int
    defn val [w]
        unwrap w
`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cannot define inherent impl on Widget")
		assert.Contains(t, err.Error(), `package "github.com/bob/lib"`)
		assert.Contains(t, err.Error(), `package "github.com/alice/app"`)
	})

	t.Run("rejects inherent impl on built-in prelude Option, Result, and Utf8Error", func(t *testing.T) {
		cases := []struct {
			name string
			code string
		}{
			{
				name: "Option",
				code: `
impl (Option a)
    anno custom [(Option a)] Int
    defn custom [o]
        1
`,
			},
			{
				name: "Result",
				code: `
impl (Result t e)
    anno custom [(Result t e)] Int
    defn custom [r]
        1
`,
			},
			{
				name: "Utf8Error",
				code: `
impl Utf8Error
    anno custom [Utf8Error] Int
    defn custom [e]
        e :offset
`,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				env := newTestTypeEnv()
				_, err := checkWithPackage(t, "github.com/alice/app", "", env, tc.code)
				require.Error(t, err)
				assert.Contains(t, err.Error(), "cannot define inherent impl on "+tc.name)
				assert.Contains(t, err.Error(), `package "core"`)
			})
		}
	})
}

func TestProtocolOrphanRules(t *testing.T) {
	renderProto := makeForeignProtocol(t, "github.com/bob/render", "pkg:github.com/bob/render@local", `
protocol Render [a]
    anno render [a] Str
`)
	pairProto := makeForeignProtocol(t, "github.com/bob/render", "pkg:github.com/bob/render@local", `
protocol Combine [a b]
    anno combine [a b] Str
`)

	t.Run("allows local protocol for built-in and external types", func(t *testing.T) {
		env := newTestTypeEnv()
		extType := makeForeignNominal("github.com/bob/lib", "pkg:github.com/bob/lib@local", "Ext")
		require.NoError(t, bindNominalToEnv(extType, env))

		_, err := checkWithPackage(t, "github.com/alice/app", "", env, `
protocol LocalShow [a]
    anno show [a] Str

impl LocalShow Int
    defn show [x]
        "int"

impl LocalShow Ext
    defn show [x]
        "ext"
`)
		assert.NoError(t, err)
	})

	t.Run("allows external protocol for local nominal, enum, container of local, and multi-param with one local type", func(t *testing.T) {
		env := newTestTypeEnv()
		extType := makeForeignNominal("github.com/bob/lib", "pkg:github.com/bob/lib@local", "Ext")
		require.NoError(t, bindNominalToEnv(extType, env))
		require.NoError(t, env.Set("Render", Binding{Kind: BindProtocol, Type: renderProto, Def: renderProto}))
		require.NoError(t, env.Set("Combine", Binding{Kind: BindProtocol, Type: pairProto, Def: pairProto}))

		_, err := checkWithPackage(t, "github.com/alice/app", "", env, `
struct LocalItem {:id Int}
enum LocalState
    Idle
    Busy

impl Render LocalItem
    defn render [x]
        "item"

impl Render LocalState
    defn render [s]
        "state"

impl Render (List LocalItem)
    defn render [xs]
        "items"

impl Render (Option LocalItem)
    defn render [o]
        "opt-item"

impl Combine Ext LocalItem
    defn combine [e l]
        "combined"
`)
		assert.NoError(t, err)
	})

	t.Run("rejects orphan impls of external protocol for external or built-in types", func(t *testing.T) {
		cases := []struct {
			name string
			code string
		}{
			{
				name: "external protocol for built-in Int",
				code: `
impl Render Int
    defn render [x]
        "int"
`,
			},
			{
				name: "core Empty protocol for built-in Int",
				code: `
impl Empty Int
    defn empty? [x]
        false
`,
			},
			{
				name: "external protocol for external nominal type",
				code: `
impl Render Ext
    defn render [x]
        "ext"
`,
			},
			{
				name: "external protocol for List of built-in Int",
				code: `
impl Render (List Int)
    defn render [xs]
        "ints"
`,
			},
			{
				name: "external protocol for blanket List a",
				code: `
impl Render (List a)
    defn render [xs]
        "any-list"
`,
			},
			{
				name: "external protocol for Option Int",
				code: `
impl Render (Option Int)
    defn render [o]
        "opt-int"
`,
			},
			{
				name: "multi-param external protocol for two external types",
				code: `
impl Combine Ext Int
    defn combine [e i]
        "nope"
`,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				env := newTestTypeEnv()
				extType := makeForeignNominal("github.com/bob/lib", "pkg:github.com/bob/lib@local", "Ext")
				require.NoError(t, bindNominalToEnv(extType, env))
				require.NoError(t, env.Set("Render", Binding{Kind: BindProtocol, Type: renderProto, Def: renderProto}))
				require.NoError(t, env.Set("Combine", Binding{Kind: BindProtocol, Type: pairProto, Def: pairProto}))

				_, err := checkWithPackage(t, "github.com/alice/app", "", env, tc.code)
				require.Error(t, err)
				assert.Contains(t, err.Error(), "orphan impl")
			})
		}
	})

	t.Run("same-name protocols from distinct packages never satisfy each other's constraints", func(t *testing.T) {
		tagA := makeForeignProtocol(t, "github.com/org/a", "pkg:github.com/org/a@local", `
protocol Tag [a]
    anno tag [a] Str
`)
		tagB := makeForeignProtocol(t, "github.com/org/b", "pkg:github.com/org/b@local", `
protocol Tag [a]
    anno tag [a] Str
`)

		env := newTestTypeEnv()
		require.NoError(t, env.Set("TagA", Binding{Kind: BindProtocol, Type: tagA, Def: tagA}))
		require.NoError(t, env.Set("TagB", Binding{Kind: BindProtocol, Type: tagB, Def: tagB}))

		_, err := checkWithPackage(t, "github.com/alice/app", "", env, `
anno need_b [a] Str (where (TagB a))
defn need_b [x]
    TagB.tag x

anno from_a [a] Str (where (TagA a))
defn from_a [x]
    need_b x
`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "does not satisfy constraint (Tag a)")
	})
}
