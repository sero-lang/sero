# AI Agent Instructions

An interpreter (Go) for **Sero**, a statically typed Lisp where **indentation replaces parentheses**. Go module: `github.com/sero-lang/sero`. Source files use the `.sr` extension; pure AST data files (such as `pkg.xdn` / `pkg.lock.xdn`) use **XDN** (*Expressive Data Notation*, `.xdn`).

- Do not commit automatically. Leave commits to the user.
- Read `docs/design/decisions.md` (design decisions, rationale, TODOs) before you propose fundamental changes to the lexer, parser, macro expander, typechecker, or evaluator. `readme.md` indexes the language reference (`docs/lang/`), stdlib guides (`docs/std/`), and the single-page reference (`docs/cheatsheet.md` / `llms.txt`). Run `go test . -run TestDocExamples` to verify runnable Markdown code blocks.
- **Keep code and tests split into focused, topic-specific files** (one feature / AST node / test suite per file, soft cap ~500–600 lines) so humans and LLMs can read and edit them efficiently.
- Package architecture lives in each package's `doc.go` (`go doc ./<pkg>`). Read it before editing a package; update its file map when you add, remove, or split files.

## Commands
| Task | Command |
|---|---|
| REPL | `go run main.go` / `chore run` |
| Build | `go build -o sero main.go` / `chore build` |
| Tests | `go test ./...` / `chore test` |
| Self-hosted tests | `go run main.go test` / `chore test-sero` |
| Single test | `go test ./evaluator -run 'TestEval/quote'` |
| Format | `go fmt ./...` / `chore fmt` |
| Full check | `chore check` (`gofmt` + `go vet` + `go test` + `sero test`) |
| Package overview | `go doc ./typechecker` (any package) |

**Test baseline:** all packages (`ast`, `lexer`, `parser`, `pkgmgr`, `typechecker`, `evaluator`, `repl`, `runner`, `testrunner`) pass `go test ./...` and all `*_test.sr` suites pass `go run main.go test`.

**Module resolution:** Non-`core` imports search (1) the active script's symlink-resolved directory (`ProcessContext.ScriptDir`), (2) `evaluator.GetProjectRoot()` (walks up from cwd to `pkg.xdn`), and (3) `os.Getwd()`. `core/...` always loads from embedded `core.FS` (`core/embed.go`) at runtime so binaries and standalone `#!/usr/bin/env sero` scripts stay self-contained from any directory (while `go run`/`go test` auto-re-embed local `core/*.sr`, and `sero lsp` checks `core/embed.go` inside the Sero workspace for editable Go-to-Definition).

## Pipeline & layout
```
source → lexer → parser → (do ...) AST
       → Phase 1  evaluator.MacroExpand      expand macros into core forms
       → Phase 2  typechecker.Check          static types, no side effects
       → Phase 3  evaluator.evalRuntime      lean runtime, no per-call type checks
```
`evaluator.Eval` runs all three phases. `EvalExpanded` runs only Phase 3.

| Package | Role (details in `<pkg>/doc.go`) |
|---|---|
| `tokens/` | Token type constants and `Token{Type, Line, Col, Literal, FilePath}` |
| `lexer/` | Byte lexer: 4-space indents → `INDENT`, `,` continuation/grouping, `;` comments |
| `parser/` | Tokens → `ast.List` wrapped in `(do ...)`; indent levels become lists |
| `pkgmgr/` | XDN manifest (`pkg.xdn`) & lockfile (`pkg.lock.xdn`) parser/formatter, root/`core/` discovery, semver, MVS resolver, git fetcher/cache, SHA-256 offline verification, `sero pkg` CLI |
| `ast/` | AST nodes **and** runtime values **and** type asserters; `Environment`, `Module`, protocols, assignability |
| `typechecker/` | Phase 2 static checker: `TypeEnv`, unification, generics + `where`, protocols/coherence, selectors, `match` |
| `evaluator/` | Phase 1 macro expansion, Phase 3 runtime, builtins, modules, runtime protocol dispatch |
| `repl/` | Raw-terminal multi-line REPL + piped mode; staged top-level redefinition |
| `core/*.sr` | Lisp stdlib: `macros.sr` (`cond`, `->`, `->>`, `and`, `or`, `derive`, `format`, `try`), `print.sr` (`print`, `println`, `eprint`, `eprintln`, `dbg`), `types.sr` (re-export doc for prelude `Option`/`Result`), `empty.sr` / `vec.sr` / `list.sr` / `str.sr` / `struct.sr` (`Empty`, `empty?`, `get_in`, `assoc_in`, `update`, `update_in`), plus submodules (`core/io`, `core/os`, `core/fs`, `core/cmd`, `core/cli`, `core/conc`, `core/parser`, `core/testing`). `evaluator.LoadCorePrelude` auto-imports `CorePreludeNames` into the REPL, `sero run`, `sero test`, and non-`core` modules. |

