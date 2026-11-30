# AI Agent Instructions

An interpreter (Go) for a statically typed Lisp where **indentation replaces parentheses**. Go module: `github.com/sero-lang/lm`. Source files use the `.x` extension.

- Do not commit automatically. Leave commits to the user.
- Read `note.txt` (design decisions, rationale, TODOs) before you propose fundamental changes to the lexer, parser, evaluator, or type system. `readme.md` covers the currently implemented user-facing syntax.
- **Keep code and tests split into focused, topic-specific files** (e.g. one file per feature, AST node, or test suite like `eval_anno_test.go`, `eval_match_test.go`) rather than growing large monolithic files, so both humans and LLMs can read and edit files efficiently.

## Commands
| Task | Command |
|---|---|
| REPL | `go run main.go` / `make run` |
| Build | `make build` (outputs `./lisp-pic`) |
| Tests | `go test ./...` / `make test` |
| Single test | `go test ./evaluator -run 'TestEval/quote'` |
| Format | `make fmt` (`go fmt ./...`) |

**Test baseline:** All packages (`ast`, `lexer`, `parser`, `typechecker`, `evaluator`, `repl`) pass `go test ./...`.

**Working directory matters:** `evaluator.GetProjectRoot()` walks up from the cwd until it finds `main.go`, and the `.x` modules are loaded relative to that directory. If run outside the repo, `LoadBuiltins` and `LoadModule` fail, and `LoadModule` calls `log.Fatal` on a missing directory.

## Pipeline & layout
`source → lexer → tokens → parser → ast.List (do ...) → evaluator.Eval`

- `tokens/`: token type constants and the `Token` struct (`Type, Line, Col, Literal, FilePath`).
- `lexer/`: byte-based lexer (`NewLexer` / `NewLexerWithStartLine`).
  - **4 spaces (`lexer.IndentWidth = 4`) is one indent level**, and an indent may only grow by one level at a time. Tabs (`\t`) outside string literals are rejected. Inside delimiters `()[]{}`, leading spaces are whitespace. Outside delimiters, `,` is purely formatting/grouping:
    - A leading `,` (with any number of preceding spaces) swallows preceding whitespace/newlines and continues the innermost open list of the previous logical line without emitting `INDENT` or changing `indentLevel` (lenient indentation). A leading `,` with no prior token is a lexer error (`"Line continuation ',' has no previous line to continue."`).
    - Mid-line `,` is whitespace (trailing `,` does not continue onto the next line).
    - A `,` directly between two digits (`digit,digit`) is stripped as a number-grouping separator (`1,000` → `1000`, `[1,2,3]` → `[123]`).
  - Only `true`/`false`/`nil` literals get dedicated token types. All type names (`Int`, `Str`, `Bool`, `Nil`, `Symbol`, `Keyword`, `List`, `Vec`, `Map`, `Expr`, etc.) and every other bare word lex as `SYMBOL` and resolve uniformly from the environment.
  - **`;` starts a line comment** (outside string literals) that runs to the end of the line, closing delimiters included, so `(+ 1 2 ; add)` is an unclosed-paren error. The lexer drops comments (`skipComment`). Comment-only lines behave like blank lines and never emit `INDENT`. `;` also ends a symbol.
- `parser/`: wraps the whole program in `(do ...)`.
  - A token at column 1 starts a new top-level list (the parser inserts a phony empty `INDENT` token carrying that token's `Line:Col`). A deeper indent opens a nested list.
  - `( )` gives a classic list, `[ ]` a `Vector`, and `{ }` a `Struct` (keys must be keywords).
  - `'x` becomes `(' x)` and `` `(...) `` becomes ``(` (...))``. `~` is parsed as a plain symbol and `..` as `Spread`.
  - Errors are collected in `p.Errors` rather than returned.
