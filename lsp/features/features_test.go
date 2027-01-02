package features

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sero-lang/sero/lsp/protocol"
	"github.com/sero-lang/sero/lsp/workspace"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// posOf finds the 0-based UTF-16 LSP Position of the first occurrence of needle in src.
func posOf(t *testing.T, src, needle string) protocol.Position {
	t.Helper()
	idx := strings.Index(src, needle)
	require.GreaterOrEqual(t, idx, 0, "needle %q not found in source", needle)
	return protocol.NewLineIndex(src).OffsetToPosition(idx)
}

// posOfNth finds the 0-based UTF-16 LSP Position of the n-th (1-based) occurrence of needle in src.
func posOfNth(t *testing.T, src, needle string, n int) protocol.Position {
	t.Helper()
	off := 0
	for i := 0; i < n; i++ {
		idx := strings.Index(src[off:], needle)
		require.GreaterOrEqual(t, idx, 0, "occurrence %d of %q not found", i+1, needle)
		if i == n-1 {
			return protocol.NewLineIndex(src).OffsetToPosition(off + idx)
		}
		off += idx + len(needle)
	}
	t.Fatalf("unreachable")
	return protocol.Position{}
}

func TestHoverDocsBuiltinsAndStructs(t *testing.T) {
	dir := t.TempDir()
	code := `;; Represents a user account.
struct User {
    ;; Full display name.
    :name Str
    :age Int
}

;; Greets a user politely.
anno greet [User] Str
defn greet [u]
    "hi ".concat (:name u)

def u (User {:name "Alice" :age 30})
def nums [1 2 3]
def doubled (nums.map (fn [x] (x.* 2)))
`
	filePath := filepath.Join(dir, "main.sr")
	ws := workspace.New(dir)
	ws.DidOpen(context.Background(), filePath, 1, code)
	fi := ws.FileIndex(context.Background(), filePath)
	require.NotNil(t, fi)
	assert.Empty(t, fi.Diagnostics)

	// Hover on `greet` defn -> anno signature + ;; doc.
	hGreet := Hover(fi, posOfNth(t, code, "greet", 2))
	require.NotNil(t, hGreet)
	assert.Contains(t, hGreet.Contents.Value, "anno greet [User] Str")
	assert.Contains(t, hGreet.Contents.Value, "Greets a user politely.")

	// Hover on `:name` field access -> Str + field doc.
	hField := Hover(fi, posOfNth(t, code, ":name", 2))
	require.NotNil(t, hField)
	assert.Contains(t, hField.Contents.Value, "Str")
	assert.Contains(t, hField.Contents.Value, "Full display name.")

	// Hover on `User` type ref -> struct preview + struct doc.
	hStruct := Hover(fi, posOf(t, code, "User {:name"))
	require.NotNil(t, hStruct)
	assert.Contains(t, hStruct.Contents.Value, "struct User")
	assert.Contains(t, hStruct.Contents.Value, ":name Str")
	assert.Contains(t, hStruct.Contents.Value, "Represents a user account.")

	// Hover on Go-backed builtin method `map` -> signature + builtin doc from ast/builtin_docs.go!
	hMap := Hover(fi, posOf(t, code, "map (fn"))
	require.NotNil(t, hMap)
	assert.Contains(t, hMap.Contents.Value, "Vec.map")
	assert.Contains(t, hMap.Contents.Value, "Applies `f` to every element")
}

