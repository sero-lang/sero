# Sero

A statically typed Lisp implemented in Go where **indentation replaces outer parentheses** — named after *serotonin*, designed to make writing and reading code a joy. Source files use `.sr`, and pure AST data files use **XDN** (*Expressive Data Notation*, `.xdn`).

- **Indentation-based syntax**: 4-space indentation creates nested lists; inline `(...)` lists are still allowed.
- **3-phase static pipeline**: macro expansion (`MacroExpand`) → separate static evaluator (`typechecker/`) → lean runtime evaluator (`evaluator/`).
- **Clean nominal/structural type system**:
  - `struct` for named nominal records (`struct User {:name Str :age Int}`, `struct Box [t] {:value t}`)
  - `{}` for unnamed structural records (`{:x Int :y Int}`)
  - `enum` for tagged algebraic data types (`enum Color ...`, prelude `Option` (`None`/`Some`) and `Result` (`Ok`/`Error`)) with compile-time `match` exhaustiveness checking and `derive [Eq ToStr]`
  - `type` for nominal single-value wrappers (`type UserId Int`, `type Tag [a] a`) with explicit `unwrap` and destructuring in `match`
  - `alias` for transparent type aliases and open unions (`alias Tree [a] (Union a (List (Tree a)))`)
  - `Nil` represents side-effect return values (never nullability or falsiness), optionality uses `Option`, and `if` requires a strict `Bool` condition (with 1-armed `Nil` `if`)
  - Closed Lisp S-expression `Expr` (for macros, strictly isolated from nominal types), built-in `Eq` and `ToStr` protocols, rank-1 erased generics with `where` constraints, lexical closures (`fn`), and coherent blanket `protocol`/`impl` polymorphism (no universal `Any` top type).
- **Clean separation of struct fields, type/protocol functions, and modules**: struct fields use `:keyword` keys (`u :name`, `u :name "bob"`), `x.y` dot-selectors (desugared to `(. x y)`) invoke or partially apply type functions and protocol functions — type functions (`impl User` with `anno` + `defn`), protocol implementations (`impl Printable User` with `defn`), qualified type/protocol functions (`User.greet`, `Int.=`, `Printable.show`, `m/User.greet`), and value-bound partial applications (`u.greet`, `xs.count`, `1.=`) — and `<module>/<member>` (`os/args`, `m/User`, `m/Point`, `m/User.greet`, `c/->`) handles module qualification, eliminating field/function/module collisions with zero OOP inheritance or flat-namespace pollution.
- **Lisp macros**: macros operate directly on plain AST lists using quasiquote and unquote, and their expanded output is statically type-checked. Includes `cond`, `->`, and `->>` in [core/macros.sr](core/macros.sr).

---

## Getting Started

```bash
# Run the interactive REPL
go run main.go                  # or: lake run

# Build the binary (outputs ./sero)
go build -o sero main.go        # or: lake build

# Run Go tests
go test ./...                   # or: lake test

# Run a sero source file directly or via `sero run` (or omit the file to run `pkg.xdn`'s `main`)
go run main.go run path/to/app.sr --port 8080
go run main.go run -- --port 8080
go run main.go path/to/script.sr --port 8080

# Manage packages and dependencies (`pkg.xdn` / `pkg.lock.xdn`)
go run main.go pkg init github.com/alice/my_app
go run main.go pkg add web github.com/bob/sero-web@v0.2.1
go run main.go pkg sync

# Run self-hosted sero tests (*_test.sr)
go run main.go test [-v] [-run regexp] [paths...]

# List or run project tasks with lake (reads ./tasks.x)
lake --help
lake check
```

## Building & Installing Standalone `sero`

`sero` compiles into a single self-contained native binary. All built-in `core/` standard library modules are embedded in the binary via `go:embed` ([core/embed.go](core/embed.go)), so the installed executable runs from any directory with no external runtime dependencies and no need for this repository on disk.

### Build a standalone binary

```bash
# Standard build
go build -o sero .

# Static, stripped binary (recommended for distribution / copying to another machine)
CGO_ENABLED=0 go build -ldflags="-s -w" -o sero .
```

### Install onto `PATH`

Choose either option:

