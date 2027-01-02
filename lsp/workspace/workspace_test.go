package workspace

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/sero-lang/sero/ast"
	"github.com/sero-lang/sero/lsp/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPureMacroSandboxBlocksIOAndNeverRunsPhase3(t *testing.T) {
	dir := t.TempDir()
	sentinel := filepath.Join(dir, "should_not_exist.txt")

	// Top-level Phase 3 side effects MUST NEVER execute during LSP analysis,
	// AND a macro attempting to call fs/write_bytes at expand time MUST be blocked!
	code := `import core/fs
import core/os

; Top-level side-effecting calls must NOT run in LSP analysis:
fs/write_bytes "` + filepath.ToSlash(sentinel) + `" ("pwned".to_bytes)
os/exit 99

; A macro that tries to perform I/O at expand time must be rejected by the sandbox:
defmacro evil_io [x]
    def _ (fs/write_bytes "` + filepath.ToSlash(sentinel) + `" ("evil".to_bytes))
    x

def y (evil_io 42)
`
	filePath := filepath.Join(dir, "main.sr")
	require.NoError(t, os.WriteFile(filePath, []byte(code), 0o644))

	ws := New(dir)
	ws.DidOpen(context.Background(), filePath, 1, code)
	fi := ws.FileIndex(context.Background(), filePath)
	require.NotNil(t, fi)

	// Neither top-level Phase 3 nor the evil macro wrote the file.
	_, statErr := os.Stat(sentinel)
	assert.True(t, os.IsNotExist(statErr), "sandbox must never execute fs/write_bytes")

	// Expect a macro error diagnostic explaining that the I/O builtin is disabled.
	foundBlocked := false
	for _, d := range fi.Diagnostics {
		if d.Source == "sero-macro" {
			assert.Contains(t, d.Message, "disabled during LSP macro expansion")
			foundBlocked = true
		}
	}
	assert.True(t, foundBlocked, "expected sandbox diagnostic for I/O macro, got: %+v", fi.Diagnostics)
}

func TestPureMacroSandboxBlocksPreludePrintlnAndDbg(t *testing.T) {
	dir := t.TempDir()
	code := `defmacro loud_print [x]
    println "should not write to stdout"
    x

defmacro loud_dbg [x]
    dbg x "macro_val"

def a (loud_print 1)
def b (loud_dbg 2)
`
	filePath := filepath.Join(dir, "main.sr")
	require.NoError(t, os.WriteFile(filePath, []byte(code), 0o644))

	ws := New(dir)
	ws.DidOpen(context.Background(), filePath, 1, code)
	fi := ws.FileIndex(context.Background(), filePath)
	require.NotNil(t, fi)

	var blockedMsgs []string
	for _, d := range fi.Diagnostics {
		if d.Source == "sero-macro" {
			blockedMsgs = append(blockedMsgs, d.Message)
		}
	}
	require.Len(t, blockedMsgs, 2, "expected sandbox diagnostics for both println and dbg macros, got: %+v", fi.Diagnostics)
	assert.Contains(t, blockedMsgs[0], "core/__io_println is disabled during LSP macro expansion")
	assert.Contains(t, blockedMsgs[1], "core/__io_eprintln is disabled during LSP macro expansion")
}

func TestMacroSandboxAllowsCoreMacrosDeriveAndPureLiteralConsts(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "pkg.xdn"), []byte("name \"app\"\nuri \"https://example.com/app\"\n"), 0o644))

	// Helper module under src/ with a trivially pure literal constant referenced AT EXPAND TIME by its macro.
	constDir := filepath.Join(dir, "src", "consts")
	require.NoError(t, os.MkdirAll(constDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(constDir, "consts.sr"), []byte(`def tag "v1_"

defmacro tagged [name]
    let [s ("".join [tag "item"])]
        `+"`"+`(~s.concat ~name)
`), 0o644))

	code := `import core/json
import consts

derive [Eq ToStr json/ToJson json/FromJson]
    struct User {
        :name Str
        :age Int
    }

anno greet [User] Str
defn greet [u]
    -> u
        :name
        (fn [s] (consts/tagged s))

def sample (User {:name "world" :age 30})
def msg (greet sample)
`
	filePath := filepath.Join(dir, "app.sr")
	require.NoError(t, os.WriteFile(filePath, []byte(code), 0o644))

	ws := New(dir)
	ws.DidOpen(context.Background(), filePath, 1, code)
	fi := ws.FileIndex(context.Background(), filePath)
	require.NotNil(t, fi)
	assert.Empty(t, fi.Diagnostics, "expected clean analysis, got: %+v", fi.Diagnostics)

	// Verify inferred type of `msg` is Str.
	foundMsg := false
	for _, def := range fi.Defs {
		if def.Name == "msg" {
			foundMsg = true
			assert.Equal(t, "Str", ast.TypeName(def.Type))
		}
	}
	assert.True(t, foundMsg, "expected indexed def for msg")
}