func TestSemanticTokensAndDocumentSymbols(t *testing.T) {
	dir := t.TempDir()
	code := `;; Doc comment.
struct Point {
    :x Int
    :y Int
}

enum Color
    Red
    Rgb Int Int Int

protocol Show [a]
    anno show [a] Str

impl Show Point
    defn show [p]
        (:x p).to_str

anno origin [] Point
defn origin []
    Point {:x 0 :y 0}
`
	filePath := filepath.Join(dir, "shapes.sr")
	ws := workspace.New(dir)
	ws.DidOpen(context.Background(), filePath, 1, code)
	fi := ws.FileIndex(context.Background(), filePath)
	require.NotNil(t, fi)
	assert.Empty(t, fi.Diagnostics)

	// Semantic tokens should be non-empty, divisible by 5, and include documentation comment & struct/enum/protocol.
	st := SemanticTokens(fi)
	require.NotEmpty(t, st.Data)
	assert.Equal(t, 0, len(st.Data)%5)

	// Verify first token is the `;; Doc comment.` with documentation modifier bit!
	assert.Equal(t, uint32(tokTypeComment), st.Data[3])
	assert.NotEqual(t, uint32(0), st.Data[4]&tokModDocumentation)

	// DocumentSymbols outline hierarchy.
	syms := DocumentSymbols(fi)
	names := make([]string, len(syms))
	for i, s := range syms {
		names[i] = s.Name
	}
	assert.Contains(t, names, "Point")
	assert.Contains(t, names, "Color")
	assert.Contains(t, names, "Show")
	assert.Contains(t, names, "origin")

	for _, s := range syms {
		if s.Name == "Point" {
			assert.Equal(t, protocol.SymbolStruct, s.Kind)
			require.Len(t, s.Children, 2)
		}
		if s.Name == "Color" {
			assert.Equal(t, protocol.SymbolEnum, s.Kind)
			require.Len(t, s.Children, 2)
		}
		if s.Name == "Show" {
			assert.Equal(t, protocol.SymbolInterface, s.Kind)
			require.Len(t, s.Children, 1)
		}
	}
}

func TestInlayHintsAndDocumentHighlight(t *testing.T) {
	dir := t.TempDir()
	code := `anno double [Int] Int
defn double [n]
    let [lit 10
         res (n.* 2)]
        res.+ lit

def obvious 42
def computed (double 5)
def mapped ([1 2 3].map (fn [x] (x.+ 1)))
def matched
    match (Some 7)
        None
            0
        (Some v)
            v.+ 1
`
	filePath := filepath.Join(dir, "hints.sr")
	ws := workspace.New(dir)
	ws.DidOpen(context.Background(), filePath, 1, code)
	fi := ws.FileIndex(context.Background(), filePath)
	require.NotNil(t, fi)
	assert.Empty(t, fi.Diagnostics)

	fullRange := protocol.Range{
		Start: protocol.Position{Line: 0, Character: 0},
		End:   protocol.Position{Line: 100, Character: 0},
	}
	hints := InlayHints(fi, fullRange)

	// Check which symbols received hints!
	hintedNames := make(map[string]string)
	for _, h := range hints {
		lineText := fi.LineIndex.LineText(h.Position.Line)
		byteCol := protocol.UTF16ToByteOffset(lineText, h.Position.Character)
		start := byteCol
		for start > 0 && isIdentByte(lineText[start-1]) {
			start--
		}
		hintedNames[lineText[start:byteCol]] = h.Label
	}

	// Non-literal let/def, anonymous fn param, and match binding MUST have hints:
	assert.Equal(t, ": Int", hintedNames["res"])
	assert.Equal(t, ": Int", hintedNames["computed"])
	assert.Equal(t, ": Int", hintedNames["x"])
	assert.Equal(t, ": Int", hintedNames["v"])

	// Obvious literals (`lit 10`, `obvious 42`) and `defn` param (`n`) MUST NOT have hints!
	assert.NotContains(t, hintedNames, "lit")
	assert.NotContains(t, hintedNames, "obvious")
	assert.NotContains(t, hintedNames, "n")

	// DocumentHighlight on `res` highlights def (Write) + use (Read).
	hl := DocumentHighlight(fi, posOf(t, code, "res (n.* 2)"))
	require.Len(t, hl, 2)
	assert.Equal(t, protocol.HighlightWrite, hl[0].Kind)
	assert.Equal(t, protocol.HighlightRead, hl[1].Kind)
}