```bash
# Option 1: Install to ~/.local/bin (make sure ~/.local/bin is in your PATH)
mkdir -p ~/.local/bin
CGO_ENABLED=0 go build -ldflags="-s -w" -o ~/.local/bin/sero .

# Option 2: Install via Go (places `sero` in $(go env GOPATH)/bin)
go install .
```

Verify the installation from outside the repo:

```bash
cd /tmp
which sero
sero --help
```

### Cross-compiling

Because `sero` is pure Go, you can build standalone binaries for other platforms with `GOOS`/`GOARCH`:

```bash
GOOS=linux  GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-s -w" -o dist/sero-linux-amd64 .
GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -ldflags="-s -w" -o dist/sero-darwin-arm64 .
```

### Using standalone `sero`

Once `sero` is on your `PATH`, you can run it from anywhere:

```bash
sero                           # interactive multi-line REPL
sero script.sr arg1 arg2       # run a script directly
sero run script.sr arg1 arg2   # explicit run subcommand (or `sero run` for pkg.xdn main)
sero test                      # run *_test.sr suites in the current directory
sero pkg sync                  # resolve MVS dependencies and update pkg.lock.xdn
```

Executable scripts with a shebang also work from any directory:

```lisp
#!/usr/bin/env sero
import core/io [println]

println "hello from standalone sero"
```

> **Note:** When running from inside a directory containing a local `core/` folder with `.sr` files, `sero` loads `core/` from disk (useful when developing `sero` itself); everywhere else it transparently falls back to the embedded `core/` modules. The interactive REPL supports multi-line 4-space-indented forms with cumulative `[line]` prompts (`[1] `, `[2] `, ...) matching diagnostic `line:col` locations.

---

## Language Reference

| Chapter | Topics |
|---|---|
| [1. Syntax Fundamentals](docs/lang/01-syntax.md) | Top-level expressions, 4-space indentation, inline lists, `,` continuation/grouping, `;` comments |
| [2. Literals & Collections](docs/lang/02-literals-and-collections.md) | `Int`, `Str`, `Bool`, `Nil`, `Symbol`, `Keyword`, `Vec`, `List`, `Struct` |
| [3. Variables & Control Flow](docs/lang/03-variables-and-control-flow.md) | `let`, `local`, `do`, strict `Bool` `if`, `cond`, `->`, `->>` |
| [4. Functions, Protocols & Polymorphism](docs/lang/04-functions-and-protocols.md) | `anno`/`defn`, `fn` closures, `impl`/`protocol`, type functions, blanket impls, generics & `where`, variadic args |
| [5. Type System](docs/lang/05-types.md) | `Expr` & nominal isolation, `enum` & prelude `Option`/`Result`, nominal `type` & `unwrap`, `alias` & recursive unions, collections & tuples |
| [6. Structs](docs/lang/06-structs.md) | Nominal `struct` & unnamed `{...}`, `:keyword` get/set, zero-value defaults, `derive [Eq ToStr]` |
| [7. Pattern Matching](docs/lang/07-pattern-matching.md) | `match` literals, quoted `'sym`/`'..`/`'()`, `enum` variants, exhaustiveness checking, typed/union bindings, list/vector/struct destructuring |
| [8. Quoting & Macros](docs/lang/08-quoting-and-macros.md) | `quote`, `'`, quasiquote `` ` `` / `~` / `~..`, `defmacro` |
| [9. Modules & Packages](docs/lang/09-modules.md) | Directory-based `import`, final-segment bindings, relative imports, `pkg.xdn`/`pkg.lock.xdn`, MVS, `sero pkg`, `internal/` visibility, coherence & orphan rules |
| [10. Built-in Reference](docs/lang/10-builtins.md) | `LoadBuiltins` functions, `Eq`/`=`, `ToStr`/`format`, `Vec`/`List`/`Str` type functions, REPL auto-imports (`core/`), stdlib modules (`core/io`, `core/os`, ...) |
| [11. Concurrency](docs/lang/11-concurrency.md) | Structured concurrency (`core/conc`: `scope`/`spawn`/`.await`), safe `(Chan a)`, `select`, `ensure`, combinators (`pmap`, `first_ok`, `race`, `settle`, `timeout`, `retry`) |

---

## Design & Roadmap

- Design decisions, rationale, and open TODOs live in [docs/design/decisions.md](docs/design/decisions.md).
- Planned / not yet implemented: runtime `Map` literals & operations (`Map` is currently type-only), `Float`, and a Go transpilation backend.
