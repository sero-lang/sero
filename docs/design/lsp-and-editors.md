# Sero Language Server (`sero lsp`) & Editor Support Design

**Status:** Implemented (Stages 1–6).

This document specifies Sero's built-in Language Server Protocol (LSP) server (`sero lsp`), compiler instrumentation for rich static analysis, universal syntax highlighting (TextMate grammar + LSP Semantic Tokens), the first-class VS Code extension (including forks such as Cursor and VSCodium), and lightweight LSP setup configurations for Neovim, Zed, Helix, and Emacs — covering both `.sr` source files and `.xdn` data manifests (`pkg.xdn`, `pkg.lock.xdn`).

---

## Goals & Non-Goals

### Goals
- **Maximum editor coverage with minimal duplicated code:**
  - Reuse Sero's existing Go [`lexer`](../../lexer/lexer.go), [`parser`](../../parser/parser.go), macro expander, [`typechecker`](../../typechecker/checker.go), and [`pkgmgr`](../../pkgmgr/manifest.go) directly inside `sero lsp` — single source of truth, zero duplicate parsers, zero CGO.
  - Emit **LSP Semantic Tokens** (`textDocument/semanticTokens/full`) so *every* LSP-capable editor (VS Code, Neovim, Zed, Helix, Emacs, Sublime, JetBrains) gets accurate semantic highlighting from one Go implementation.
  - Ship a compact **TextMate grammar** (`.tmLanguage.json`) for instant zero-latency lexical highlighting of `.sr` and `.xdn` files in VS Code & forks (reusable in Sublime, JetBrains TextMate bundles, GitHub Linguist, and Shiki).
- **Monorepo, single binary:**
  - `sero lsp` lives in `lsp/` and compiles into the single `CGO_ENABLED=0` `sero` binary alongside `sero run`, `sero test`, and `sero pkg`, with **zero new `go.mod` dependencies** (stdlib JSON-RPC 2.0 + typed LSP 3.17 structs).
  - Editor integrations live in-repo under `editors/` during alpha so syntax/special-form changes stay atomically in sync (enforced by automated tests) and can be split into separate repos later if needed.
- **Full IDE feature set in v1:**
  - Live diagnostics (lex, parse, macro-expand, typecheck — with multi-error recovery — plus `pkg.xdn` / `pkg.lock.xdn` schema validation).
  - Semantic tokens.
  - Hover (inferred types, `anno` signatures, `;;` Markdown docs, and concise Go-backed built-in docs from `ast/builtin_docs.go`).
  - Go-to-definition (locals, sibling files in a directory module, workspace imports, git deps, and embedded `core/*` stdlib via read-only disk cache; hover-only no-op on Go-backed builtins).
  - Auto-completion (in-scope bindings/types/macros, `.` strictly receiver & associated methods, `mod/` members, `:keyword` struct fields, and `import` paths).
  - Document symbols / outline & same-file document highlight (`textDocument/documentHighlight`).
  - Inferred-type inlay hints (`textDocument/inlayHint` on non-literal `def`/`let` bindings, anonymous `fn` params, and `match` pattern bindings).
  - Signature help.
  - Find all references & workspace-wide rename symbol (including `anno`/`defn` pairs, coordinated `protocol` + all `impl` blocks + call sites, and struct `:keyword` fields).
- **Safe on untrusted workspaces:**
  - Never run Phase 3 (runtime evaluation) on user files or workspace imports.
  - Run Phase 1 macro expansion inside a **pure capability sandbox** (declarations-only macro env, I/O/OS/network native builtins blocked at expand time, plus per-expansion timeout & panic recovery).
- **Zero-friction VS Code setup:**
  - Locate `sero` via `sero.server.path` → `PATH` → workspace-local `./sero` → optional prompted download from GitHub Releases (`sero-lang/sero`, configurable, alpha prereleases included, SHA-256 verified against `checksums.txt`).

### Non-Goals (v1)
- Custom Sero color theme/palette (highlighting uses standard TextMate scopes & LSP semantic token types so any user theme works cleanly).
- Tree-sitter grammar & C external indentation scanner (deferred; LSP semantic tokens cover semantic highlighting in Neovim/Zed/Helix/Emacs for now).
- Code formatter (`sero fmt` / `textDocument/formatting`) — separate future design topic covering indentation and leading `,` continuation conventions.
- Live REPL / nREPL protocol integration or DAP debugger.
- Automated code actions / quick-fixes (e.g. auto-import, generate `match` arms) — clean v2 follow-up on top of the v1 analysis model.

---

## Core Design Decisions

### 1. Repository Layout & CLI Surface

