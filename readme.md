# Sero

> **Status: Alpha** — Sero is in active early development. Language syntax, standard library modules, and CLI APIs are not yet stable and may change between `v0.x.y-alpha.N` releases.

A statically typed Lisp in Go where **4-space indentation replaces outer parentheses** — designed for building **type-safe internal DSLs, automation tools, and scripts** (named after *serotonin*). Source files use `.sr`; pure data manifests (`pkg.xdn`) use **XDN** (*Expressive Data Notation*).

```sero
import core/io [println]

derive [Eq ToStr]
    enum Shape
        Point
        Circle Int
        Rect Int Int

anno describe [Shape] Str
defn describe [s]
    match s
        Point
            "point"
        (Circle r)
            format "circle(r={})" r
        (Rect w h)
            format "rect({}x{})" w h

-> [Point (Circle 5) (Rect 3 4)]
    .map describe
    .each println
```

## Building a Type-Safe DSL: `chore`

Sero's macros (`defmacro`), `;;` doc capture (`&doc`), compile-time diagnostics (`MacroError`), and injection-free `$` commands let you build standalone, type-safe DSLs without writing a parser. For example, [`chore`](https://github.com/sero-lang/chore) is a `Makefile` alternative written in Sero where `defchore` generates typed CLI options, `--help`/`--list` output, and regular callable functions from a `chores.sr` file:

<!-- doc:skip -->
```sero
import chore [defchore $]

;; Build the executable
defchore build [
    [out Str {:short "o" :default "app" :desc "Output binary path"}]]
    $ go build -o ~out main.go

;; Run tests
defchore test [
    [verbose Bool {:short "v" :desc "Verbose test output"}]]
    if verbose
        $ go test -v "./..."
        $ go test "./..."

;; Build and run tests
defchore check []
    try [_ (build "app")
         _ (test true)]
        Ok Nil
```

```bash
chore --list           # list chores and their ;; doc comments
chore build -o ./mybin # typed -o/--out Str option
chore test -v          # typed -v/--verbose Bool flag
chore check            # invokes build and test as typed Sero functions
```