## Core design constraints (do not violate)
- **Clean up parentheses `()` so code reads like Python or Ruby.**
  - Top-level expressions omit outer parentheses (`1.+ 2`, **not** `(1.+ 2)`).
  - **Every indent level (`0, 1, 2, ...`) is a list `(...)`.** For example, `quote\n    1` intentionally parses as `(quote (1))` and evaluates to `( 1 )`.
  - **Values evaluate to themselves.** A single value on an indented line (e.g., `u` in `defn id [u]\n    u`) parses as `(u)` and resolves to `u`.
- **The AST is the runtime value.** There is no separate object layer. `Eval` takes and returns `ast.Node`. New value kinds implement `ast.Node` (`TokenLiteral, String, GetToken, SetType, GetType`); new types implement `ast.TypeAsserter` (`AssertType, ConstructType, ZeroValue`) and are Nodes too, so they live in the env.
- **Keep the phase split.** Macros expand only in Phase 1. Type errors come from Phase 2 (`typechecker`), not from runtime checks in Phase 3. In the evaluator, `evalRuntime` handles forms and `Apply` handles function application.
- **Macros work on plain lists.** That is why OCaml-style enums were rejected. Prefer Elm-like `Union` / `alias` / parameterized `type`, and follow Elm for type design.
- **No OOP (no classes or inheritance).** Records are `struct`s with `:keyword` fields: `:name user` / `(:name user)` reads, `:name user "x"` / `(:name user "x")` writes (with prelude `get_in`, `assoc_in`, `update`, `update_in` for nested/transform updates). Methods and static methods attach via `impl Type` (`anno` + `defn`), and protocol methods / static protocol methods attach via `impl Protocol Type` (`defn`), invoked with dot selectors (`x.fn` → `(. x fn)` or `Type.fn` / `Proto.fn`). Under the hood all methods are first-class `Fn`s. Phase 2 lowers dot selectors and immutable `mod/fn` exports via single-pass copy-on-write into `*ast.ResolvedRef` and `*ast.PartialExpr` nodes (including statically typed `defmacro` bodies over `Expr` / `(List Expr) -> Expr`), so Phase 3 dispatches all calls uniformly in O(1) with zero runtime `.` dispatch. Fields and methods are separate namespaces.
- **Polymorphism = `protocol` + `impl` + Elm-style rank-1 erased generics** (`anno f [a] a` with optional `where (Proto a)`). Nominal `type`/`struct` never inherit impls from the wrapped type and never auto-unwrap (use `unwrap` or `match`).
- **Single-definition, fixed-arity `defn`** (trailing variadic `[..xs]` allowed). `Environment.Set` rejects any redefinition in the same frame; only the REPL's staged mode allows top-level redefinition.
- **Terminology & naming:** Standalone `defn`/`fn` = **function**; `impl Type` with receiver at arg 0 = **method**; `impl Type` without receiver = **static method**; `protocol`/`impl Proto Type` = **protocol method** (or **static protocol method** without receiver). Identifiers use `snake_case` for values/functions/methods; Capitalized types and protocols (enforced); lowercase type variables in `anno`; `?` suffix for predicates (e.g. `empty?`).
- **Core / stdlib minimalism & self-hosting:**
  - Define methods and protocol methods in `sero` itself (`core/*.sr`) whenever there is no runtime performance penalty (e.g. `Empty.empty?` in `core/vec.sr` is `(v.count).= 0`).
  - Always ask *"do we need it right now?"* before adding a method, function, or feature — removing it later is much harder than adding it later.
- Modules are directory based, resolved from the project root: `import core`, `import core alias`, `import core [cond ->]`. Top-level `def`, `defn`, `struct`, `type`, `alias`, `enum` (plus its variants), `protocol`, `defmacro` export automatically.

## Special forms
Dispatched by head symbol in **three places that must stay in sync** (enforced by `evaluator/special_forms_test.go` against `ast.SpecialForms`):
1. `evaluator/eval.go` `evalRuntime` (Phase 3)
2. `typechecker/checker.go` `Check` (Phase 2)
3. `evaluator/macro_expand.go` `macroExpandRec` (Phase 1: handled explicitly, or listed in `ast.MacroExpandPassThroughForms`)

