# Sero

> **Status: Alpha** — Sero is in active early development. Language syntax, standard library modules, and CLI APIs are not yet stable and may change between `v0.x.y-alpha.N` releases.

A statically typed Lisp in Go where **4-space indentation replaces outer parentheses** — designed for building **type-safe internal DSLs, automation tools, and scripts** (named after *serotonin*). Source files use `.sr`; pure data manifests (`pkg.xdn`) use **XDN** (*Expressive Data Notation*).

```sero
import core/io [println]

derive [Eq ToStr]
    enum Stage
        Build
        Deploy

struct Step {:name Str :stage Stage :run (Fn [] (Result Str Str))}
struct Pipeline {:name Str :steps (Vec Step)}

defmacro pipeline [name ..steps]
    `(Pipeline {:name ~name :steps [~..steps]})

defmacro step [name stage ..body]
    `(Step {:name ~name :stage ~stage :run (fn [] ~..body)})

def ci
    pipeline "web-app"
        step "compile" Build
            Ok "dist/app"
        step "publish" Deploy
            Ok "live"

anno run_step [Step] Nil
defn run_step [s]
    match ((:run s))
        (Ok out)
            println (format "[{}] {} -> {}" (:stage s) (:name s) out)
        (Error err)
            println (format "[{}] {} FAILED: {}" (:stage s) (:name s) err)

(:steps ci).each run_step
```

## Why Sero? Built for Type-Safe DSLs

Config and automation tools usually force a trade-off:
- **YAML, Make, HCL, and Gherkin** read cleanly, until you need real abstraction, reuse, or type safety — and a typo fails 10 minutes into a CI run or deploy.
- **General-purpose languages** give you types, but bury declarative specs in boilerplate builders and noisy syntax.

Sero puts four pieces together in one standalone binary:

1. **Config-clean syntax:** 4-space indentation replaces outer parentheses — DSL blocks read like YAML, Makefiles, or HCL while still being plain Lisp lists.
2. **Hygienic Lisp macros (`defmacro`):** Define custom domain syntax in a few lines with quasiquote (`` ` `` / `~` / `~..`), without writing a parser.
3. **Static types *after* macro expansion, *before* execution:** `MacroExpand → TypeCheck → Eval`. Wrong field names, bad types, or unhandled `enum` cases fail at check time — before a single shell command, HTTP request, or deploy runs.
4. **Batteries for real tooling + built-in LSP:** `core/cmd` (injection-free `$` & concurrent OS pipes), `core/http` + `core/json` (`derive`), `core/conc` (structured concurrency), `core/testing`, `core/cli`, `sero pkg` offline MVS packages, and `sero lsp` (live diagnostics, hover docs, and completion inside your DSL).

### What Sero Shines At

- **Type-safe Makefile / task runners** — declarative tasks with typed modes, flags, dependencies, and `$` / OS pipes.
- **HTTP API testing (Postman / Bruno alternatives)** — declarative endpoint specs with `core/http` and derived JSON codecs.
- **BDD specification tools** — readable `feature` / `scenario` / `given` / `when` / `then` blocks with typed state and zero regex step glue.
- **CI/CD pipelines** — reusable, parallel (`core/conc`) stages validated before executing a single job.
- **IaC / Terraform-like tools** — declarative resource stacks with closed `enum`/`struct` schemas and exhaustive plan diffs.

## Language Highlights

- **Indentation = lists:** 4 spaces open a nested list; inline `(...)` is always allowed.
- **Static types, no `Any`, no nulls:** `struct`, `enum`, nominal `type`, `alias`, `Option`/`Result`, strict `Bool` `if`, and exhaustive `match`.
- **Clean namespaces:** struct fields use keyword-first `:keyword` (`(:name u)`), methods & protocol methods use `.` (`u.greet`), and modules use `/` (`os/args`).
- **Protocols & erased generics:** `protocol`/`impl` with blanket impls, coherence checking, and `where` constraints — zero OOP inheritance.
- **Immutable by default:** Bindings, structs, `Vec`, `List`, `Map`, `Str`, and `Bytes` never mutate in place; shared state uses explicit `(Atom a)` / `(Chan a)`.

## Quickstart

> **Supported platforms:** Linux and macOS (`amd64`/`arm64`). Windows is not yet supported.

Download a prebuilt standalone binary from [GitHub Releases](https://github.com/sero-lang/sero/releases), or install from source with Go 1.24+:

```bash
# Install `sero` onto PATH (single standalone binary with embedded stdlib)
go install github.com/sero-lang/sero@latest

# Run installed `sero`
sero                             # interactive multi-line REPL
sero script.sr arg1              # run a script directly
sero run                         # run pkg.xdn's `main` entrypoint
sero test                        # run *_test.sr suites
sero pkg sync                    # sync dependencies in pkg.xdn / pkg.lock.xdn
sero lsp                         # start the built-in LSP server (VS Code, Neovim, Helix, Zed, Emacs)
```

Or run directly from a local checkout with `go run .` (e.g. `go run . test`). See [Getting Started](docs/getting-started.md) for prebuilt archives, macOS quarantine clearing, cross-compiling, shebang scripts, REPL tips, editor setup, and package setup.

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