```
main.go                         adds `case "lsp": return lsp.RunCLI(...)`
lsp/                            Go LSP server (zero new go.mod deps)
  doc.go                        package overview & file map
  cli.go                        `sero lsp [--stdio] [--log <file>]` entrypoint
  protocol/                     stdlib JSON-RPC 2.0 framing + LSP 3.17 types
    transport.go                Content-Length reader/writer, request/notification loop
    types.go                    LSP 3.17 structs, ranges, capabilities, error codes
    encoding.go                 1-based byte (Line, Col) <-> 0-based UTF-16 Position
  workspace/                    workspace state, overlays, module graph, indexing
    workspace.go                open-buffer overlay, pkg.xdn root discovery, cache
    core_cache.go               read-only materialization of embedded core/*.sr
    analyzer.go                 pure Phase 1 + Phase 2 analysis of directory modules
    sandbox.go                  pure capability sandbox (blocks I/O natives, timeout/panic)
    xdn.go                      pkg.xdn / pkg.lock.xdn parse + schema diagnostics
    index.go                    symbol table, def/ref spans, scope snapshots, cross-file index
  features/                     LSP capability handlers over workspace snapshots
    diagnostics.go              lex/parse/macro/type/xdn -> lsp.Diagnostic
    semantic_tokens.go          lexer tokens + semantic index -> LSP delta-encoded tokens
    hover.go                    types, anno signatures, `;;` Markdown docs, struct fields
    definition.go               go-to-definition (locals, module, workspace, core cache)
    completion.go               in-scope, `.` methods, `mod/` members, `:keyword`, imports
    symbols.go                  textDocument/documentSymbol hierarchical outline
    signature_help.go           active call target & parameter index highlighting
    references.go               find-references across lexical scope or workspace
    rename.go                   prepareRename + workspace-wide rename edits
  server.go                     JSON-RPC method dispatch, debouncing, cancellation
  server_test.go                end-to-end JSON-RPC stdio/pipe integration tests

editors/
  vscode/                       VS Code (& Cursor/VSCodium) extension
    package.json                contributes languages, grammars, config, activationEvents
    language-configuration.json 4-space indent, `;` comments, brackets, auto-indent rules
    syntaxes/
      sero.tmLanguage.json      TextMate grammar for `.sr` (and shared rules for `.xdn`)
      xdn.tmLanguage.json       TextMate grammar for `.xdn` data files (`pkg.xdn`, `pkg.lock.xdn`)
    src/
      extension.ts              client activation, language client wiring
      binary.ts                 `sero` discovery + prompted GitHub Releases SHA-256 downloader
    tsconfig.json
    README.md
  neovim/README.md              `nvim-lspconfig` / `vim.lsp.config` + semantic tokens setup
  zed/README.md                 Zed LSP configuration snippet
  helix/languages.toml          Helix `languages.toml` snippet for `.sr` and `.xdn`
  emacs/README.md               `eglot` / `lsp-mode` setup snippet
```

**CLI subcommand (`main.go`):**
- `sero lsp` runs the LSP server over `stdin`/`stdout` (default `--stdio`, the standard flag passed by `vscode-languageclient` and editor LSP clients).
- Optional `--log <path>` (or `SERO_LSP_LOG=<path>`) writes debug logs to a file without ever polluting `stdout` (which is strictly reserved for JSON-RPC frames).

---

### 2. Minimal, Non-Breaking Compiler Instrumentation

To avoid duplicating type inference, generic unification, dot-selector resolution, or module loading inside `lsp/`, we add small, strictly opt-in hooks to existing packages while keeping `sero run`, `sero test`, and the REPL 100% behavior- and performance-identical:

#### A. Exact Source Spans & File Paths (`tokens/`, `lexer/`, `parser/`)
- Extend `tokens.Token` with `EndLine int` and `EndCol int` (1-based exclusive end column, 0 when unset).
- Populate `EndLine`, `EndCol`, and `FilePath` in `lexer` (`NewLexerWithFile(input, filePath, startLine)` and `parser.NewParserWithFile(input, filePath)`).
  - Crucial for tokens whose decoded `Literal` differs from raw source length: digit-grouped numbers (`1,000`), escaped/multi-line strings (`"hello\nworld"`), and merged multi-line `;;` `DOC_COMMENT` blocks.
- Keep `NewLexer(input)` and `NewParser(input)` signatures unchanged (default `FilePath: ""`).
- Add a token-stream capture helper (`lexer.Tokenize(input, filePath) ([]*tokens.Token, []*LexerError)`) that also optionally records ordinary `;` comments and shebangs (`COMMENT` / `SHEBANG` trivia when requested) so semantic tokens can classify every lexical span cleanly.