Current forms: `struct type enum alias unwrap anno protocol impl import do doc quote ` def let . fn defn if list defmacro match` (`where` appears only inside `impl` / `anno` / `protocol`).

## Change recipes
**Add or change a special form**
1. Add the form name to `ast.SpecialForms` (`ast/special_forms.go`) and update all three switches above (or add it to `ast.MacroExpandPassThroughForms` if `macroExpandRec` should just expand its args). `go test ./evaluator -run TestSpecialFormSwitchesInSync` verifies sync.
2. Put the runtime code in a focused `evaluator/<feature>.go` and the checker code in `typechecker/<feature>.go`.
3. Tests: `evaluator/eval_<feature>_test.go` and `typechecker/<feature>_test.go`.
4. Document it in the relevant `docs/lang/*.md` chapter (and `docs/cheatsheet.md` / `readme.md` if needed).

**Add a builtin function**
1. `evaluator/builtin.go` `LoadBuiltins`: `env.Set(name, &ast.BuiltIn{EvalFn or EnvEvalFn, Type: &ast.FnType{...}})`. The typechecker picks the signature up automatically via `typechecker.FromEnv`.
2. If standalone typechecker tests use it, also register it in `newTestTypeEnv` (`typechecker/checker_test.go`).
3. Add it to `docs/std/builtins.md` (and `docs/cheatsheet.md`).

**Add a built-in type**
1. Define the `TypeAsserter` in `ast/` (own file), add a singleton in `ast/helpers.go`, and register the name in `ast.NewEnvironment`.
2. Teach `ast/type_assign.go` (`IsAssignableTo`, `MatchesValue`) and `ast/type_key.go` (`TypeName`, `TypeKey`, runtime dispatch tags) about it.
3. If it takes parameters (`(Foo a)`): parse it in `typechecker/type_expr.go` `evalTypeExprRec`, walk it in `ast/generics.go` (`SubstituteType`, `CollectTypeVarsInto`), and unify it in `typechecker/unify.go`.

**Add a built-in protocol impl** (pattern used by `Eq`): signatures and impl rules in `ast/eq.go`, Go handlers in `evaluator/eq.go`, registration in `LoadBuiltins`.

**Add built-in methods / static methods** (pattern used by `Vec`): signatures in `ast/vec_methods.go`, Go handlers in `evaluator/vec.go`, registration via `RegisterBuiltinMethods` in `LoadBuiltins` and `typechecker.NewTypeEnv()`.

## Testing conventions
- `testify/assert` / `require`. Programs are Go raw strings parsed with `parser.NewParser(code)` + `p.Parse()`; assert `p.Errors` is empty, then `evaluator.Eval(p.Program, env, nil)` and compare `evaluated.String()`.
- Evaluator env: `ast.NewEnvironment()` + `mustLoadBuiltins(t, env)` (includes prelude `Option`/`Result` and `Nil`), or `setupTestEnv(t)` when `core` exports (`cond`, `Empty`) are needed (`evaluator/test_helpers_test.go`).
- Typechecker tests: `checkCode(t, code)` / `newTestTypeEnv()` (`typechecker/checker_test.go`).
- One test file per feature (`eval_<feature>_test.go`, `<feature>_test.go`). Lists print as `( a b c )`.
- Inside raw-string fixtures use 4 spaces per indent level (tabs are rejected by the lexer).

## Gotchas
- Tests compare **exact error strings**, e.g. `"TypeError: 7:4: ..."`. Formats: `TypeError` (`typechecker/env.go`) `TypeError: L:C: msg\n`, `EvalError` (`evaluator/eval.go`) `Eval: L:C: msg\n`, `ParserError.String()` `Parser error at L:C: msg literal\n`. Changing them means updating many tests.
- `match` **panics** (not an error) when no clause matches or with fewer than 2 arguments.
- Strict `Bool`: `if`, `and`, and `or` require strict `Bool` (there is no truthiness coercion; `Nil` is never falsy).
- `ast.ConnectCircularReferences()` (adds `List`/`Vec`/`Struct` to `Expr`) is `sync.Once`-guarded and called by `ast.NewEnvironment()`, `NewParser`, and `LoadBuiltins`.
- Loaded modules are cached in the package-level `moduleRegistery` map (`evaluator/module.go`), shared across tests.