func TestDefinitionLocalCrossModuleCoreAndBuiltins(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "pkg.xdn"), []byte("name \"nav\"\nuri \"https://example.com/nav\"\n"), 0o644))

	mathDir := filepath.Join(dir, "src", "math")
	require.NoError(t, os.MkdirAll(mathDir, 0o755))
	mathFile := filepath.Join(mathDir, "ops.sr")
	require.NoError(t, os.WriteFile(mathFile, []byte("anno add [Int Int] Int\ndefn add [a b]\n    a.+ b\n"), 0o644))

	mainCode := `import math
import core/fs

def total (math/add 1 2)
def flag
    cond
        (total.> 0) 1
        true 0
def ys ([1 2].map (fn [x] x))
def _ (println (dbg total "sum"))
`
	mainFile := filepath.Join(dir, "main.sr")
	require.NoError(t, os.WriteFile(mainFile, []byte(mainCode), 0o644))

	ws := workspace.New(dir)
	ws.DidOpen(context.Background(), mainFile, 1, mainCode)
	fi := ws.FileIndex(context.Background(), mainFile)
	require.NotNil(t, fi)
	assert.Empty(t, fi.Diagnostics)

	// Go-to-Def on `add` in `math/add` -> jumps to math/ops.sr!
	defAdd := Definition(context.Background(), ws, fi, posOf(t, mainCode, "add 1 2"))
	require.NotNil(t, defAdd)
	assert.Equal(t, protocol.PathToURI(mathFile), defAdd.URI)
	assert.Equal(t, 1, defAdd.Range.Start.Line)

	// Go-to-Def on `cond` core macro -> jumps to core/macros.sr (on-disk or materialized cache)!
	defCond := Definition(context.Background(), ws, fi, posOf(t, mainCode, "cond"))
	require.NotNil(t, defCond)
	assert.True(t, strings.HasSuffix(protocol.URIToPath(defCond.URI), "macros.sr"), "got %s", defCond.URI)

	// Go-to-Def on unqualified prelude `println` and `dbg` -> jumps to core/print.sr!
	defPrintln := Definition(context.Background(), ws, fi, posOf(t, mainCode, "println"))
	require.NotNil(t, defPrintln)
	assert.True(t, strings.HasSuffix(protocol.URIToPath(defPrintln.URI), "print.sr"), "got %s", defPrintln.URI)

	defDbg := Definition(context.Background(), ws, fi, posOf(t, mainCode, "dbg"))
	require.NotNil(t, defDbg)
	assert.True(t, strings.HasSuffix(protocol.URIToPath(defDbg.URI), "print.sr"), "got %s", defDbg.URI)

	// Go-to-Def on Go-backed builtin `map` -> nil (hover-only as designed)!
	defMap := Definition(context.Background(), ws, fi, posOf(t, mainCode, "map (fn"))
	assert.Nil(t, defMap)
}

func TestCompletionDotSlashColonImportAndGeneral(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "pkg.xdn"), []byte("name \"comp\"\nuri \"https://example.com/comp\"\n"), 0o644))

	utilDir := filepath.Join(dir, "src", "util")
	require.NoError(t, os.MkdirAll(utilDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(utilDir, "util.sr"), []byte(";; Helper function.\nanno helper [Int] Int\ndefn helper [x]\n    x.+ 1\n"), 0o644))

	baseCode := `import util

struct User {
    ;; The user's login handle.
    :handle Str
    :score Int
}

impl User
    anno new [Str] User
    defn new [h]
        User {:handle h :score 0}

    anno greet [User] Str
    defn greet [u]
        "hi ".concat (:handle u)

def u (User.new "alice")
`
	filePath := filepath.Join(dir, "main.sr")
	ws := workspace.New(dir)

	// 1. Dot completion on value `u.` -> offers `greet` (method), does NOT offer `new` (associated) and does NOT offer `:handle` (strict namespace separation!).
	codeDotVal := baseCode + "\ndef x (u.)\n"
	ws.DidOpen(context.Background(), filePath, 1, codeDotVal)
	fi := ws.FileIndex(context.Background(), filePath)
	posAfterDot := posOf(t, codeDotVal, "u.)")
	posAfterDot.Character += 2 // right after `u.`
	resDot := Completion(context.Background(), ws, fi, posAfterDot)
	labels := completionLabels(resDot)
	assert.Contains(t, labels, "greet")
	assert.NotContains(t, labels, "new", "associated function must not appear on value receiver")
	assert.NotContains(t, labels, ":handle", "struct fields must not appear on `.`")
	assert.NotContains(t, labels, "handle", "struct fields must not appear on `.`")

	// 2. Dot completion on Type `User.` -> offers associated `new` AND unbound `greet`!
	codeDotType := baseCode + "\ndef x (User.)\n"
	ws.DidChange(context.Background(), filePath, 2, codeDotType)
	fi = ws.FileIndex(context.Background(), filePath)
	posAfterTypeDot := posOf(t, codeDotType, "User.)")
	posAfterTypeDot.Character += 5
	resTypeDot := Completion(context.Background(), ws, fi, posAfterTypeDot)
	typeLabels := completionLabels(resTypeDot)
	assert.Contains(t, typeLabels, "new")
	assert.Contains(t, typeLabels, "greet")

	// 3. Slash completion on `util/` -> offers `helper`!
	codeSlash := baseCode + "\ndef x (util/)\n"
	ws.DidChange(context.Background(), filePath, 3, codeSlash)
	fi = ws.FileIndex(context.Background(), filePath)
	posAfterSlash := posOf(t, codeSlash, "util/)")
	posAfterSlash.Character += 5
	resSlash := Completion(context.Background(), ws, fi, posAfterSlash)
	assert.Contains(t, completionLabels(resSlash), "helper")

	// 4. Colon completion inside `User {:` -> offers `handle` and `score` with docs!
	codeColonStruct := baseCode + "\ndef u2 (User {:})\n"
	ws.DidChange(context.Background(), filePath, 4, codeColonStruct)
	fi = ws.FileIndex(context.Background(), filePath)
	posAfterColon := posOf(t, codeColonStruct, "{:}")
	posAfterColon.Character += 2
	resColon := Completion(context.Background(), ws, fi, posAfterColon)
	colonLabels := completionLabels(resColon)
	assert.Contains(t, colonLabels, "handle")
	assert.Contains(t, colonLabels, "score")

	// 5. Colon completion inside `(: u)` -> offers `handle` and `score`!
	codeColonAccess := baseCode + "\ndef h (: u)\n"
	ws.DidChange(context.Background(), filePath, 5, codeColonAccess)
	fi = ws.FileIndex(context.Background(), filePath)
	posAccessColon := posOf(t, codeColonAccess, "(: u)")
	posAccessColon.Character += 2
	resAccessColon := Completion(context.Background(), ws, fi, posAccessColon)
	assert.Contains(t, completionLabels(resAccessColon), "handle")

	// 6. Import completion `import co` -> offers `core`, `core/json`, `core/fs`, ...
	codeImport := "import co\n"
	ws.DidChange(context.Background(), filePath, 6, codeImport)
	fi = ws.FileIndex(context.Background(), filePath)
	resImp := Completion(context.Background(), ws, fi, protocol.Position{Line: 0, Character: 9})
	impLabels := completionLabels(resImp)
	assert.Contains(t, impLabels, "core")
	assert.Contains(t, impLabels, "core/json")
}

