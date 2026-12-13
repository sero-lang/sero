# 9. Modules & Packages

Modules in Sero are directory-based. Every non-test `.sr` file in a module directory is loaded into a shared lexical environment when imported, so exported functions can lexically capture sibling helpers. Co-located `*_test.sr` files are skipped during normal `import` and executed instead by `sero test` (see [core/testing](../../core/testing/testing.sr)).

Top-level `let`, `defn`, `struct`, `type`, `enum` (plus its variants), `alias`, `protocol`, and `defmacro` definitions are exported automatically. Type functions and protocol implementations attached to a nominal `struct`/`type`/`enum` travel automatically with the type when imported. Imported modules expose their exports via `<module>/<member>` qualifiers (`m/User`, `m/Point`, `m/fn`, `m/User.greet`, `os/args`, `c/->`), keeping `.` strictly for type and protocol functions.

---

## Importing Modules

### Default Binding, Explicit Aliases & Selective Imports

An unaliased `import` binds the **final path segment** (directory name) into the current lexical scope:

```lisp
import core/os                       ; binds `os` (`os/args`)
import web/router                    ; binds `router` (`router/get`)
import core/os sys                   ; explicit alias `sys` (`sys/args`)
import core [cond -> ->> derive]     ; selective imports
import core/testing [describe test all eq ok]
import core/cmd [$ Command command run]

os/args
```

- Re-importing the exact same canonical module under the same binding name in the same scope is idempotent.
- Binding two *different* modules to the same short name in one scope (e.g. `import core/parser` followed by `import web/parser`) is a compile-time error; add an explicit alias (`import web/parser wp`).

### File-Relative Imports

Explicit file-relative imports use quoted paths starting with `./` or `../`, always resolved relative to the importing file's directory:

```lisp
import "./utils"                     ; binds `utils` from <current-dir>/utils
import "../shared" s                 ; binds `s` from <parent-dir>/shared
import "./helpers" [fmt_err]         ; selective relative import
```

Inside a remote/cached dependency package, relative imports that escape the package's root directory are rejected statically.

### Caller-Scoped Resolution

Every `import` resolves relative to the importing file's package context:

1. **`core` / `core/...`:** Reserved for the standard library (checks `SERO_CORE_DIR` or repo-local `core/embed.go` when developing Sero itself, otherwise loads from embedded `core.FS`).
2. **Dependency alias:** If the first path segment matches an alias in the importing package's `pkg.xdn` `deps` (or `dev_deps` in root tests/REPL), resolves inside that dependency package. If a local directory with the same name also exists at the package root, an explicit ambiguity error is reported.
3. **Local package module:** Otherwise resolves relative to the importing package's root directory (the nearest directory containing `pkg.xdn`).
4. **Standalone scripts (no `pkg.xdn`):** Falls back to the script's symlink-resolved directory and `cwd`.

Module import cycles (`a -> b -> a`) are detected statically and reported as errors.

---

## Packages (`pkg.xdn` & `pkg.lock.xdn`)

Sero packages are configured with **XDN** (*Expressive Data Notation*, `.xdn`) manifests parsed as pure AST data (never evaluated).

### `pkg.xdn`

```lisp
package "github.com/alice/my_web_app"
main "cmd/app.sr"

deps
    web  {:git "github.com/bob/sero-web" :version "v0.2.1"}
    pg   {:git "github.com/carol/sero-pg" :rev "a1b2c3d4e5f6"}
    util {:path "../util"}

dev_deps
    mock {:git "github.com/dave/sero-mock" :version "v0.1.0"}

replace
    web "../sero-web"
    "github.com/carol/sero-util" {:path "../sero-util"}
```

- **`package` (required):** Canonical package path.
- **`main` (optional):** Default entrypoint executed by `sero run` (with no file argument, or `sero run -- [args...]`).
- **`deps` (optional):** Direct runtime dependencies by semver tag (`:version`), pinned commit (`:rev`), or local `:path` (permitted only in local packages, never in remote cached dependencies).
- **`dev_deps` (optional):** Root-only dependencies available in `sero test` and the REPL; unavailable in `sero run` and never propagated transitively.
- **`replace` (optional, root only):** Overrides direct dependencies (by alias symbol) or transitive dependencies (by canonical package path string) with a local checkout or git fork.

### MVS, Lockfile & Strictly Offline Execution

- Sero resolves dependency graphs using Go-style **Minimal Version Selection (MVS)**: every canonical package resolves to a single version across the entire graph (highest requested compatible semver in the same major series; incompatible major versions fail explicitly).
- `pkg.lock.xdn` records every resolved remote git dependency with its exact 40-character commit `:rev` and deterministic `.git`-stripped directory tree `:sha256`. Local-only projects with zero remote git dependencies do not require a lockfile.
- **`sero run`, `sero test`, and the REPL are strictly offline:** they never invoke `git`, never touch the network, and never modify `pkg.xdn` or `pkg.lock.xdn`. Before loading remote dependencies, they verify `pkg.lock.xdn` and cached tree SHA-256 digests in `$SERO_CACHE/pkg` (default `<UserCacheDir>/sero/pkg`), failing with a clear `run 'sero pkg sync'` error on any mismatch or corruption.

### `sero pkg` Commands

| Command | Behavior |
|---|---|
| `sero pkg init [package-path]` | Creates a starter `pkg.xdn` in the current directory. |
| `sero pkg add <alias> <target> [--dev] [--path <dir>]` | Adds/updates a dependency (`<repo>`, `<repo>@v0.2.1`, `<repo>@<sha>`, or `--path ../dir`), resolves MVS, fetches into cache, and updates `pkg.lock.xdn`. |
| `sero pkg remove <alias>` | Removes `<alias>` from `deps`/`dev_deps` (and alias-keyed `replace`) and prunes `pkg.lock.xdn`. |
| `sero pkg sync` | Resolves MVS, fetches missing (or repairs corrupted) cached packages, and writes `pkg.lock.xdn`. |
| `sero pkg update [alias...]` | Updates semver git dependencies to the latest compatible tag within the same major series and syncs `pkg.lock.xdn`. |
| `sero pkg list` | Prints the active package, resolved dependency graph, and active `replace` overrides offline. |

---

## Visibility, Type Identity & Protocol Coherence

- **`internal/` visibility:** Any module path containing an `internal` segment (e.g. `internal/wire`, `http/internal/parse`) can only be imported by files belonging to the same package.
- **Canonical type identity:** Nominal `struct`, `type`, `enum`, and `protocol` definitions carry their defining canonical package and module identity, so same-name types from different packages (e.g. `pkg_a/User` and `pkg_b/User`) never collide in `Eq`, `ToStr`, or shared protocols.
- **Inherent `impl Type` ownership:** Inherent `impl Type` blocks are allowed only in the package that defines `Type`.
- **Protocol `impl Proto Type` orphan rule:** Protocol implementations are allowed only when either `Proto` or at least one target nominal/enum type in the `impl` head is defined in the current package.