- `ast/`: one file per node type. `ast.go` holds the type asserters (`IntType`, `StrType`, `BoolType`, `NilType`, `StructType`, `ListType`, `VecType`, `VecLiteralType`, `MapType`, `CustomType`, `TypeFn`, `Union`, `FnType`, `VariadicType`, `SymbolType`, `KeywordType`). `env.go` has `Environment` (pre-populated with built-in type singletons and a dedicated `annotations` map for `anno`) and `Module`. `helpers.go` has the shared singletons (`AIntType`, `AKeywordType`, `AListType`, `ExpType`, ...).
- `evaluator/eval.go`:
  - `Eval` handles special forms, dispatching on `first.TokenLiteral()`: `type typefn anno import do quote ' ` let defn if list defmacro match eval`.
  - `Apply` handles calls to `Symbol`, `Macro`, `Fn`, `BuiltIn` and `Struct`, plus type construction through `TypeAsserter`.
  - `EvalBuiltInType` turns type expressions into asserters.
- `evaluator/builtin.go`: `LoadBuiltins(env)` registers `append = car cdr cons concat str print println + exec`. The type of `exec` comes from `core/types/exec.x`.
- `repl/`: multi-line interactive raw-terminal REPL with cumulative `[N] ` line prompts (padded per multi-line block), 4-space auto-indent / smart `Tab` / `Shift+Tab` / `Backspace`, block-level history, staged top-level redefinition, and piped non-TTY mode with exact input line tracking. Loads `core` and `core/types` (`cond`, `$`, `Maybe`, `Result`, and exec types).
- `core/*.x`: the Lisp-side stdlib. `macros.x` defines `cond` and `$`, `types.x` defines `Maybe` and `Result`, and `types/exec.x` defines the exec types. `ast/syntax.x` is a scratch example and is never loaded.

## Core design constraints (do not violate)
- **Clean up parentheses `()` so code reads like Python or Ruby.**
  - Top-level expressions omit outer parentheses (`+ 1 2`, **not** `(+ 1 2)`).
  - **Every indent level (`0, 1, 2, ...`) is a list `(...)`.** For example, `quote\n    1` intentionally parses as `(quote (1))` and evaluates to `( 1 )`.
  - **Values evaluate to themselves.** A single value on an indented line (e.g., `u` in `defn id [u]\n    u`) parses as `(u)` and resolves to `u`.
- **The AST is the runtime value.** In the words of `evaluator/eval.go`: "Lisp AST is combination of List, Symbol, Values. End of it. Lisp is a different language! Do not try to make it look like other langauges."
  - There is no separate object layer (unlike *Writing an Interpreter in Go*). `Eval` takes and returns `ast.Node`.
  - New value kinds must implement `ast.Node` (`TokenLiteral, String, GetToken, SetType, GetType`).
  - New types must implement `ast.TypeAsserter` (`AssertType, ConstructType, ZeroValue`). Type asserters are also Nodes, so they can be stored in the env.
- `Eval` handles forms and `Apply` handles function application. Keep that split.
- **Macros work on plain lists.** That is the reason OCaml-style enums were rejected. Prefer Elm-like `Union` types and `typefn`, and follow Elm for type design.
- **No OOP.** Records are keyword-keyed structs/maps (`{:name Str}`), and calling a struct is a getter or setter: `user :name` reads, `user :name "x"` writes.
- Runtime binds variables to values and compile time binds variables to types. Values carry their type (`SetType`/`GetType`).
- Modules are directory based and resolved from the project root:
  - `import core/int` binds the module.
  - `import core/int alias` binds it under `alias`.
  - `import core/int [add sub]` binds the listed exports.
  - Top-level `let`, `type`, `typefn` and `defmacro` export automatically. Loaded modules are cached in `moduleRegistery`.
- Naming convention (from `note.txt`) is `snake_case`. Built-in types are capitalised (`Int Str Bool Nil Symbol Keyword List Vec Map Struct Expr Fn Union`).

## Language semantics enforced by the code
- **Every `defn` needs an `anno` declaration first.** `evalAnno` stores the function signature in `env`'s dedicated `annotations` map (without polluting `env.store` or `module.Exports`), and `evalDefn` pops it (`PopAnno`) and attaches it to the `Fn`:
  ```
  anno greet [Str] Str
  defn greet [name]
      concat "Hello " name
  ```
  `anno` also accepts a 2-arg form for named function types or indented `Fn` forms (`anno my_exec Exec`, `anno greet\n    Fn [Str] Str`). Variadic parameters are written `[..xs]` and their types `anno f [..Str] Str` / `(Fn [..Str] Str)`.
- **Multi-function dispatch on the first argument type.** `Environment.Set` stores `Fn`/`BuiltIn` values in `functionStore[name][firstArgType]`, and `GetFunc` dispatches on the first evaluated argument. Only functions may be redefined. Rebinding any other name returns a "redefinition" error, but most call sites ignore that return value.
- **Type construction:** `(MyInt 1)` or `(User {...})`. Struct fields that are missing get filled with `ZeroValue()`.
- **Truthiness:** only `false` and `nil` are falsy.
- **`match` panics** if no clause matches or if it gets fewer than two arguments. Patterns can be literals, `(Type binding)`, or vector/list destructuring.
- **Macros:** `defmacro name [args] body...`. When applied, the body is evaluated in an extended env and the result is evaluated again. Quasiquote is lowered to `list`/`append` calls by `evalSyntaxQuote`.

## Gotchas
- `ast.ConnectCircularReferences()` adds `List`, `Vec` and `Struct` to `ExpType`; it is guarded with `sync.Once` (idempotent) and called automatically by `ast.NewEnvironment()`, `NewParser`, and `LoadBuiltins`.
- Leftover debug output: `Apply` prints `"at macro"` and the REPL logs `module.Exports` at startup.
- Tests compare exact error strings, such as `"TypeError: 7:4: +1: argument 1: expected MyInt, got YourInt\n"`. If you change `TypeError.Error()`, `EvalError.Error()`, or `ParserError.String()`, update the tests that depend on them.
- Source code uses 4 spaces per indentation level (tabs outside string literals are rejected). Inside Go raw-string test fixtures, use 4 spaces per indent level.

## Testing conventions
- Tests use `testify/assert`. Programs live in Go raw strings and are parsed with `parser.NewParser(code)` + `p.Parse()`. Assert that `p.Errors` is empty, then run `Eval(p.Program, env, nil)` and compare against `evaluated.String()`.
- Split test suites into focused per-feature files (`eval_<feature>_test.go`, e.g., `eval_anno_test.go`, `eval_match_test.go`, `eval_struct_test.go`, `eval_typefn_test.go`, `eval_map_test.go`, `eval_type_symbols_test.go`).
- Set up the env with `ast.NewEnvironment()` + `mustLoadBuiltins(t, env)` (or `setupTestEnv(t)` when `core` exports like `Maybe`/`Result` are needed) from `evaluator/test_helpers_test.go`.
- Lists print as `( a b c )`, with spaces inside the parentheses.

## Notes vs. code (verify before relying on `note.txt`)
| In `note.txt` / planned | Actual state |
|---|---|
| `anno name [Args] Ret` | Implemented (also supports 2-arg `anno name TypeExpr`). |
| `,` line continuation & digit grouping | Implemented (chosen over `\`). Leading `,` continues the previous logical line with lenient indentation; `digit,digit` groups integer digits. |
| `;` comments | Implemented in the lexer (line comments to end of line). |
| `Map` literals and runtime maps | `Map k v` exists only as a type. `{}` produces a `Struct`. |
| `note.txt`: "no struct, use map instead" | Structs exist, as keyword-keyed records that use the `{}` syntax. |