func TestSignatureHelp(t *testing.T) {
	dir := t.TempDir()
	code := `;; Sums three numbers.
anno sum3 [Int Int Int] Int
defn sum3 [a b c]
    (a.+ b).+ c

def r (sum3 1 2 3)
`
	filePath := filepath.Join(dir, "sig.sr")
	ws := workspace.New(dir)
	ws.DidOpen(context.Background(), filePath, 1, code)
	fi := ws.FileIndex(context.Background(), filePath)
	require.NotNil(t, fi)

	// Cursor on the 2nd argument (`2`) -> ActiveParameter == 1!
	sh := SignatureHelp(context.Background(), ws, fi, posOf(t, code, "2 3)"))
	require.NotNil(t, sh)
	require.Len(t, sh.Signatures, 1)
	assert.Contains(t, sh.Signatures[0].Label, "sum3 [Int Int Int] -> Int")
	assert.Equal(t, 1, sh.ActiveParameter)
	require.NotNil(t, sh.Signatures[0].Documentation)
	assert.Contains(t, sh.Signatures[0].Documentation.Value, "Sums three numbers.")
}

func TestReferencesAndWorkspaceRename(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "pkg.xdn"), []byte("name \"ren\"\nuri \"https://example.com/ren\"\n"), 0o644))

	modelDir := filepath.Join(dir, "src", "model")
	appDir := filepath.Join(dir, "src", "app")
	require.NoError(t, os.MkdirAll(modelDir, 0o755))
	require.NoError(t, os.MkdirAll(appDir, 0o755))

	modelCode := `protocol Printable [a]
    anno render [a] Str

struct User {
    :name Str
}

impl Printable User
    defn render [u]
        :name u

anno format_user [User] Str
defn format_user [u]
    u.render
`
	appCode := `import model
import model [User]

def alice (User {:name "Alice"})
def n1 (:name alice)
def alice2 (:name alice "Alicia")
def {:name n2} alice2
def n3 (get_in alice [:name])
def s1 (alice.render)
def s2 (model/format_user alice)
`
	modelPath := filepath.Join(modelDir, "model.sr")
	appPath := filepath.Join(appDir, "app.sr")
	require.NoError(t, os.WriteFile(modelPath, []byte(modelCode), 0o644))
	require.NoError(t, os.WriteFile(appPath, []byte(appCode), 0o644))

	ws := workspace.New(dir)
	ws.DidOpen(context.Background(), modelPath, 1, modelCode)
	ws.DidOpen(context.Background(), appPath, 1, appCode)
	fiModel := ws.FileIndex(context.Background(), modelPath)
	fiApp := ws.FileIndex(context.Background(), appPath)
	require.Empty(t, fiModel.Diagnostics)
	require.Empty(t, fiApp.Diagnostics)

	// 1. Rename protocol method `render` from call site `alice.render` in app.sr!
	// Must update: protocol Printable `anno render`, `impl Printable User` `defn render`, `u.render`, AND `alice.render`!
	editProto, err := Rename(context.Background(), ws, fiApp, posOf(t, appCode, "render)"), "display")
	require.NoError(t, err)
	require.NotNil(t, editProto)
	assert.Len(t, editProto.Changes[protocol.PathToURI(modelPath)], 3, "protocol anno + impl defn + u.render in model.sr")
	assert.Len(t, editProto.Changes[protocol.PathToURI(appPath)], 1, "alice.render in app.sr")

	// 2. Rename struct `:name` field across BOTH files (`struct`, `:name u`, `{:name "Alice"}`, `(:name alice)`, `(:name alice "Alicia")`, `{:name n2}`, `get_in alice [:name]`)!
	editField, err := Rename(context.Background(), ws, fiModel, posOf(t, modelCode, ":name Str"), "full_name")
	require.NoError(t, err)
	require.NotNil(t, editField)
	assert.Len(t, editField.Changes[protocol.PathToURI(modelPath)], 2)
	assert.Len(t, editField.Changes[protocol.PathToURI(appPath)], 5, "literal + get + set + destructuring + get_in")
	for _, ed := range editField.Changes[protocol.PathToURI(appPath)] {
		assert.Equal(t, ":full_name", ed.NewText)
	}

	// 3. Rename `format_user` updates `anno`, `defn`, AND `model/format_user` (editing ONLY `format_user`, preserving `model/`)!
	editFn, err := Rename(context.Background(), ws, fiModel, posOf(t, modelCode, "format_user [u]"), "show_user")
	require.NoError(t, err)
	assert.Len(t, editFn.Changes[protocol.PathToURI(modelPath)], 2, "anno + defn")
	appEdits := editFn.Changes[protocol.PathToURI(appPath)]
	require.Len(t, appEdits, 1)
	// Verify the edit range starts right AFTER `model/`, not at `model`!
	appLine := fiApp.LineIndex.LineText(appEdits[0].Range.Start.Line)
	replaced := appLine[appEdits[0].Range.Start.Character:appEdits[0].Range.End.Character]
	assert.Equal(t, "format_user", replaced)

	// 4. Reject invalid capitalization: renaming type `User` to lowercase `user` must fail!
	_, err = Rename(context.Background(), ws, fiModel, posOf(t, modelCode, "User {"), "user")
	assert.Error(t, err)

	// 5. Reject renaming core/builtin macro `get_in`!
	_, err = PrepareRename(context.Background(), ws, fiApp, posOf(t, appCode, "get_in"))
	assert.Error(t, err)
}