func TestMacroSandboxCatchesInfiniteLoopTimeout(t *testing.T) {
	dir := t.TempDir()
	code := `defmacro loop_forever [x]
    anno spin [Int] Expr
    defn spin [n]
        spin (n.+ 1)
    spin 0

def a (loop_forever 1)
`
	filePath := filepath.Join(dir, "inf.sr")
	ws := New(dir)
	ws.DidOpen(context.Background(), filePath, 1, code)
	fi := ws.FileIndex(context.Background(), filePath)
	require.NotNil(t, fi)

	foundTimeout := false
	for _, d := range fi.Diagnostics {
		if d.Source == "sero-macro" {
			assert.Contains(t, d.Message, "timed out")
			foundTimeout = true
		}
	}
	assert.True(t, foundTimeout, "expected timeout diagnostic, got: %+v", fi.Diagnostics)
}

func TestMultiErrorRecoveryDoesNotCascade(t *testing.T) {
	dir := t.TempDir()
	code := `anno add [Int Int] Int
defn add [a b]
    "not an int"

def ok_sum (add 1 2)
def bad_call (add 1 "two")
def still_ok (ok_sum.+ 10)
`
	filePath := filepath.Join(dir, "multi.sr")
	ws := New(dir)
	ws.DidOpen(context.Background(), filePath, 1, code)
	fi := ws.FileIndex(context.Background(), filePath)
	require.NotNil(t, fi)

	// Should report BOTH the return type mismatch in `add` AND the argument mismatch in `bad_call`,
	// while NOT reporting false errors on `ok_sum` or `still_ok`!
	require.Len(t, fi.Diagnostics, 2, "got diagnostics: %+v", fi.Diagnostics)
	assert.Contains(t, fi.Diagnostics[0].Message, "return type mismatch")
	assert.Contains(t, fi.Diagnostics[1].Message, "expected Int, got Str")
}

func TestDirectoryModuleOverlaysAndCrossModuleSaveDiagnostics(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "pkg.xdn"), []byte("name \"proj\"\nuri \"https://example.com/proj\"\n"), 0o644))

	libDir := filepath.Join(dir, "src", "lib")
	appDir := filepath.Join(dir, "src", "app")
	require.NoError(t, os.MkdirAll(libDir, 0o755))
	require.NoError(t, os.MkdirAll(appDir, 0o755))

	libA := filepath.Join(libDir, "a.sr")
	libB := filepath.Join(libDir, "b.sr")
	appMain := filepath.Join(appDir, "main.sr")

	require.NoError(t, os.WriteFile(libA, []byte("anno double [Int] Int\ndefn double [x]\n    x.* 2\n"), 0o644))
	require.NoError(t, os.WriteFile(libB, []byte("anno quad [Int] Int\ndefn quad [x]\n    double (double x)\n"), 0o644))
	require.NoError(t, os.WriteFile(appMain, []byte("import lib\n\ndef res (lib/quad 5)\n"), 0o644))

	ws := New(dir)
	// Initially everything is clean.
	fiApp := ws.FileIndex(context.Background(), appMain)
	require.NotNil(t, fiApp)
	assert.Empty(t, fiApp.Diagnostics)

	// Edit lib/a.sr in-memory (unsaved overlay): change `double` to take Str -> breaks sibling lib/b.sr immediately!
	brokenA := "anno double [Str] Str\ndefn double [x]\n    x\n"
	affectedChange := ws.DidChange(context.Background(), libA, 2, brokenA)
	assert.Contains(t, affectedChange, cleanPath(libB))
	fiB := ws.FileIndex(context.Background(), libB)
	require.NotNil(t, fiB)
	assert.NotEmpty(t, fiB.Diagnostics, "sibling lib/b.sr should immediately reflect unsaved overlay in lib/a.sr")

	// Now change lib/b.sr's `quad` to return Str (and save lib/b.sr) -> closed workspace file app/main.sr still works,
	// or change `quad` to take Str -> closed app/main.sr should be re-analyzed on DidSave!
	require.NoError(t, os.WriteFile(libA, []byte("anno double [Int] Int\ndefn double [x]\n    x.* 2\n"), 0o644))
	ws.DidSave(context.Background(), libA, nil)

	brokenB := "anno quad [Str] Str\ndefn quad [x]\n    x\n"
	require.NoError(t, os.WriteFile(libB, []byte(brokenB), 0o644))
	affectedSave := ws.DidSave(context.Background(), libB, &brokenB)
	assert.Contains(t, affectedSave, cleanPath(appMain), "DidSave should re-check closed workspace dependents")

	fiAppAfter := ws.FileIndex(context.Background(), appMain)
	require.NotNil(t, fiAppAfter)
	assert.NotEmpty(t, fiAppAfter.Diagnostics, "closed app/main.sr should now report type error after lib/b.sr save")
}

