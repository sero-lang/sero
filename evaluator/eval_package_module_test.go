package evaluator

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sero-lang/sero/pkgmgr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeFileIn(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func TestPackageScopedModulesAliasesAndVisibility(t *testing.T) {
	t.Run("unaliased multi-segment import binds final segment", func(t *testing.T) {
		WithIsolatedModules(func() {
			env := setupTestEnv(t)
			val, err := evalTestCode(t, env, nil, "import core/os\nos/args\n")
			require.NoError(t, err)
			assert.Equal(t, "[ ]", val.String())
		})
	})

	t.Run("caller-scoped alias isolation prevents collisions and shares canonical types across aliases", func(t *testing.T) {
		ws := t.TempDir()

		// Shared package providing a nominal Token struct.
		sharedDir := filepath.Join(ws, "shared")
		writeFileIn(t, filepath.Join(sharedDir, pkgmgr.ManifestFile), "name \"shared\"\nuri \"https://github.com/org/shared\"\n")
		writeFileIn(t, filepath.Join(sharedDir, "src", "token.sr"), "struct Token {:val Str}\n")

		// Two distinct helper packages that pkgA and pkgB will both alias as `helper`.
		dep1Dir := filepath.Join(ws, "dep1")
		writeFileIn(t, filepath.Join(dep1Dir, pkgmgr.ManifestFile), "name \"dep1\"\nuri \"https://github.com/org/dep1\"\n")
		writeFileIn(t, filepath.Join(dep1Dir, "src", "h.sr"), "def tag \"from-dep1\"\n")

		dep2Dir := filepath.Join(ws, "dep2")
		writeFileIn(t, filepath.Join(dep2Dir, pkgmgr.ManifestFile), "name \"dep2\"\nuri \"https://github.com/org/dep2\"\n")
		writeFileIn(t, filepath.Join(dep2Dir, "src", "h.sr"), "def tag \"from-dep2\"\n")

		// pkgA imports shared as `s1` and dep1 as `helper`, plus uses its own src/internal/ module.
		pkgADir := filepath.Join(ws, "pkgA")
		writeFileIn(t, filepath.Join(pkgADir, pkgmgr.ManifestFile), `name "pkgA"
uri "https://github.com/org/pkgA"
deps
    s1     {:path "../shared"}
    helper {:path "../dep1"}
`)
		writeFileIn(t, filepath.Join(pkgADir, "src", "internal", "secret", "s.sr"), "def secret_prefix \"sec:\"\n")
		writeFileIn(t, filepath.Join(pkgADir, "src", "api.sr"), `import s1
import helper
import internal/secret

anno make_token [] s1/Token
defn make_token []
    s1/Token {:val (secret/secret_prefix.concat helper/tag)}
`)

		// pkgB imports the SAME shared package under a DIFFERENT alias `s2`, and dep2 under the SAME alias `helper`.
		pkgBDir := filepath.Join(ws, "pkgB")
		writeFileIn(t, filepath.Join(pkgBDir, pkgmgr.ManifestFile), `name "pkgB"
uri "https://github.com/org/pkgB"
deps
    s2     {:path "../shared"}
    helper {:path "../dep2"}
`)
		writeFileIn(t, filepath.Join(pkgBDir, "src", "api.sr"), `import s2
import helper

anno read_token [s2/Token] Str
defn read_token [tok]
    "|".join [(:val tok) helper/tag]
`)

		// Root app imports pkgA and pkgB.
		appDir := filepath.Join(ws, "app")
		writeFileIn(t, filepath.Join(appDir, pkgmgr.ManifestFile), `name "app"
uri "https://github.com/alice/app"
deps
    a {:path "../pkgA"}
    b {:path "../pkgB"}
`)

		graph, _, err := LoadProjectGraph(appDir, false)
		require.NoError(t, err)

		WithIsolatedModules(func() {
			WithProcessContext(ProcessContext{ScriptDir: appDir, PackageGraph: graph}, func() {
				env := setupTestEnv(t)
				val, err := evalTestCode(t, env, nil, `
import a
import b

def tok (a/make_token)
b/read_token tok
`)
				require.NoError(t, err)
				assert.Equal(t, "sec:from-dep1|from-dep2", val.String())

				// Importing pkgA's internal/ module from app must be rejected statically.
				env2 := setupTestEnv(t)
				_, err = evalTestCode(t, env2, nil, "import a/internal/secret\n")
				require.Error(t, err)
				assert.Contains(t, err.Error(), "cannot import internal module")
			})
		})
	})

	t.Run("quoted relative imports and self-package imports share canonical cache identity with src/ imports", func(t *testing.T) {
		appDir := t.TempDir()
		writeFileIn(t, filepath.Join(appDir, pkgmgr.ManifestFile), "name \"my_app\"\n")
		writeFileIn(t, filepath.Join(appDir, "src", "root.sr"), "struct RootVal {:v Int}\n")
		writeFileIn(t, filepath.Join(appDir, "src", "sub", "item", "item.sr"), "struct Item {:n Int}\n")
		writeFileIn(t, filepath.Join(appDir, "src", "sub", "maker", "maker.sr"), `import "../item"
import my_app

anno mk [Int] item/Item
defn mk [n]
    item/Item {:n n}

anno mk_root [Int] my_app/RootVal
defn mk_root [v]
    my_app/RootVal {:v v}
`)

		graph, _, err := LoadProjectGraph(appDir, false)
		require.NoError(t, err)

		WithIsolatedModules(func() {
			WithProcessContext(ProcessContext{ScriptDir: appDir, PackageGraph: graph}, func() {
				env := setupTestEnv(t)
				val, err := evalTestCode(t, env, nil, `
import my_app
import my_app/sub/item
import "./src/sub/maker"

anno read [item/Item my_app/RootVal] Int
defn read [x r]
    (:n x).+ (:v r)

read (maker/mk 99) (maker/mk_root 1)
`)
				require.NoError(t, err)
				assert.Equal(t, "100", val.String())
			})
		})
	})

	t.Run("relative import escaping remote package src/ root is rejected", func(t *testing.T) {
		ws := t.TempDir()
		escapeDir := filepath.Join(ws, "host_secret")
		writeFileIn(t, filepath.Join(escapeDir, "s.sr"), "def leaked \"nope\"\n")

		remoteDir := filepath.Join(ws, "cached_remote")
		writeFileIn(t, filepath.Join(remoteDir, pkgmgr.ManifestFile), "name \"lib\"\nuri \"https://github.com/evil/lib\"\n")
		writeFileIn(t, filepath.Join(remoteDir, "src", "bad.sr"), "import \"../../host_secret\"\ndef x host_secret/leaked\n")

		appDir := filepath.Join(ws, "app")
		writeFileIn(t, filepath.Join(appDir, pkgmgr.ManifestFile), "name \"my_app\"\n")

		// Synthesize a graph where evil/lib is marked remote (IsLocal: false) and materialized at remoteDir.
		rootMan, err := pkgmgr.LoadManifest(appDir)
		require.NoError(t, err)
		remoteMan, err := pkgmgr.LoadManifest(remoteDir)
		require.NoError(t, err)
		graph := &pkgmgr.PackageGraph{
			Root: &pkgmgr.ResolvedPackage{
				CanonicalPath:    rootMan.CanonicalID(),
				Dir:              appDir,
				IsRoot:           true,
				IsLocal:          true,
				Manifest:         rootMan,
				AliasToCanonical: map[string]string{"evil": "github.com/evil/lib"},
				DevAliases:       map[string]bool{},
			},
			Packages: map[string]*pkgmgr.ResolvedPackage{
				rootMan.CanonicalID(): nil,
				"github.com/evil/lib": {
					CanonicalPath:    "github.com/evil/lib",
					Dir:              remoteDir,
					Version:          "v0.1.0",
					IsLocal:          false,
					Manifest:         remoteMan,
					AliasToCanonical: map[string]string{},
					DevAliases:       map[string]bool{},
				},
			},
		}
		graph.Packages[rootMan.CanonicalID()] = graph.Root

		WithIsolatedModules(func() {
			WithProcessContext(ProcessContext{ScriptDir: appDir, PackageGraph: graph}, func() {
				env := setupTestEnv(t)
				_, err := evalTestCode(t, env, nil, "import evil\n")
				require.Error(t, err)
				assert.Contains(t, err.Error(), "escapes package root of remote package")
			})
		})
	})

	t.Run("module import cycles are detected cleanly without deadlocking", func(t *testing.T) {
		tmp := t.TempDir()
		writeFileIn(t, filepath.Join(tmp, "mod_a", "a.sr"), "import mod_b\nlet a 1\n")
		writeFileIn(t, filepath.Join(tmp, "mod_b", "b.sr"), "import mod_a\ndef b 2\n")
		writeFileIn(t, filepath.Join(tmp, "mod_self", "s.sr"), "import mod_self\ndef s 3\n")

		WithIsolatedModules(func() {
			WithProcessContext(ProcessContext{ScriptDir: tmp}, func() {
				_, err := LoadModule("mod_a")
				require.Error(t, err)
				assert.Contains(t, err.Error(), "module import cycle detected")
				assert.Contains(t, err.Error(), "mod_a -> mod_b -> mod_a")

				_, err = LoadModule("mod_self")
				require.Error(t, err)
				assert.Contains(t, err.Error(), "module import cycle detected")
				assert.Contains(t, err.Error(), "mod_self -> mod_self")
			})
		})
	})
}
