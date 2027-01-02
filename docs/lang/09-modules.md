# 9. Modules & Packages

Modules are **directories**. Importing a module loads every non-test `.sr` file in that directory into one shared lexical scope (`*_test.sr` files are skipped by `import` and run by `sero test`).

Top-level `def`, `defn`, `struct`, `type`, `enum` (plus its variants), `alias`, `protocol`, and `defmacro` definitions export automatically. Methods and protocol `impl`s travel with their types. Access imported exports with `<module>/<member>` (`os/args`, `m/User`, `m/User.greet`).

## Importing Modules

An unaliased `import` binds the **final path segment** into the current scope:

<!-- doc:skip -->
```sero
import core/os                       ; binds `os` (os/args)
import web/router                    ; binds `router` (router/get)
import core/os sys                   ; explicit alias `sys` (sys/args)
import core/io [println eprintln]    ; selective imports
import core/testing [describe test eq]
```

- Re-importing the exact same module under the same binding name is idempotent.
- Binding two *different* modules to the same short name in one scope is a compile-time error — add an explicit alias (`import web/parser wp`).

### File-Relative Imports

Use quoted paths starting with `./` or `../` to import relative to the current file's directory:

<!-- doc:skip -->
```sero
import "./utils"                     ; binds `utils` from <current-dir>/utils
import "../shared" s                 ; binds `s` from <parent-dir>/shared
import "./helpers" [fmt_err]         ; selective relative import
```

Inside a cached remote dependency, relative imports cannot escape that dependency's root directory.

### Resolution Order

Imports resolve relative to the importing file's package:

1. **`core` / `core/...`** — standard library (loaded from embedded `core.FS`; `sero lsp` checks on-disk `core/embed.go` inside the Sero workspace for editable Go-to-Definition).
2. **Dependency alias** — first segment matching `deps` (or `dev_deps` in tests, REPL, and dev files outside `src/`) in the package's `pkg.xdn`. Resolves to `<dep>/src/` (or `<dep>/src/<subpath>/`).
3. **Self-package import** — `<name>` (matching `pkg.xdn`'s `name`) resolves to `<pkgRoot>/src/`; `<name>/<subpath>` resolves to `<pkgRoot>/src/<subpath>/`.
4. **Local library module** — `<subpath>` resolves to `<pkgRoot>/src/<subpath>/`.
5. **Standalone scripts (no `pkg.xdn`)** — script's symlink-resolved directory, then `cwd`.

Import cycles (`a -> b -> a`) are rejected at compile time.

---

## Packages (`pkg.xdn` & `pkg.lock.xdn`)

Packages use a Rust-inspired directory layout with **XDN** (*Expressive Data Notation*, `.xdn`) manifests parsed as pure AST data (never evaluated):

```text
my_app/
  pkg.xdn               # package manifest
  pkg.lock.xdn          # deterministic lockfile (remote git deps)
  main.sr               # optional CLI/app entrypoint (`sero run`, `sero install`; runtime deps only)
  chores.sr             # dev scripts outside src/ (isolated; deps + dev_deps + own src/)
  src/
    *.sr                # root library module (`import my_app`; runtime deps only)
    web/*.sr            # library submodules (`import web` / `import my_app/web`; runtime deps only)
    *_test.sr           # tests anywhere (`sero test`; deps + dev_deps + own src/)
```

<!-- doc:skip -->
```sero
name "my_web_app"
uri "https://github.com/alice/my_web_app"

deps
    web  {:git "github.com/bob/sero-web" :version "v0.2.1"}
    pg   {:git "github.com/carol/sero-pg" :rev "a1b2c3d4e5f6"}
    util {:path "../util"}

dev_deps
    mock  {:git "github.com/dave/sero-mock" :version "v0.1.0"}
    chore {:git "github.com/sero-lang/chore" :version "v0.1.0"}

replace
    web "../sero-web"
    "https://github.com/carol/sero-util" {:path "../sero-util"}
```

| Field | Purpose |
|---|---|
| `name` *(required)* | Package name (`[a-zA-Z_][a-zA-Z0-9_-]*`, excluding `core`/`Nil`/`true`/`false`); default dependency alias, self-import name for `src/`, and installed executable name |
| `uri` *(optional)* | Canonical `https://` web URL for published packages (omit for local-only packages, which default to `name`) |
| `deps` *(optional)* | Runtime dependencies: `:version` (semver tag), `:rev` (commit SHA), or local `:path` (local packages only) |
| `dev_deps` *(optional)* | Root-only dependencies available in `*_test.sr`, the REPL, and dev files outside `src/` (other than root `main.sr`); never transitive |
| `replace` *(optional)* | Root-only override by alias symbol, canonical package path string, or `https://` URI string |

### Running Entrypoints & Project Tools (`sero run`)

- `sero run` / `sero run -- [args...]` executes `<pkgRoot>/main.sr` (runtime `deps` + own `src/` only).
- `sero run <alias> [args...]` executes `<dep>/main.sr` for a direct `deps`/`dev_deps` alias (e.g. `sero run chore build`) within the project's `PackageGraph` (including `dev_deps`).
- `sero run <file.sr> [args...]` executes `<file.sr>` directly (`dev_deps` enabled automatically for `*_test.sr` and dev files outside `src/` other than root `main.sr`).

### MVS, Lockfile & Strictly Offline Execution

- **Minimal Version Selection (MVS):** Every canonical package resolves to a single version across the graph (highest requested compatible semver in the same major series; incompatible major versions fail explicitly).
- **`pkg.lock.xdn`:** Records each remote git dependency's 40-char commit `:rev` and deterministic `.git`-stripped directory `:sha256`. Local-only projects need no lockfile.
- **Strictly offline runtime:** `sero run`, `sero test`, installed commands, and the REPL never run `git`, touch the network, or modify manifests. They verify `pkg.lock.xdn` and cached SHA-256 digests in `$SERO_CACHE/pkg` (default `<UserCacheDir>/sero/pkg`), failing with `run 'sero pkg sync'` on any mismatch.

### `sero pkg` Commands

| Command | Action |
|---|---|
| `sero pkg init [name] [--uri <https://...>]` | Create a starter `pkg.xdn` (defaults `name` to directory basename or URI segment) |
| `sero pkg add [alias] <target> [--dev] [--path <dir>]` | Add/update dependency (`<repo>`, `<repo>@latest`, `<repo>@v0.2.1`, `<repo>@<sha>`, or `--path`) and sync lockfile; omits `alias` to use the target package's `name` |
| `sero pkg remove <alias>` | Remove dependency and prune `pkg.lock.xdn` |
| `sero pkg sync` | Resolve MVS, fetch/repair cache, and write `pkg.lock.xdn` |
| `sero pkg update [alias...]` | Bump semver deps to latest compatible tag in same major series and sync |
| `sero pkg list` | Print active package, dependency graph, and `replace` overrides offline |

### Installing Executables (`sero install` / `sero uninstall`)

Packages with a root `main.sr` entrypoint can be installed globally into `~/.local/bin`:

```bash
sero install https://github.com/alice/sero-chore@v0.1.0  # install tagged release
sero install github.com/alice/sero-chore@latest          # install latest semver tag (or HEAD)
sero install .                                           # snapshot & install current local package
sero install . --name mytool                             # override installed command name
sero uninstall chore                                     # remove Sero-managed executable and bundle
```

- Command name defaults to the package's `name` in `pkg.xdn` (overridable with `--name`).
- Remote installs resolve MVS transitive dependencies into `$SERO_CACHE/pkg` and store verified metadata + `pkg.lock.xdn` under `~/.local/share/sero/apps/<name>/`.
- Local installs (`sero install .`) snapshot the package (and any local `:path`/`replace` dependencies) into `~/.local/share/sero/apps/<name>/` so installed commands stay self-contained and strictly offline from any directory.
- When an installed command is run inside a project whose `pkg.xdn` declares the same canonical package (in `deps`, `dev_deps`, or as the root package), it automatically delegates to the project's pinned version and `PackageGraph` (including `dev_deps`); otherwise it runs the globally installed bundle.
- `sero uninstall <name>` verifies the Sero-managed launcher header before deleting anything so it cannot remove unrelated executables in `~/.local/bin`.

---

## Visibility, Type Identity & Coherence

- **`internal/` visibility:** Any module path containing an `internal` segment (`internal/wire`, `http/internal/parse`) can only be imported within the same package.
- **Canonical type identity:** Nominal `struct`, `type`, `enum`, and `protocol` types carry their defining package and module identity, so `pkg_a/User` and `pkg_b/User` never collide.
- **Inherent `impl Type` ownership:** Inherent `impl Type` blocks are allowed only in the package that defines `Type`.
- **Protocol orphan rule:** `impl Proto Type` is allowed only when either `Proto` or at least one target nominal/enum type is defined in the current package.