func completionLabels(list protocol.CompletionList) []string {
	out := make([]string, len(list.Items))
	for i, it := range list.Items {
		out[i] = it.Label
	}
	return out
}

func TestPipelineCompletionDotMethodSigHelpAndReadOnlyProtocolRename(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "pkg.xdn"), []byte("name \"edge\"\nuri \"https://example.com/edge\"\n"), 0o644))

	code := `struct Item {
    :title Str
    :count Int
}

impl Item
    anno label [Item Str] Str
    defn label [it pfx]
        pfx.concat (:title it)

impl ToStr Item
    defn to_str [it]
        :title it

def it (Item {:title "book" :count 2})
def labeled (it.label "item: ")
`
	filePath := filepath.Join(dir, "edge.sr")
	ws := workspace.New(dir)
	ws.DidOpen(context.Background(), filePath, 1, code)
	fi := ws.FileIndex(context.Background(), filePath)
	require.NotNil(t, fi)
	assert.Empty(t, fi.Diagnostics)

	// 1. Signature help on dot-method call `(it.label "item: ")` strips receiver `Item` so param 0 is `Str`!
	sh := SignatureHelp(context.Background(), ws, fi, posOf(t, code, `"item: "`))
	require.NotNil(t, sh)
	require.Len(t, sh.Signatures, 1)
	assert.Equal(t, 0, sh.ActiveParameter)
	require.Len(t, sh.Signatures[0].Parameters, 1)
	assert.Equal(t, "Str", sh.Signatures[0].Parameters[0].Label)

	// 2. Rename on `impl ToStr Item` `defn to_str` MUST be rejected because `ToStr` is a built-in read-only protocol!
	_, err := PrepareRename(context.Background(), ws, fi, posOf(t, code, "to_str [it]"))
	assert.Error(t, err)

	// 3. Pipeline `-> it\n    .` completion offers `label` and `to_str` (strictly NO `:title` / `:count`)!
	pipeDot := code + "\ndef p\n    -> it\n        .\n"
	ws.DidChange(context.Background(), filePath, 2, pipeDot)
	fi = ws.FileIndex(context.Background(), filePath)
	posDot := posOf(t, pipeDot, "        .")
	posDot.Character += 9
	resDot := Completion(context.Background(), ws, fi, posDot)
	dotLabels := completionLabels(resDot)
	assert.Contains(t, dotLabels, "label")
	assert.Contains(t, dotLabels, "to_str")
	assert.NotContains(t, dotLabels, "title")

	// 4. Pipeline `-> it\n    :` completion offers `title` and `count`!
	pipeColon := code + "\ndef p\n    -> it\n        :\n"
	ws.DidChange(context.Background(), filePath, 3, pipeColon)
	fi = ws.FileIndex(context.Background(), filePath)
	posColon := posOf(t, pipeColon, "        :")
	posColon.Character += 9
	resColon := Completion(context.Background(), ws, fi, posColon)
	colonLabels := completionLabels(resColon)
	assert.Contains(t, colonLabels, "title")
	assert.Contains(t, colonLabels, "count")
}