#### B. Pure Capability Sandbox for Phase 1 Macro Expansion (`evaluator/`)
When analyzing user code in the LSP, we **never execute Phase 3 (`evalRuntime`) on user files or workspace-imported user modules**. Instead:
1. **`core/*` standard library modules:** Loaded from disk (if inside the Sero repo / `SERO_CORE_DIR`) or `core.FS` via a dedicated isolated LSP module loader (never mutating the global `moduleRegistery`). All `core/*` modules are pure definitions with no top-level side effects.
2. **User files & imported workspace modules:**
   - **Declarations-only + pure literal constants macro environment:** Walk top-level forms and register `defmacro` definitions, helper `defn` definitions (registering a `defn` binds an `*ast.Fn` closure without executing its body), type/enum/struct/protocol declarations, and trivially pure literal/constant top-level `def`s (Int/Float/Str/Bool/Nil/Keyword, quoted forms, and literal Vec/Struct/List containers with no function calls) so macros referencing module constants work — skip evaluating non-literal `def` initializers and bare side-effecting expressions completely (Phase 2 exports non-literal `def` types via `*ast.StaticValue`).
   - **Capability-blocked native builtins:** In the LSP's macro-expansion runtime environment (`evaluator/sandbox.go`), pure native preloaders (`core`, `core/json`, `core/parser`, `core/io.__io_concat_bytes`, `core/crypto` hashing) remain enabled so macros like `core/json/__derive_ToJson` work seamlessly, while every side-effecting native preloader (`core/fs`, `core/os`, `core/cmd`, `core/net`, `core/http`, `core/tls`, `core/time`, `core/conc`, `core/io` stdio writers) runs to register identical static signatures and then replaces its `*ast.BuiltIn`s with stubs returning `EvalError("I/O builtin <name> is disabled during LSP macro expansion")` if invoked during Phase 1!
   - **Timeout & panic guard:** Wrap each macro invocation in `defer recover()` + `evaluator.NewTaskCtxWithTimeout` (250ms per macro expansion, max depth `1000`) so an incomplete or infinite-loop macro while editing turns into a clean diagnostic on the macro call site instead of hanging or crashing `sero lsp`.
3. **Macro origin tracking:** Macros return AST nodes where user-supplied arguments retain their original `Token` (`FilePath`, `Line`, `Col`, `EndLine`, `EndCol`) while synthetic nodes produced inside quasiquote templates point inside the macro definition or have synthetic tokens. Core threading macros (`->` / `->>` in [`core/macros.sr`](../../core/macros.sr)) preserve original `step`, `.`, `fn`, and `:keyword` AST nodes/tokens rather than reconstructing them with synthetic symbols. Comparing `tok.FilePath == activeFile` cleanly distinguishes user-written references (hoverable, renameable) from macro-generated nodes (ignored by rename edits, still typechecked).