See the [`chore`](https://github.com/sero-lang/chore) repository for the full `defchore` macro implementation and standalone binary setup.

## Why Sero? Built for Type-Safe DSLs

Config and automation tools usually force a trade-off:
- **YAML, Make, HCL, and Gherkin** read cleanly, until you need real abstraction, reuse, or type safety — and a typo fails 10 minutes into a CI run or deploy.
- **General-purpose languages** give you types, but bury declarative specs in boilerplate builders and noisy syntax.

Sero puts four pieces together in one standalone binary:

1. **Config-clean syntax:** 4-space indentation replaces outer parentheses — DSL blocks read like YAML, Makefiles, or HCL while still being plain Lisp lists.
2. **Hygienic Lisp macros (`defmacro`):** Define custom domain syntax in a few lines with quasiquote (`` ` `` / `~` / `~..`), without writing a parser.
3. **Static types *after* macro expansion, *before* execution:** `MacroExpand → TypeCheck → Eval`. Wrong field names, bad types, or unhandled `enum` cases fail at check time — before a single shell command, HTTP request, or deploy runs.
4. **Batteries for real tooling + built-in LSP:** `core/cmd` (injection-free `$` & concurrent OS pipes), `core/http` + `core/json` (`derive`), `core/conc` (structured concurrency), `core/testing`, `core/cli`, `sero pkg` offline MVS packages, and `sero lsp` (live diagnostics, hover docs, and completion inside your DSL).

## Quickstart

> **Supported platforms:** Linux and macOS (`amd64`/`arm64`). Windows is not yet supported.

Install the standalone `sero` binary (with embedded `core/*` stdlib) to `~/.local/bin` (SHA-256 verified; no `sudo` and no macOS Gatekeeper warning when installed via `curl`):

```bash
curl -fsSL https://raw.githubusercontent.com/sero-lang/sero/main/install.sh | sh
```

Or install from source with Go 1.24+:

```bash
go install github.com/sero-lang/sero@latest
```

Then run `sero`:

```bash
sero                             # interactive multi-line REPL
sero script.sr arg1              # run a script directly
sero run                         # run pkg.xdn's `main` entrypoint
sero test                        # run *_test.sr suites
sero pkg sync                    # sync dependencies in pkg.xdn / pkg.lock.xdn
sero install .                   # install a package's `main` executable into ~/.local/bin
sero lsp                         # start the built-in LSP server (VS Code, Neovim, Helix, Zed, Emacs)
```

Or run directly from a local checkout with `go run .` (e.g. `go run . test`). See [Getting Started](docs/getting-started.md) for manual [GitHub Releases](https://github.com/sero-lang/sero/releases) downloads, pinning `SERO_VERSION` / `SERO_INSTALL_DIR`, cross-compiling, shebang scripts, REPL tips, editor setup, and package setup.

## Documentation

- **Quick Reference (Humans & LLMs):** [Sero Cheat Sheet](docs/cheatsheet.md) · [llms.txt](llms.txt)
- **Onboarding & Editors:** [Getting Started](docs/getting-started.md) · [Editor Support & LSP](docs/getting-started.md#editor-support--lsp-sero-lsp)

### Language Reference

| Chapter | Topics |
|---|---|
| [1. Syntax](docs/lang/01-syntax.md) | 4-space indentation, inline lists, `,` continuation, `;` comments, `;;` doc comments |
| [2. Values & Collections](docs/lang/02-literals-and-collections.md) | `Int`, `Float`, `Str`, `Bytes`, `Bool`, `Nil`, `Symbol`, `Keyword`, `List`, `Vec`, `Map`, `Struct`, `format` |
| [3. Bindings & Control Flow](docs/lang/03-variables-and-control-flow.md) | `def`, `let`, `do`, strict `Bool` `if`, `cond`, `and`/`or`, `->`/`->>`, `try` |
| [4. Functions & Protocols](docs/lang/04-functions-and-protocols.md) | `anno`/`defn`, `fn` closures, `impl Type`, `protocol`/`impl`, generics & `where`, variadics |
| [5. Type System](docs/lang/05-types.md) | `enum`, `Option`/`Result`, nominal `type` & `unwrap`, `alias`, recursive unions, `Expr` |
| [6. Structs](docs/lang/06-structs.md) | Nominal `struct` vs `{...}`, `:key` get/set, zero-value defaults, `unwrap`, `derive` |
| [7. Pattern Matching](docs/lang/07-pattern-matching.md) | `match`, exhaustiveness, literals, enums, `(list ...)`, `[...]`, `{...}`, union narrowing |
| [8. Quoting & Macros](docs/lang/08-quoting-and-macros.md) | `quote`/`'`, `` ` `` / `~` / `~..`, `defmacro`, `&form`, `source_loc`, `gensym` |
| [9. Modules & Packages](docs/lang/09-modules.md) | Directory `import`, relative imports, `pkg.xdn`/`pkg.lock.xdn`, MVS, `sero pkg`, `internal/` |

### Standard Library

| Guide | Modules & Scope |
|---|---|
| [Built-ins & Prelude](docs/std/builtins.md) | Prelude types/protocols (`Option`, `Result`, `Ordering`, `Eq`, `Ord`, `Hash`, `ToStr`, `Empty`), core macros, primitive & collection methods |
| [System, Time, Crypto & Parsing](docs/std/system.md) | `core/io` (stdio + streams), `core/os`, `core/fs`, `core/time`, `core/crypto`, `core/cli`, `core/parser` |
| [Networking, HTTP & JSON](docs/std/web.md) | `core/net`, `core/tls`, `core/http` (server + pooled client), `core/json` (`alias Json`, `ToJson`/`FromJson`, `derive [json/ToJson json/FromJson]`) |
| [External Commands](docs/std/cmd.md) | `core/cmd`: `$`, `$!`, concurrent OS pipes, `Command`, `Output`, `ExecError` |
| [Testing](docs/std/testing.md) | `core/testing` assertions, suites, and `sero test` |
| [Concurrency](docs/std/conc.md) | `core/conc`: `scope`/`spawn`, timeouts, `ensure`, `(Chan a)`, `(Atom a)`, `select`, actors, combinators |

## Design & Status

- Architectural rationale and roadmap: [docs/design/decisions.md](docs/design/decisions.md)
- Planned (not yet implemented): `sero doc` / `.sr` doc-tests, fixed-size `(Array T N)`, and a Go transpilation backend.

## License

Sero is licensed under the [MIT License](LICENSE).