func TestMaterializeEmbeddedCoreReadOnly(t *testing.T) {
	cacheDir := t.TempDir()
	t.Setenv("SERO_CACHE", cacheDir)

	// Reset cached dir for test isolation.
	coreMaterializeMu.Lock()
	prev := coreMaterializeDir
	coreMaterializeDir = ""
	coreMaterializeMu.Unlock()
	defer func() {
		coreMaterializeMu.Lock()
		coreMaterializeDir = prev
		coreMaterializeMu.Unlock()
		_ = makeWritableTree(cacheDir)
	}()

	dir, err := MaterializeEmbeddedCore()
	require.NoError(t, err)
	assert.DirExists(t, dir)

	macrosPath := filepath.Join(dir, "macros.sr")
	info, err := os.Stat(macrosPath)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o444), info.Mode().Perm(), "materialized core files must be read-only 0444")
}

func TestXDNDignosticsManifestAndLockfile(t *testing.T) {
	dir := t.TempDir()
	manifestPath := filepath.Join(dir, "pkg.xdn")

	// Valid manifest with missing local dep path -> 1 warning.
	src := `name "demo"
uri "https://example.com/demo"
deps
    local_lib {:path "./nope"}
`
	fi := AnalyzeXDN(manifestPath, src)
	require.Len(t, fi.Diagnostics, 1)
	assert.Equal(t, protocol.SeverityWarning, fi.Diagnostics[0].Severity)
	assert.Contains(t, fi.Diagnostics[0].Message, "./nope")

	// Removed `main` section -> error diagnostic.
	fiMain := AnalyzeXDN(manifestPath, "name \"demo\"\nmain \"main.sr\"\n")
	require.NotEmpty(t, fiMain.Diagnostics)
	assert.Equal(t, protocol.SeverityError, fiMain.Diagnostics[0].Severity)
	assert.Contains(t, fiMain.Diagnostics[0].Message, "unknown manifest section \"main\"")

	// Invalid pkg.lock.xdn -> error diagnostic.
	lockPath := filepath.Join(dir, "pkg.lock.xdn")
	fiLock := AnalyzeXDN(lockPath, "lock_version 999\n")
	assert.NotEmpty(t, fiLock.Diagnostics)
	assert.Equal(t, protocol.SeverityError, fiLock.Diagnostics[0].Severity)
}

func TestSymlinkedWorkspaceUnsavedOverlayAndClientPath(t *testing.T) {
	realDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(realDir, "pkg.xdn"), []byte("name \"sym\"\nuri \"https://example.com/sym\"\n"), 0o644))
	require.NoError(t, os.MkdirAll(filepath.Join(realDir, "src", "sub"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(realDir, "src", "sub", "lib.sr"), []byte("anno two [] Int\ndefn two []\n    2\n"), 0o644))

	linkBase := t.TempDir()
	linkDir := filepath.Join(linkBase, "ws-link")
	require.NoError(t, os.Symlink(realDir, linkDir))

	// Non-existent unsaved file inside symlinked root must resolve its parent
	// symlinks identically to cleanPath(linkDir) (macOS /var -> /private/var).
	unsavedPath := filepath.Join(linkDir, "unsaved.sr")
	nestedUnsaved := filepath.Join(linkDir, "newdir", "nested.sr")
	assert.Equal(t, cleanPath(linkDir), filepath.Dir(cleanPath(unsavedPath)))
	assert.Equal(t, filepath.Join(cleanPath(linkDir), "newdir"), filepath.Dir(cleanPath(nestedUnsaved)))

	ws := New(linkDir)
	code := "import sub\n\ndef x (sub/two)\n"
	ws.DidOpen(context.Background(), unsavedPath, 1, code)
	fi := ws.FileIndex(context.Background(), unsavedPath)
	require.NotNil(t, fi)
	assert.Empty(t, fi.Diagnostics)

	// ClientPath preserves the symlinked client paths for both opened and unopened files.
	assert.Equal(t, absCleanPath(unsavedPath), ws.ClientPath(fi.FilePath))
	unopenedLib := filepath.Join(linkDir, "src", "sub", "lib.sr")
	assert.Equal(t, absCleanPath(unopenedLib), ws.ClientPath(filepath.Join(realDir, "src", "sub", "lib.sr")))
}