func TestSymlinkedWorkspaceDefinitionCompletionAndRename(t *testing.T) {
	realDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(realDir, "pkg.xdn"), []byte("name \"symfeat\"\nuri \"https://example.com/symfeat\"\n"), 0o644))
	require.NoError(t, os.MkdirAll(filepath.Join(realDir, "src", "math"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(realDir, "src", "math", "ops.sr"), []byte("anno add [Int Int] Int\ndefn add [a b]\n    a.+ b\n"), 0o644))

	linkBase := t.TempDir()
	linkDir := filepath.Join(linkBase, "ws-link")
	require.NoError(t, os.Symlink(realDir, linkDir))

	mathLinkPath := filepath.Join(linkDir, "src", "math", "ops.sr")
	mainLinkPath := filepath.Join(linkDir, "main.sr")
	mainCode := "import math\n\ndef total (math/add 1 2)\n"

	ws := workspace.New(linkDir)
	// Open unsaved main.sr under the symlinked root (never written to disk).
	ws.DidOpen(context.Background(), mainLinkPath, 1, mainCode)
	fi := ws.FileIndex(context.Background(), mainLinkPath)
	require.NotNil(t, fi)
	assert.Empty(t, fi.Diagnostics)

	// 1. Definition to unopened sibling module returns symlinked client URI.
	defAdd := Definition(context.Background(), ws, fi, posOf(t, mainCode, "add 1 2"))
	require.NotNil(t, defAdd)
	assert.Equal(t, protocol.PathToURI(mathLinkPath), defAdd.URI)

	// 2. Rename across symlinked workspace keys WorkspaceEdit.Changes by client URIs.
	edit, err := Rename(context.Background(), ws, fi, posOf(t, mainCode, "add 1 2"), "sum")
	require.NoError(t, err)
	require.NotNil(t, edit)
	assert.Len(t, edit.Changes[protocol.PathToURI(mathLinkPath)], 2)
	assert.Len(t, edit.Changes[protocol.PathToURI(mainLinkPath)], 1)

	// 3. Completion on unsaved symlinked file works.
	slashCode := mainCode + "\ndef y (math/)\n"
	ws.DidChange(context.Background(), mainLinkPath, 2, slashCode)
	fi = ws.FileIndex(context.Background(), mainLinkPath)
	require.NotNil(t, fi)
	posSlash := posOf(t, slashCode, "math/)")
	posSlash.Character += 5
	res := Completion(context.Background(), ws, fi, posSlash)
	assert.Contains(t, completionLabels(res), "add")
}
