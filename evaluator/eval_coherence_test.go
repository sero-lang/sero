package evaluator

import (
	"path/filepath"
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/pkgmgr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCrossPackageTypeIdentityAndProtocolCoherence(t *testing.T) {
	t.Run("same-name structs, enums, and protocols across packages never collide in Eq, ToStr, or shared protocols", func(t *testing.T) {
		ws := t.TempDir()

		sharedDir := filepath.Join(ws, "shared")
		writeFileIn(t, filepath.Join(sharedDir, pkgmgr.ManifestFile), "name \"shared\"\nuri \"https://github.com/org/shared\"\n")
		writeFileIn(t, filepath.Join(sharedDir, "src", "render.sr"), `protocol Render [a]
    anno render [a] Str
`)

		pkgADir := filepath.Join(ws, "pkg_a")
		writeFileIn(t, filepath.Join(pkgADir, pkgmgr.ManifestFile), `name "pkg_a"
uri "https://github.com/org/pkg_a"
deps
    shared {:path "../shared"}
`)
		writeFileIn(t, filepath.Join(pkgADir, "src", "types.sr"), `import shared

struct User {:id Int}

impl Eq User
    defn = [x y]
        (:id x).= (:id y)

impl ToStr User
    defn to_str [u]
        "A:".concat ((:id u).to_str)

impl shared/Render User
    defn render [u]
        "render-A:".concat ((:id u).to_str)

enum Status
    Ready
    Stopped

impl Eq Status
    defn = [x y]
        match [x y]
            [Ready Ready] true
            [Stopped Stopped] true
            _ false

impl ToStr Status
    defn to_str [s]
        match s
            Ready "A:ready"
            Stopped "A:stopped"

protocol Tag [a]
    anno tag [a] Str

impl Tag Int
    defn tag [n]
        "tagA:".concat (n.to_str)
`)

		pkgBDir := filepath.Join(ws, "pkg_b")
		writeFileIn(t, filepath.Join(pkgBDir, pkgmgr.ManifestFile), `name "pkg_b"
uri "https://github.com/org/pkg_b"
deps
    shared {:path "../shared"}
`)
		writeFileIn(t, filepath.Join(pkgBDir, "src", "types.sr"), `import shared

struct User {:name Str}

impl Eq User
    defn = [x y]
        (:name x).= (:name y)

impl ToStr User
    defn to_str [u]
        "B:".concat (:name u)

impl shared/Render User
    defn render [u]
        "render-B:".concat (:name u)

enum Status
    Ready
    Paused

impl Eq Status
    defn = [x y]
        match [x y]
            [Ready Ready] true
            [Paused Paused] true
            _ false

impl ToStr Status
    defn to_str [s]
        match s
            Ready "B:ready"
            Paused "B:paused"

protocol Tag [a]
    anno tag [a] Str

impl Tag Str
    defn tag [s]
        "tagB:".concat s
`)

		appDir := filepath.Join(ws, "app")
		writeFileIn(t, filepath.Join(appDir, pkgmgr.ManifestFile), `name "app"
uri "https://github.com/alice/app"
deps
    shared {:path "../shared"}
    a      {:path "../pkg_a"}
    b      {:path "../pkg_b"}
`)

		graph, _, err := LoadProjectGraph(appDir, false)
		require.NoError(t, err)

		WithIsolatedModules(func() {
			WithProcessContext(ProcessContext{ScriptDir: appDir, PackageGraph: graph}, func() {
				env := setupTestEnv(t)
				val, err := evalTestCode(t, env, nil, `import shared
import a
import b

def ua1 (a/User {:id 7})
def ua2 (a/User {:id 7})
def ub1 (b/User {:name "ada"})
def ub2 (b/User {:name "ada"})
def sa a/Ready
def sb b/Ready

[(ua1.= ua2) (ub1.= ub2) (ua1.to_str) (ub1.to_str) (ua1.render) (ub1.render) (sa.= a/Ready) (sb.= b/Ready) (sa.to_str) (sb.to_str) (a/Tag.tag 9) (b/Tag.tag "ok")]
`)
				require.NoError(t, err)
				assert.Equal(t, `[ true true A:7 B:ada render-A:7 render-B:ada true true A:ready B:ready tagA:9 tagB:ok ]`, val.String())

				// Verify canonical TypeKeys on both User types are module-qualified and distinct.
				modA, err := LoadModuleWithContext("a", DefaultModuleContext())
				require.NoError(t, err)
				modB, err := LoadModuleWithContext("b", DefaultModuleContext())
				require.NoError(t, err)
				userA := modA.Exports["User"].(ast.TypeAsserter)
				userB := modB.Exports["User"].(ast.TypeAsserter)
				assert.Contains(t, ast.TypeKey(userA), "github.com/org/pkg_a")
				assert.Contains(t, ast.TypeKey(userB), "github.com/org/pkg_b")
				assert.NotEqual(t, ast.TypeKey(userA), ast.TypeKey(userB))
			})
		})
	})

	t.Run("enforces inherent impl ownership and protocol orphan rules across packages", func(t *testing.T) {
		ws := t.TempDir()

		libDir := filepath.Join(ws, "lib")
		writeFileIn(t, filepath.Join(libDir, pkgmgr.ManifestFile), "name \"lib\"\nuri \"https://github.com/bob/lib\"\n")
		writeFileIn(t, filepath.Join(libDir, "src", "lib.sr"), `struct Item {:n Int}
protocol Format [a]
    anno fmt [a] Str
`)

		appDir := filepath.Join(ws, "app")
		writeFileIn(t, filepath.Join(appDir, pkgmgr.ManifestFile), `name "app"
uri "https://github.com/alice/app"
deps
    lib {:path "../lib"}
`)
		writeFileIn(t, filepath.Join(appDir, "src", "models", "models.sr"), `struct Account {:id Int}
`)

		graph, _, err := LoadProjectGraph(appDir, false)
		require.NoError(t, err)

		WithIsolatedModules(func() {
			WithProcessContext(ProcessContext{ScriptDir: appDir, PackageGraph: graph}, func() {
				// Allowed: inherent impl on same-package module type + external protocol impl on local type + local protocol impl on external type.
				envOK := setupTestEnv(t)
				val, err := evalTestCode(t, envOK, nil, `import lib
import models

impl models/Account
    anno id_num [models/Account] Int
    defn id_num [a]
        :id a

impl lib/Format models/Account
    defn fmt [a]
        "acc:".concat ((a.id_num).to_str)

protocol LocalLabel [a]
    anno label [a] Str

impl LocalLabel lib/Item
    defn label [it]
        "item:".concat ((:n it).to_str)

def acc (models/Account {:id 42})
def it (lib/Item {:n 9})
[(acc.fmt) (it.label)]
`)
				require.NoError(t, err)
				assert.Equal(t, `[ acc:42 item:9 ]`, val.String())

				// Rejected: inherent impl on foreign package type.
				envBadInherent := setupTestEnv(t)
				_, err = evalTestCode(t, envBadInherent, nil, `import lib

impl lib/Item
    anno doubled [lib/Item] Int
    defn doubled [it]
        * (:n it) 2
`)
				require.Error(t, err)
				assert.Contains(t, err.Error(), "cannot define inherent impl on Item")

				// Rejected: orphan impl of external protocol on external type.
				envBadOrphanExt := setupTestEnv(t)
				_, err = evalTestCode(t, envBadOrphanExt, nil, `import lib

impl lib/Format lib/Item
    defn fmt [it]
        "hack"
`)
				require.Error(t, err)
				assert.Contains(t, err.Error(), "orphan impl")

				// Rejected: orphan impl of external protocol on built-in Int.
				envBadOrphanInt := setupTestEnv(t)
				_, err = evalTestCode(t, envBadOrphanInt, nil, `import lib

impl lib/Format Int
    defn fmt [n]
        n.to_str
`)
				require.Error(t, err)
				assert.Contains(t, err.Error(), "orphan impl")

				// Rejected: orphan impl of core's Empty protocol on built-in Int.
				envBadOrphanCore := setupTestEnv(t)
				_, err = evalTestCode(t, envBadOrphanCore, nil, `import core [Empty]

impl Empty Int
    defn empty? [n]
        n.= 0
`)
				require.Error(t, err)
				assert.Contains(t, err.Error(), "orphan impl")
			})
		})
	})
}