#### C. Opt-In Error Recovery & `Observer` Hook (`typechecker/`)
Add two zero-cost-when-nil fields to `typechecker.Checker`:
```go
type Checker struct {
    // ... existing fields ...
    CollectErrors bool          // when true, recover across statements/forms instead of aborting on first TypeError
    Errors        []*TypeError  // populated when CollectErrors == true
    Observer      CheckObserver // optional LSP semantic recorder (nil in CLI/REPL/tests)
}
```
- **When `CollectErrors == false` and `Observer == nil` (all existing callers):** Exact same control flow, exact same single `*TypeError` return, exact same error strings — zero breaking changes to any existing test.
- **When `CollectErrors == true`:**
  - `checkDo` continues checking subsequent top-level and block forms after recording a `*TypeError` (and clears dangling `pendingDoc` on recovery so one bad form doesn't cascade spurious doc errors).
  - `defn` / `impl` / `let` bodies record their error and still bind the declared `anno` signature (or a placeholder error type `ErrorType` sentinel that unifies silently without cascading secondary type errors!).
  - Incomplete edit-time syntax during completion (`val.`, `Type.`, `mod/`, `(:`, `{:`, bare `.` / `:` inside `->`) is handled via transient dummy-identifier splicing (`__sero_complete__` + delimiter balancing) in `lsp/features/completion.go` on a temporary copy — keeping `lexer` and `parser` untouched while giving full macro-expanded, type-driven completion!
- **`CheckObserver` callbacks** record into the LSP's `FileIndex`:
  - `OnDef(sym *ast.Symbol, info DefInfo)` — records every binding (`def`, `defn`, `anno`, `let`, `fn` params, `match` pattern bindings, `struct`, `struct` `:field`, `enum`, `enum` variant, `type`, `alias`, `protocol`, protocol method, `impl` method, `defmacro`, `import` alias) with its canonical `SymbolID`, `Kind`, resolved `TypeAsserter`, `Doc`, and source span.
  - `OnRef(tok *tokens.Token, target SymbolID, resolvedType ast.TypeAsserter)` — records every resolved identifier, type name, enum variant, protocol, module alias, dot-selector member (`val.fn`, `Type.fn`, `Proto.fn`), and struct `:keyword` field access/update/destructuring pattern.
  - `OnExprType(node ast.Node, typ ast.TypeAsserter)` — records inferred types for expressions (hover on literals, calls, `if`, `match`, pipelines).
  - `OnCall(callForm *ast.List, calleeName string, fnType *ast.FnType, doc string, activeArgs []ast.Node)` — powers signature help.
  - `OnScope(span Span, env *TypeEnv)` — captures lexical scope visibility at block boundaries so completion at any cursor position knows every in-scope binding, type, protocol, macro, and imported module.

---

### 3. Workspace Model, Directory Modules & `core/` Cache

#### Directory-Based Module Analysis
In Sero, every `.sr` file in a directory (excluding `*_test.sr`) belongs to the **same module** and shares one lexical environment ([`evaluator/module.go`](../../evaluator/module.go#L85-L100)):
- **In-memory VFS overlay:** Open editor documents (`didOpen` / `didChange`) override on-disk bytes. Closed files fall back to disk.
- **Module-unit checking:** Analyzing any `.sr` file loads all sibling `.sr` files in its directory in deterministic sorted order (mirroring `evaluator.LoadModule`), using unsaved overlay contents for any open sibling!
  - `*_test.sr` files are analyzed individually against their directory's non-test module context (matching `testrunner/`), including `dev_deps` from the root `pkg.xdn`.
  - Standalone scripts (no `pkg.xdn`, or outside module dirs) are analyzed as single files with `core` prelude + `ScriptDir` relative resolution.
- **Per-workspace isolated module cache & invalidation:**
  - The LSP maintains its own per-workspace dependency graph (`ModuleKey -> *AnalyzedModule`) rather than using the process-global `moduleRegistery`.
  - On `didChange` (debounced ~150ms): re-analyze the edited directory module and any **currently open** files/modules that transitively import it, publishing fresh diagnostics immediately.
  - On `didSave` / `workspace/didChangeWatchedFiles` (`*.sr`, `pkg.xdn`, `pkg.lock.xdn`): invalidate affected cached modules and ALSO re-analyze closed workspace dependent modules so workspace-wide breakage appears immediately in the Problems panel (and reload the `pkgmgr` dependency graph if `pkg.xdn` / `pkg.lock.xdn` changed).
- **Workspace-wide index (for Find References & Rename):**
  - Lazily scans all `.sr` files under the workspace root (skipping `.git`, `node_modules`, hidden dirs) on first workspace-level query (or asynchronously after `initialized`), keeping a map of `SymbolID -> []Location`.

#### Embedded `core/` Read-Only Materialization
When a user triggers Go-to-Definition on a `core` or `core/*` symbol:
1. If a local on-disk `core/` exists (`SERO_CORE_DIR` or walking up for `core/embed.go`, e.g., when developing inside the Sero compiler repo itself), return `file://` URIs pointing directly to those workspace files.
2. Otherwise (standalone `sero` binary used in an external project), lazily extract `core.FS` into `<pkgmgr.CacheRoot()>/core/<sha256-prefix>/` with read-only permissions (`0444` files / `0555` dirs), keyed by a SHA-256 digest of the embedded `core.FS` contents so upgrades automatically refresh cleanly.
3. Return standard `file://` URIs into that cache directory — works uniformly in VS Code, Neovim, Zed, Helix, and Emacs without custom virtual URI schemes.
4. Both `core/` cache files and `pkgmgr.CacheRoot()` git dependency files are marked **read-only** in the workspace index so `prepareRename` / `rename` refuses to edit stdlib or third-party dependencies.

#### `.xdn` Manifest & Lockfile Diagnostics (`workspace/xdn.go`)
When a file ends in `.xdn`:
- Base filenames `pkg.xdn` → run `pkgmgr.ParseManifest(content, filePath)` + cross-check relative `:path` / `main` targets exist on disk (warning if missing).
- Base filenames `pkg.lock.xdn` → run `pkgmgr.ParseLockfile(content, filePath)`.
- Any other `*.xdn` file → run `parser.NewParserWithFile(content, filePath)` for pure XDN syntax/indentation diagnostics.
- Emit semantic tokens for `.xdn` files (section headers like `package`/`main`/`deps`/`dev_deps`/`replace`, keywords, strings, numbers, comments).

---

### 4. Syntax Highlighting Strategy (TextMate + LSP Semantic Tokens)

#### Layer 1: TextMate Grammars (`editors/vscode/syntaxes/`)
Fast, zero-latency regex highlighting before the LSP starts (and usable in GitHub, Shiki, Sublime, JetBrains):
- **`sero.tmLanguage.json` (`source.sero`, `.sr`):**
  - **Shebang:** `^#!.*$` on line 1 (`comment.line.number-sign.shebang.sero`).
  - **Doc comments vs line comments:**
    - Line-leading exact `;;` (not `;;;`+): `comment.line.documentation.sero` (with inner backtick inline code spans highlighted).
    - Ordinary `;` and `;;;`+ and trailing `;;`: `comment.line.semicolon.sero`.
  - **Strings:** `"..."` (multi-line supported) with `constant.character.escape.sero` for valid escapes (`\\[ntr"\\]`) and `invalid.illegal.escape.sero` for invalid escapes (`\\.`).
  - **Numbers:** Floats (`-?\d[\d,]*\.\d[\d,]*(?:[eE][+-]?\d[\d,]*)?`, `-?\d[\d,]*[eE][+-]?\d[\d,]*)`) and integers (`-?\d[\d,]*`) as `constant.numeric.float.sero` / `constant.numeric.integer.sero`, carefully excluding `3.abs` / `3.+` (dot only starts fraction when followed by a digit, matching [`lexer.readNumber`](../../lexer/lexer.go#L375)).
  - **Constants:** `true`, `false` (`constant.language.boolean.sero`), `Nil` (`constant.language.nil.sero`).
  - **Keywords (struct keys):** `:[^\s,()\[\]{}"'`~.:;]+` (`constant.other.keyword.sero`).
  - **Special forms:** Synced with [`ast.SpecialForms`](../../ast/special_forms.go#L8) + contextual `where`:
    - Control flow: `if`, `match`, `do` (`keyword.control.sero`).
    - Declarations: `def`, `let`, `defn`, `fn`, `defmacro`, `anno`, `struct`, `enum`, `type`, `alias`, `protocol`, `impl`, `import`, `where` (`keyword.declaration.sero`).
    - Language operators/forms: `quote`, `unwrap`, `list`, `doc` (`keyword.other.sero`).
    - Core prelude macros: `cond`, `and`, `or`, `->`, `->>`, `derive`, `format`, `try` (`support.function.macro.sero`).
  - **Quote / quasiquote / spread / punctuation:** `'`, `` ` ``, `~..`, `~`, `..`, leading `,` continuation (`keyword.operator.*.sero`), delimiters `()[]{}`.
  - **Module-qualified names:** `([a-z][^\s,()\[\]{}"'`~.:;/]*)(/)([^\s,()\[\]{}"'`~.:;]+)` (`entity.name.namespace.sero` + separator + type/function).
  - **Dot selectors:** `(\.)([^\s,()\[\]{}"'`~.:;]+)` (`punctuation.accessor.sero` + `entity.name.function.method.sero`).
  - **Capitalized types / protocols / variants:** `\b[A-Z][^\s,()\[\]{}"'`~.:;/]*` (`entity.name.type.sero`, with built-in primitives `Int|Float|Str|Bytes|Bool|Nil|Symbol|Keyword|Expr|List|Vec|Map|Struct|Union|Fn` as `support.type.builtin.sero`).
  - **Tabs outside strings:** `\t+` flagged as `invalid.illegal.tab.sero` (visual cue matching Sero's 4-space rule!).
- **`xdn.tmLanguage.json` (`source.xdn`, `.xdn`):**
  - Reuses the exact Sero literal/comment/keyword/delimiter rules without `.sr` declaration keywords, highlighting `pkg.xdn` / `pkg.lock.xdn` section keys (`package`, `main`, `deps`, `dev_deps`, `replace`, `lock_version`, `packages`, `pkg`) as `keyword.other.xdn`.
- **Sync test (`lsp/grammar_sync_test.go`):** A Go unit test parses `editors/vscode/syntaxes/sero.tmLanguage.json` and verifies every entry in `ast.SpecialForms` and `evaluator.CorePreludeNames` is covered — preventing grammar drift as Sero evolves.

#### Layer 2: LSP Semantic Tokens (`lsp/features/semantic_tokens.go`)
Powered directly by `lexer` + `CheckObserver` index so every LSP editor accurately distinguishes constructs regex grammars cannot tell apart:

| Construct | LSP Token Type | Modifiers |
|---|---|---|
| `ast.SpecialForms`, `where` | `keyword` | — |
| `defmacro` name & macro calls (`cond`, `->`, user macros) | `macro` | `declaration` / `defaultLibrary` |
| `struct`, `type`, `alias`, built-in types | `type` / `struct` | `declaration`, `defaultLibrary` |
| `enum` type | `enum` | `declaration`, `defaultLibrary` |
| `enum` variant (`Some`, `None`, `Ok`, `Error`, `Circle`) | `enumMember` | `declaration`, `readonly` |
| `protocol` | `interface` | `declaration`, `defaultLibrary` |
| Lowercase type variables in `anno` / `protocol` / `impl` (`a`, `k`, `v`) | `typeParameter` | — |
| `defn`, `fn`, builtins | `function` | `declaration`, `defaultLibrary` |
| Dot-selector methods (`xs.map`, `Map.empty`, `x.=`) | `method` | `static` (for associated `Type.fn`) |
| `defn`/`fn` parameters | `parameter` | `declaration` |
| `def`, `let`, `match` bindings | `variable` | `declaration`, `readonly` |
| Module aliases (`io/...`, `import core/fs`) | `namespace` | — |
| Struct `:keyword` fields | `property` | — |
| `;;` doc comments vs `;` comments | `comment` | `documentation` (for `;;`) |
| Strings, ints/floats, operators | `string`, `number`, `operator` | — |

---

### 5. Detailed LSP Capability Specifications

1. **Diagnostics (`textDocument/publishDiagnostics`):**
   - Merges `LexerError`, `ParserError`, sandboxed Phase 1 macro-expand `EvalError`, and Phase 2 multi-error `TypeError`s (or `pkgmgr` XDN errors for `.xdn`).
   - Accurate UTF-16 ranges from `(Line, Col) .. (EndLine, EndCol)`.
   - Recomputed on `didOpen`, debounced `didChange` (~150ms), `didSave`, and dependency file edits.
2. **Hover (`textDocument/hover`):**
   - Renders clean Markdown fenced blocks (` ```sero ... ``` `) with:
     - Full static signature (including `where` constraints for generic functions/protocols, e.g., `anno sort [(Vec a)] (Vec a) where (Ord a)`).
     - Struct definition preview (fields & types) or Enum variant list on type hover.
     - Struct field type + `FieldType.Doc` on `:keyword` hover.
     - Attached `;;` Markdown doc comment (from AST/Module `Doc` fields, plus docstrings for built-in methods and prelude items).
     - Inferred static type when hovering any local variable or expression.
3. **Go-to-Definition (`textDocument/definition`):**
   - Local variables/parameters/`match` bindings → binding site token.
   - Top-level `defn`/`def`/`struct`/`enum`/`type`/`alias`/`protocol`/`defmacro` → definition site (and from `anno` ↔ `defn`, or sibling file in directory module).
   - Module alias (`os` in `os/args`) or `import core/os` path → target module entry file.
   - Qualified member (`os/args`, `User.new`, `u.greet`, `Eq.=`) → exact `defn`/`protocol`/`impl` target (jumping into workspace file, cached git dep, or materialized read-only `core/` file).
   - Struct `:keyword` field (`(:name u)`, `{:name ...}`) → `:name` field definition in `struct User`.
4. **Auto-Completion (`textDocument/completion`):**
   - Trigger characters: `.`, `/`, `:`.
   - **After `.` (`val.` / `Type.` / `Proto.`):** Strictly receiver inherent methods (`impl Type`), built-in methods (`ast/*_methods.go`), in-scope protocol methods satisfied by the receiver type, or associated functions (`Type.fn`) when target is a type/protocol (preserving Sero's strict separation between `.` methods and `:` struct fields). Includes signature detail + `;;` / built-in documentation.
   - **After `/` (`mod/`):** All exported values, types, enums, variants, protocols, and macros of imported module `mod`.
   - **After `:` (inside `{...}`, `-> user`, `get_in`/`assoc_in`/`update`/`update_in`, or struct destructuring):** Known `:keyword` fields of the expected/receiver struct type with field types & field docs.
   - **Inside `import ...`:** Available `core/*` stdlib modules, local workspace directories, and `pkg.xdn` dependency aliases.
   - **General expression position:** Lexical scope bindings, module definitions, prelude types/macros, and special forms (ranked by locality: locals > module > prelude > keywords).
5. **Document Symbols (`textDocument/documentSymbol`):**
   - Hierarchical `DocumentSymbol` tree:
     - `struct` (children: `:field` symbols)
     - `enum` (children: variant constructors)
     - `protocol` (children: method `anno`s)
     - `impl Type` / `impl Protocol Type` (children: `defn` methods)
     - `defn`, `def`, `type`, `alias`, `defmacro`
6. **Signature Help (`textDocument/signatureHelp`):**
   - Trigger characters: ` ` (space), `(`, `[`.
   - Walks up from cursor to the enclosing call list (both indented lists and inline `(...)`), resolves callee `FnType` (including dot-method calls like `(xs.map ...)` where arg 0 is already bound to `xs`!), computes active parameter index (supporting trailing variadic `..xs`), and displays parameter types + `;;` docs.
7. **Find References (`textDocument/references`):**
   - Uses `SymbolID` (scoped by lexical frame for locals, canonical `ModuleKey + Name` for module bindings, `MethodHost + MethodName` for methods, `StructType + :field` for struct fields).
   - Returns all references across the lexical scope (for locals) or the entire workspace index (for module/type/method/field symbols), excluding macro-synthetic tokens.
8. **Workspace Rename (`textDocument/prepareRename` + `textDocument/rename`):**
   - `prepareRename` validates the target is renameable (rejects keywords, literals, builtins, `core/*` stdlib, and read-only git dependencies in `pkgmgr.CacheRoot()`).
   - Validates the new name with [`lexer.IsValidSymbol`](../../lexer/lexer.go#L564) (or `IsValidKeywordName` for `:field`) and enforces Sero's Elm-style capitalization rule (Capitalized for types/protocols/enum variants; lowercase for values/functions/type vars).
   - Atomically renames all occurrences across workspace files, including:
     - Both `anno foo` and `defn foo` together.
     - Both `import mod [foo]` and `mod/foo` call sites (editing only the member suffix after `/`).
     - User-defined `protocol` methods together with ALL `impl Proto Type` definitions and call sites (canonical `proto:<ModKey>:<Proto>.<Method>` `SymbolID`; rejects read-only/built-in protocols).
     - Struct `:field` definitions, struct literals `{:field ...}`, field get/set `(:field u)` / `(:field u val)`, destructuring `{:field x}`, and `get_in`/`assoc_in`/`update`/`update_in` key paths.
9. **Document Highlight (`textDocument/documentHighlight`):** Highlights all same-file occurrences of the symbol under cursor (`HighlightWrite` for declarations/updates, `HighlightRead` for reads).
10. **Inlay Hints (`textDocument/inlayHint`):** Displays inferred `: Type` hints on `def`/`let` bindings (skipping obvious literal RHS like `42`, `"hi"`, `true`), anonymous `fn` parameters, and `match` pattern bindings (skipping `defn` parameters already covered by `anno`).

---

### 6. VS Code Extension & Multi-Editor Configuration

#### VS Code Extension (`editors/vscode/`)
- **Language contributions (`package.json`):**
  - Language `sero` (`.sr`, firstLine `^#!.*\bsero\b`), grammar `syntaxes/sero.tmLanguage.json`, `language-configuration.json`.
  - Language `xdn` (`.xdn`), grammar `syntaxes/xdn.tmLanguage.json`, `language-configuration.json`.
  - Default editor settings scoped to `[sero]` and `[xdn]`: `editor.tabSize: 4`, `editor.insertSpaces: true`, `editor.detectIndentation: false`.
- **Language configuration (`language-configuration.json`):**
  - Line comment `;`, brackets `()`, `[]`, `{}`, auto-closing pairs (without auto-closing single quote `'` since `'sym` is Lisp quote!).
  - Indentation rules: auto-indent 4 spaces after block-opening lines (`defn`, `fn`, `defmacro`, `if`, `cond`, `match`, `let`, `do`, `struct`, `enum`, `protocol`, `impl`, `->`, `->>`, `try`, `scope`, `select`, `where`).
- **Binary discovery & GitHub Releases auto-downloader (`src/binary.ts`):**
  - Resolution order:
    1. Explicit `sero.server.path` setting (if non-empty).
    2. `sero` found on `PATH`.
    3. Workspace-local `./sero` (handy when developing Sero itself).
    4. Previously downloaded binary inside VS Code `context.globalStorageUri` (`<globalStorage>/bin/sero`).
    5. **Prompted download:** Show a notification *"Sero binary not found. Download latest release from GitHub (`sero-lang/sero`)?"* with buttons **Download**, **Configure Path**, and **Dismiss**.
  - Downloader details:
    - Configurable repository via `sero.release.repo` (default `"sero-lang/sero"`).
    - Queries GitHub Releases API `GET /repos/<repo>/releases` (NOT `/releases/latest`, because `.goreleaser.yaml` publishes alpha tags as prereleases which `/releases/latest` omits!) and selects the newest non-draft release containing an asset for the current platform (`linux`/`darwin`, `amd64`/`arm64`).
    - Downloads both `sero_<ver>_<os>_<arch>.tar.gz` and `checksums.txt`, verifies SHA-256 checksum before extracting, marks `0755`, and stores version metadata.
    - On unsupported platforms (e.g. Windows while `.goreleaser.yaml` targets `linux`/`darwin`), shows a clear message pointing to `go install` / build-from-source instructions.
  - Exposes VS Code settings:
    - `sero.server.path` (`string`, default `""`)
    - `sero.server.extraArgs` (`string[]`, default `[]`)
    - `sero.release.repo` (`string`, default `"sero-lang/sero"`)
    - `sero.release.includePrerelease` (`boolean`, default `true` during alpha)
    - `sero.trace.server` (`"off" | "messages" | "verbose"`)

#### Other Major Editors (`editors/`)
Because `sero lsp` provides diagnostics, hover, completion, go-to-def, references, rename, and **semantic tokens** over standard LSP 3.17 stdio, other editors require only minimal config files:
- **`editors/neovim/README.md`:** Neovim 0.11+ `vim.lsp.config('sero', { cmd = { 'sero', 'lsp' }, filetypes = { 'sero', 'xdn' }, root_markers = { 'pkg.xdn', '.git' } })` + `vim.filetype.add` for `.sr`/`.xdn` + 4-space `ftplugin` settings.
- **`editors/helix/languages.toml`:** `[[language]]` entries for `sero` (`.sr`) and `xdn` (`.xdn`) wired to `sero lsp` with `indent = { tab-width = 4, unit = "    " }` and `;` comment token.
- **`editors/zed/README.md`:** Zed `settings.json` LSP configuration pointing at `sero lsp` + file associations & 4-space tab config.
- **`editors/emacs/README.md`:** `eglot` (`eglot-server-programs`) & `lsp-mode` registration for `.sr`/`.xdn` with 4-space indentation.

---

## Implementation Stages

Each stage is independently testable and shippable, keeping diffs small and verifiable via `go test ./...` and `go run main.go test`.

### Stage 1 — Source Spans, TextMate Grammars & Editor Configs
- Add `EndLine`/`EndCol` + `NewLexerWithFile` / `NewParserWithFile` / `lexer.Tokenize` (keeping all existing APIs and tests untouched).
- Author `editors/vscode/syntaxes/sero.tmLanguage.json`, `editors/vscode/syntaxes/xdn.tmLanguage.json`, and `editors/vscode/language-configuration.json`.
- Add Go test verifying `sero.tmLanguage.json` covers every form in `ast.SpecialForms` and `evaluator.CorePreludeNames`.
- Add `editors/neovim/`, `editors/helix/`, `editors/zed/`, and `editors/emacs/` setup configs.

### Stage 2 — LSP Transport, Pure Sandbox Analyzer & Diagnostics
- Implement `lsp/protocol/` (stdlib JSON-RPC 2.0 `Content-Length` framing, LSP 3.17 types, UTF-16 position conversion) and wire `sero lsp` in `main.go`.
- Implement `lsp/workspace/sandbox.go` (pure capability sandbox for Phase 1 macro expansion: declarations-only macro env, I/O native stubbing, timeout + panic recovery) and `lsp/workspace/core_cache.go` (read-only materialization of embedded `core.FS` into `pkgmgr.CacheRoot()/core/<hash>/`).
- Add opt-in `CollectErrors` recovery to `typechecker.Checker` (`checkDo`, `defn`, `impl`, `let`, incomplete dot/module forms) without altering default CLI behavior.
- Implement `lsp/workspace/analyzer.go`, `lsp/workspace/xdn.go`, and `lsp/features/diagnostics.go` (full `.sr` directory-module diagnostics with unsaved buffer overlays + `pkg.xdn`/`pkg.lock.xdn` schema diagnostics).
- End-to-end JSON-RPC pipe tests in `lsp/`.

### Stage 3 — `CheckObserver` Semantic Index, Semantic Tokens, Hover & Document Symbols
- Add optional `CheckObserver` interface to `typechecker/` recording defs, refs, expression types, calls, and scope snapshots.
- Implement `lsp/workspace/index.go` (`FileIndex`, `SymbolID` canonicalization, macro-origin filtering).
- Implement:
  - `lsp/features/semantic_tokens.go` (full lexical + semantic highlighting for `.sr` and `.xdn`).
  - `lsp/features/hover.go` (inferred types, `anno` signatures, `where` clauses, struct/enum previews, `;;` Markdown docs).
  - `lsp/features/symbols.go` (hierarchical outline).

### Stage 4 — Go-to-Definition, Auto-Completion & Signature Help
- Implement `lsp/features/definition.go` (locals, `anno`/`defn`, sibling module files, workspace imports, git deps, read-only `core/` cache, struct `:keyword` fields).
- Implement `lsp/features/completion.go` (locals/scope, `.` receiver & associated methods, `mod/` members, `:keyword` struct fields, `import` paths — including resilience on incomplete expressions like `user.` and `mod/`).
- Implement `lsp/features/signature_help.go` (indented & inline calls, dot-method receiver offset, variadic `..xs` active param).

### Stage 5 — Workspace Indexing, Find References & Workspace-Wide Rename
- Add workspace `.sr` scanner & cross-file reference index in `lsp/workspace/index.go`.
- Implement `lsp/features/references.go` (lexical locals + cross-module defs, methods, `:keyword` fields).
- Implement `lsp/features/rename.go` (`prepareRename` read-only guards + capitalization/symbol validation + coordinated edits across `anno`/`defn`, `import [sym]`, `mod/sym`, and struct `:keyword` fields).

### Stage 6 — VS Code Extension Packaging, Binary Auto-Downloader & Docs
- Implement `editors/vscode/src/extension.ts` (`vscode-languageclient`) and `editors/vscode/src/binary.ts` (lookup + prompted GitHub Releases downloader with SHA-256 verification and alpha prerelease support).
- Build & typecheck `editors/vscode` (`npm run compile`), test VSIX packaging, and verify against live `sero lsp`.
- Update `docs/getting-started.md`, `readme.md`, and `docs/design/decisions.md` with editor setup instructions and `sero lsp` CLI reference.

---

## Verification Plan

- **Go unit & integration tests (`go test ./...`):**
  - Existing `lexer`, `parser`, `typechecker`, `evaluator`, `pkgmgr`, `repl`, `runner`, `testrunner` suites remain 100% green with zero error-string regressions.
  - `lsp/protocol`: framing, partial reads, UTF-16 ↔ byte-column conversion with multi-byte Unicode strings/emojis, request cancellation.
  - `lsp/workspace`: pure macro sandbox blocks `fs`/`os`/`cmd`/`net`/`http`/`io` calls during macro expansion while still expanding `cond`, `->`, `derive`, `core/cmd/$`, `core/conc/scope`, and user pure macros; timeout catches infinite-loop macros; multi-file directory modules reflect unsaved overlays; embedded `core/` materializes read-only.
  - `lsp/features`: end-to-end JSON-RPC tests for every LSP capability (diagnostics including multi-error & `pkg.xdn`, semantic tokens, hover with `;;` docs, go-to-def including `core/`, completion on `.` / `/` / `:` / `import`, document symbols, signature help, find references, rename across files + read-only rejection).
  - Grammar sync test verifying `editors/vscode/syntaxes/sero.tmLanguage.json` matches `ast.SpecialForms` and `evaluator.CorePreludeNames`.
- **Self-hosted tests (`go run main.go test`):** unchanged and green.
- **VS Code extension verification:** TypeScript compile (`tsc --noEmit`), unit tests for `binary.ts` (release selection with prereleases, SHA-256 mismatch rejection, lookup precedence), and manual smoke check launching `sero lsp`.