func TestRootDevFileAndMainIsolationInLSP(t *testing.T) {
	wsDir := t.TempDir()

	// External dev_dep DSL package (`chore`) with src/ library exporting a doc-capturing macro.
	choreDir := filepath.Join(wsDir, "chore")
	require.NoError(t, os.MkdirAll(filepath.Join(choreDir, "src"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(choreDir, "pkg.xdn"), []byte("name \"chore\"\nuri \"https://github.com/sero-lang/chore\"\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(choreDir, "src", "chore.sr"), []byte(`defmacro deftask [name body]
    def _doc (&doc.unwrap_or "")
    `+"`"+`(do
        (anno ~name [] Str)
        (defn ~name [] ~body))
`), 0o644))

	// Consumer project with root main.sr, root chores.sr, and src/ library.
	appDir := filepath.Join(wsDir, "app")
	require.NoError(t, os.MkdirAll(filepath.Join(appDir, "src", "util"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(appDir, "pkg.xdn"), []byte(`name "app"
uri "https://example.com/app"
dev_deps
    chore {:path "../chore"}
`), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(appDir, "src", "root.sr"), []byte("def root_val \"root\"\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(appDir, "src", "util", "u.sr"), []byte("def tag \"util\"\n"), 0o644))

	// Root chores.sr imports dev_dep `chore` (with ;; doc comment above macro) and own src/ modules -> 0 diagnostics!
	choresCode := `import chore [deftask]
import app
import util

;; Build task
deftask build
    app/root_val.concat util/tag
`
	choresPath := filepath.Join(appDir, "chores.sr")
	require.NoError(t, os.WriteFile(choresPath, []byte(choresCode), 0o644))

	// Root main.sr importing own src/ modules -> 0 diagnostics (and does not collide with chores.sr)!
	mainOKCode := `import app
import util

def out (app/root_val.concat util/tag)
`
	mainPath := filepath.Join(appDir, "main.sr")
	require.NoError(t, os.WriteFile(mainPath, []byte(mainOKCode), 0o644))

	ws := New(appDir)
	ws.DidOpen(context.Background(), choresPath, 1, choresCode)
	fiChores := ws.FileIndex(context.Background(), choresPath)
	require.NotNil(t, fiChores)
	assert.Empty(t, fiChores.Diagnostics, "chores.sr should resolve dev_deps and expand doc-annotated macros cleanly: %+v", fiChores.Diagnostics)

	ws.DidOpen(context.Background(), mainPath, 1, mainOKCode)
	fiMain := ws.FileIndex(context.Background(), mainPath)
	require.NotNil(t, fiMain)
	assert.Empty(t, fiMain.Diagnostics, "main.sr should resolve own src/ modules cleanly: %+v", fiMain.Diagnostics)

	// Root main.sr trying to import a dev_dep MUST report a diagnostic!
	mainBadCode := "import chore [deftask]\n"
	ws.DidChange(context.Background(), mainPath, 2, mainBadCode)
	fiMainBad := ws.FileIndex(context.Background(), mainPath)
	require.NotNil(t, fiMainBad)
	require.NotEmpty(t, fiMainBad.Diagnostics)
	assert.Contains(t, fiMainBad.Diagnostics[0].Message, "dev_deps are only available")

	// Import completion in chores.sr includes dev_dep `chore`, self `app`, and `util`,
	// whereas main.sr excludes dev_dep `chore` and includes `app` and `util`.
	choresMods := ws.LocalImportableModules(choresPath)
	assert.Contains(t, choresMods, "chore")
	assert.Contains(t, choresMods, "app")
	assert.Contains(t, choresMods, "util")

	mainMods := ws.LocalImportableModules(mainPath)
	assert.NotContains(t, mainMods, "chore")
	assert.Contains(t, mainMods, "app")
	assert.Contains(t, mainMods, "util")
}
