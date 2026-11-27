# AI Agent Instructions

An interpreter (Go) for a statically typed Lisp where **indentation replaces parentheses**. Go module: `github.com/sero-lang/lm`. Source files use the `.x` extension.

- Do not commit automatically. Leave commits to the user.
- Read `note.txt` (design decisions, rationale, TODOs) before you propose fundamental changes to the lexer, parser, evaluator, or type system. `readme.md` covers the currently implemented user-facing syntax.

## Commands
| Task | Command |
|---|---|
| REPL | `go run main.go` / `make run` |
| Build | `make build` (outputs `./lisp-pic`) |
| Tests | `go test ./...` / `make test` |
| Single test | `go test ./evaluator -run 'TestEval/quote'` |
| Format | `make fmt` (`go fmt ./...`) |

**Test baseline:** `evaluator` and `parser` pass. `lexer` fails (`TestNextToken`): `NewLexer` strips trailing tabs on whitespace-only lines, so the test's expected `INDENT` token on line 5 is never emitted. Do not assume CI is green, and do not "fix" this test as a side effect of unrelated work.

**Working directory matters:** `evaluator.GetProjectRoot()` walks up from the cwd until it finds `main.go`, and the `.x` modules are loaded relative to that directory. If run outside the repo, `LoadBuiltins` and `LoadModule` fail, and `LoadModule` calls `log.Fatal` on a missing directory.

## Pipeline & layout
`source → lexer → tokens → parser → ast.List (do ...) → evaluator.Eval`

- `tokens/`: token type constants and the `Token` struct (`Type, Line, Col, Literal, FilePath`).
- `lexer/`: byte-based lexer.
  - Whitespace is ` `, `,` and `\n`. **Only tabs are indentation**, and an indent may only grow by one level at a time.
  - `true`/`false`/`nil` and the type names `Int`/`Str`/`Bool`/`Nil` get dedicated token types. Every other bare word becomes a `SYMBOL`.
  - **There is no comment syntax yet.** `;` is lexed as a symbol.
  - `\` line breaks are **not implemented** (the `SLASH` constant exists but nothing uses it).
- `parser/`: wraps the whole program in `(do ...)`.
  - A token at column 1 starts a new top-level list (the parser inserts a phony empty `INDENT` token to mark it). A deeper indent opens a nested list.
  - `( )` gives a classic list, `[ ]` a `Vector`, and `{ }` a `Struct` (keys must be keywords).
  - `'x` becomes `(' x)` and `` `(...) `` becomes ``(` (...))``. `~` is parsed as a plain symbol and `..` as `Spread`.
  - Errors are collected in `p.Errors` rather than returned.
- `ast/`: one file per node type. `ast.go` holds the type asserters (`IntType`, `StrType`, `BoolType`, `NilType`, `StructType`, `ListType`, `VecType`, `VecLiteralType`, `MapType`, `CustomType`, `TypeFn`, `Union`, `FnType`, `VariadicType`, `SymbolType`). `env.go` has `Environment` and `Module`. `helpers.go` has the shared singletons (`AIntType`, `AListType`, `ExpType`, ...).
- `evaluator/eval.go`:
  - `Eval` handles special forms, dispatching on `first.TokenLiteral()`: `type typefn import do quote ' ` let defn if list defmacro match eval`.
  - `Apply` handles calls to `Symbol`, `Macro`, `Fn`, `BuiltIn` and `Struct`, plus type construction through `TypeAsserter`.
  - `EvalBuiltInType` turns type expressions into asserters.
- `evaluator/builtin.go`: `LoadBuiltins(env)` registers `append = car cdr cons concat str print println + exec` and `Expr`. The type of `exec` comes from `core/types/exec.x`.
- `repl/`: loads the `core` and `core/types` modules, injects `cond`, `$`, `Maybe`, `Result` and the exec types into the env, then evaluates **one line at a time**, so multi-line indented forms cannot be entered in the REPL.
- `core/*.x`: the Lisp-side stdlib. `macros.x` defines `cond` and `$`, `types.x` defines `Maybe` and `Result`, and `types/exec.x` defines the exec types. `ast/syntax.x` is a scratch example and is never loaded.

## Core design constraints (do not violate)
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
- Naming convention (from `note.txt`) is `snake_case`. Built-in types are capitalised (`Int Str Bool Nil Symbol Keyword List Vec Map Fn Union`).

## Language semantics enforced by the code
- **Every `defn` needs a `type` declaration first.** `evalDefn` looks up the type by name, removes it from the env (`Unset`) and attaches it to the `Fn`:
  ```
  type greet (Fn [Str] Str)
  defn greet [name]
  	concat "Hello " name
  ```
  The planned `anno` form is **not implemented**. Variadic parameters are written `[..xs]` and their types `(Fn [..Str] Str)`.
- **Multi-function dispatch on the first argument type.** `Environment.Set` stores `Fn`/`BuiltIn` values in `functionStore[name][firstArgType]`, and `GetFunc` dispatches on the first evaluated argument. Only functions may be redefined. Rebinding any other name returns a "redefinition" error, but most call sites ignore that return value.
- **Type construction:** `(MyInt 1)` or `(User {...})`. Struct fields that are missing get filled with `ZeroValue()`.
- **Truthiness:** only `false` and `nil` are falsy.
- **`match` panics** if no clause matches or if it gets fewer than two arguments. Patterns can be literals, `(Type binding)`, or vector/list destructuring.
- **Macros:** `defmacro name [args] body...`. When applied, the body is evaluated in an extended env and the result is evaluated again. Quasiquote is lowered to `list`/`append` calls by `evalSyntaxQuote`.

## Gotchas
- `ast.ConnectCircularReferences()` must run before evaluating anything; it adds `List`, `Vec` and `Struct` to `ExpType`. `NewParser` and `LoadBuiltins` call it, and tests call it explicitly. It is **not idempotent** (each call appends again), so do not add more call sites without a guard.
- Leftover debug output: `Apply` prints `"at macro"` and the REPL logs `module.Exports` at startup.
- Tests compare exact error strings, such as `"Eval: 7:1: Undeclared function +1\n"`. If you change `EvalError.Error()` or `ParserError.String()`, update the tests that depend on them.
- Source code needs real tab characters for indentation. Inside Go raw-string test fixtures, keep the tabs literal.

## Testing conventions
- Tests use `testify/assert`. Programs live in Go raw strings and are parsed with `parser.NewParser(code)` + `p.Parse()`. Assert that `p.Errors` is empty, then run `Eval(p.Program, env, nil)` and compare against `evaluated.String()`.
- Set up the env with `ast.NewEnvironment()` + `LoadBuiltins(env)` (`mustLoadBuiltins(t, env)` in `eval_test.go`).
- Lists print as `( a b c )`, with spaces inside the parentheses.

## Notes vs. code (verify before relying on `note.txt`)
| In `note.txt` / planned | Actual state |
|---|---|
| `anno name [Args] Ret` | Not implemented. Use `type name (Fn [Args] Ret)`. |
| `\` line continuation | Not implemented. Lines starting with a space or `,` continue the previous line. |
| `;` comments | Not lexed. |
| `Map` literals and runtime maps | `Map k v` exists only as a type. `{}` produces a `Struct`. |
| `note.txt`: "no struct, use map instead" | Structs exist, as keyword-keyed records that use the `{}` syntax. |
