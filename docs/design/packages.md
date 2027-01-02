# Sero Package Management & Module Resolution Design

**Status:** Implemented (Stages 1–4 complete).

This document specifies Sero's package system (`pkg.xdn` / `pkg.lock.xdn`), git-backed dependency distribution, Minimal Version Selection (MVS), offline-first execution, import/relative-module resolution, package-scoped visibility and protocol coherence, and the `sero pkg` CLI. It supersedes the earlier `lm.mod` / `lm.sum` sketch in [web-core.md](web-core.md).

---

## Goals & Non-Goals

### Goals
- **Decentralized git-backed packages:** Distribute libraries and apps directly via git repositories and semver tags with no central package registry required.
- **Native XDN (Expressive Data Notation) manifests:** Express `pkg.xdn` and `pkg.lock.xdn` using Sero's own indented AST syntax parsed as pure data (never evaluated), avoiding a second config language or third-party parser dependency and keeping manifests natively readable by `core/parser`.
- **Deterministic, single-version graphs:** Use Go-style Minimal Version Selection (MVS) so every canonical package resolves to a single version across the dependency graph, preserving unified nominal type identity and protocol coherence.
- **Strictly offline execution:** `sero run`, `sero test`, and the REPL never hit the network or mutate `pkg.lock.xdn`; network fetches happen exclusively through explicit `sero pkg` commands.
- **Ergonomic imports & zero-config scripts:** Clean `<dir>` default module bindings (`import web/router` binds `router`), explicit file-relative imports (`import "./utils"`), and full backward compatibility for standalone `#!/usr/bin/env sero` scripts with no `pkg.xdn`.
- **Sound cross-package types & protocols:** Package-qualified canonical type keys, Go-style `internal/` visibility, and Rust-style package-level ownership & orphan rules.

### Non-Goals (v1)
- Central package registry / index server.
- Multiple independent packages inside a single git repository (v1 assumes 1 package per git repo root; monorepo sub-packages may be added later).
- Multi-version diamond coexistence (npm/Cargo style).
- Custom build scripts or arbitrary code execution inside manifests.

*(Note: Global executable installation into `~/.local/bin` was subsequently implemented via `sero install` / `sero uninstall` with self-contained app bundles in `~/.local/share/sero/apps/<name>/`.)*

---

## Core Design Decisions

### 1. Manifest (`pkg.xdn`) & Lockfile (`pkg.lock.xdn`) as Pure XDN Data

Both `pkg.xdn` and `pkg.lock.xdn` use **XDN** (*Expressive Data Notation*, `.xdn`), parsed directly by `parser.NewParser` as **pure AST data — never evaluated**. Using `.xdn` instead of `.sr` ensures `LoadModule` never mistakes a package manifest for a root-level module source file while giving editors one consistent data format with full support for Sero symbols, strings, numbers, booleans, keywords, vectors, structs, and `;` comments.

#### `pkg.xdn` Schema
Indented top-level forms (zero outer braces):

```lisp
name "my_web_app"
uri "https://github.com/alice/my_web_app"

deps
    web  {:git "github.com/bob/sero-web" :version "v0.2.1"}
    pg   {:git "github.com/carol/sero-pg" :rev "a1b2c3d4e5f6"}
    util {:path "../util"}

dev_deps
    mock {:git "github.com/dave/sero-mock" :version "v0.1.0"}

replace
    ; Direct dep by alias -> local checkout (string shorthand or {:path ...})
    web "../sero-web"
    ; Transitive dep by canonical path or https:// URI -> local checkout
    "https://github.com/carol/sero-util" {:path "../sero-util"}
    ; Or override an upstream dep with a git fork
    ; "github.com/carol/sero-util" {:git "github.com/alice/sero-util-fork" :rev "9876543"}
```

Rules:
- **`name "<id>"` (required):** Short package name (`[a-zA-Z_][a-zA-Z0-9_-]*`, excluding `core`/`Nil`/`true`/`false`). Used as the default import alias when registered via `sero pkg add <target>`, the self-package import name for `<pkgRoot>/src/`, and the default command name when installed via `sero install`.
- **`uri "https://..."` (optional):** Canonical `https://` web URL for published packages (e.g. `"https://github.com/alice/my_web_app"`). Omitted for local-only packages, whose canonical ID defaults to `name`.
- **Convention-based layout (`src/` + root `main.sr`):**
  - `<pkgRoot>/src/` is the library source root (`import <alias>` loads `<dep>/src/`, `import <alias>/<sub>` loads `<dep>/src/<sub>/`; inside the package, `import <name>` loads `src/` and `import <sub>` / `import <name>/<sub>` loads `src/<sub>/`).
  - `<pkgRoot>/main.sr` is the default executable entrypoint for `sero run` / `sero run -- [args...]`, `sero run <alias> [args...]`, and `sero install` (runtime `deps` + own `src/` only).
  - Any `*_test.sr` file anywhere and any `.sr` file outside `src/` other than `<pkgRoot>/main.sr` (such as root `chores.sr` or `scripts/*.sr`) runs/analyzes as an isolated dev file with `deps` + `dev_deps` + own `src/`.
- **`deps` (optional):** Declares direct runtime dependencies as `<alias> <spec>` entries:
  - **Tagged semver git dependency:** `{:git "<repo>" :version "vX.Y.Z"}`
  - **Pinned commit git dependency:** `{:git "<repo>" :rev "<commit-sha>"}`
  - **Local path dependency:** `{:path "<dir>"}` — permitted only in local packages (root package or locally replaced/path-linked packages); **rejected** in remote/cached packages so published dependencies cannot read arbitrary host paths.
  - `<alias>` must be a valid single-segment Sero symbol (no `/`, no `.`), must not be `core`, must be unique across `deps` + `dev_deps`, and must not collide with a local directory name under `<pkgRoot>/src/<alias>`.
- **`dev_deps` (optional):** Same entry format as `deps`. Active only in the **root** package for `*_test.sr`, the interactive REPL, dev scripts outside `src/` (other than root `main.sr`), and project tool invocations (`sero run <alias>` / delegated `sero install` apps); never propagated transitively to downstream consumers.
- **`replace` (optional, root package only):** Ignored (or warned) when encountered in transitive dependencies so dependencies cannot hijack the host filesystem or redirect unrelated packages.
  - Key may be either a **direct dependency alias** (symbol, e.g. `web`, resolving to that dep's canonical path) or a **canonical package path** (string, e.g. `"github.com/carol/sero-util"` — works for both direct and transitive dependencies).
  - Target may be a local path string shorthand (`"../sero-web"`), `{:path "../sero-web"}`, or a git replacement (`{:git "<fork-repo>" :version "v..." | :rev "<sha>"}`).

#### `pkg.lock.xdn` Schema
Machine-maintained pure XDN file committed to version control for reproducible builds and tamper detection:

```lisp
lock_version 1

packages
    pkg {
        :name "github.com/bob/sero-web"
        :version "v0.2.1"
        :git "https://github.com/bob/sero-web.git"
        :rev "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b"
        :sha256 "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
    }
    pkg {
        :name "github.com/carol/sero-pg"
        :git "https://github.com/carol/sero-pg.git"
        :rev "a1b2c3d4e5f6789012345678901234567890abcd"
        :sha256 "2c26b46b68ffc68ff99b453c1d30413413422d706483bfa0f98a5e886266e7ae"
    }
```

- Records every resolved direct and transitive remote git package (including `dev_deps` and git `replace` targets).
- `:sha256` hashes the canonical, sorted, `.git`-stripped materialized file tree (paths + file modes + contents).
- Projects with **zero remote git dependencies** (e.g. standalone apps or local `:path`-only workspaces) do not require a `pkg.lock.xdn` file.

---

### 2. Import Syntax, Default Module Binding & Relative Modules

#### Default Binding = Final Path Segment
Unaliased `import` binds the **final path segment (directory name)** into the current lexical scope:
- `import web` → binds `web` (`web/App`)
- `import web/router` → binds `router` (`router/get`, `router/Router`)
- `import core/os` → binds `os` (`os/args`)
- Explicit aliases (`import web/router r`) and selective imports (`import web/router [get post]`) continue to work unchanged.
- **Collision handling:** Re-importing the exact same canonical module under the same binding name (e.g. sibling `.sr` files in a multi-file module sharing one lexical env) is idempotent. Binding two *different* modules to the same short name in one scope (e.g. `import core/parser` followed by `import web/parser`) is a compile-time error instructing the caller to add an explicit alias.

#### Bare Import Resolution (Caller-Scoped)
Every `import` resolves relative to the **importing file's package context**, never a global flat namespace:
1. **`core` / `core/...`:** Reserved for the standard library. Always loads from embedded `core.FS` at runtime (`sero lsp` uses on-disk `core/` when `core/embed.go` is present).
2. **Dependency alias match:** If the first path segment matches an alias in the importing package's `deps` (or `dev_deps` in root tests, REPL, dev files outside `src/`, or project tool invocations), resolve `<dep>/src/` (or `<dep>/src/<subpath>/`). If `<pkgRoot>/src/<alias>` also exists locally, fail with an explicit ambiguity error.
3. **Self-package & local library module:** `import <name>` resolves to `<pkgRoot>/src/`; `import <name>/<sub>` or `import <sub>` resolves to `<pkgRoot>/src/<sub>/`.
4. **Standalone script fallback (no `pkg.xdn`):** When no `pkg.xdn` is found walking up from the running script/file, resolve bare imports relative to `ProcessContext.ScriptDir` (symlink-resolved) and `os.Getwd()`, preserving existing standalone script behavior.

#### Explicit File-Relative Imports
Because `.` is reserved for dot-selectors in Sero's lexer (`x.fn` → `(. x fn)`), explicit file-relative imports use **quoted string paths** — requiring zero lexer/parser changes:

```lisp
import "./utils"             ; binds `utils` from <current-file-dir>/utils
import "../shared" s         ; binds `s` from <parent-dir>/shared
import "./helpers" [fmt_err] ; selective import
```

- Always resolved relative to the **importing file's directory**.
- Default binding is the final directory segment (`utils`, `shared`).
- Inside a remote/cached package, relative paths that escape the package root directory are rejected statically.
- Resolves to the same canonical module cache key as package-root imports so a module is never loaded twice under two identities.

---

### 3. Project Root Discovery, Entrypoints & `core/` Override

- **Replace `GetProjectRoot()`'s `main.go` heuristic (`evaluator/module.go`):**
  - `sero run <file.sr>`, `sero test`, and `sero` (REPL) walk up from the target file's directory (or `cwd`) looking for `pkg.xdn`.
  - If `pkg.xdn` is found, that directory is the active root package.
  - If no `pkg.xdn` exists up to the filesystem root, run in standalone mode (script-dir / `cwd` fallback).
- **Self-contained embedded `core/` at runtime:**
  - Runtime evaluation always loads `core/...` from the binary's compiled-in embedded `core.FS` (`core/embed.go`), so compiled binaries (including downstream tools like `chore`) never accidentally pick up mismatched on-disk `core/*.sr` files from `cwd`, while `go run`/`go test` automatically re-embed local `core/*.sr` during interpreter development.
  - LSP workspace tooling walks up from the open workspace root for `core/embed.go` so Go-to-Definition inside the Sero repo opens editable `core/*.sr` files; user repositories containing a Go `main.go` never hijack project root or `core/` discovery.
- **`sero run` entrypoints:**
  - `sero run <file.sr> [args...]` runs `<file.sr>` verbatim (with `dev_deps` enabled automatically for `*_test.sr` and dev files outside `src/` other than root `main.sr`).
  - `sero run <alias> [args...]` resolves a direct `deps`/`dev_deps` alias (or root package name) from the nearest `pkg.xdn` and runs its root `main.sr` within the project's `PackageGraph` (including `dev_deps`).
  - `sero run` or `sero run -- [args...]` finds the nearest `pkg.xdn` and executes `<pkgRoot>/main.sr` with `[args...]` (`deps` + own `src/` only). Errors clearly if no `pkg.xdn` or root `main.sr` exists.

---

### 4. Version Resolution (MVS), Git Fetching, Cache & Strictly Offline Runtime

#### Go-Style Minimal Version Selection (MVS)
- Every dependency declares a concrete minimum semver tag (`"v0.2.1"`) or pinned commit (`:rev`).
- Across the entire transitive dependency graph (root `deps` + root `dev_deps` + transitive `deps`, honoring root `replace` overrides), each canonical package path resolves to **one** version:
  - Among semver tags sharing the same major version (`v0.x` treated as one series during pre-1.0 development, `v1.x` as major 1, etc.), MVS picks the **highest** requested version.
  - Incompatible major versions (e.g. `v1.2.0` vs `v2.0.0`) are rejected unless separated by major-version suffix in the canonical path (e.g. `github.com/org/pkg/v2`).
  - If two packages request incompatible `:rev` pins (or mix `:rev` and `:version`) for the same canonical package without a root `pkg.xdn` entry/override resolving it, report a clear conflict error.
- Package dependency cycles (`pkgA -> pkgB -> pkgA`) and module import cycles (`modA -> modB -> modA`) are detected explicitly and reported as errors (fixing the current `moduleInFlight` single-goroutine deadlock in [`evaluator/module.go`](../../evaluator/module.go)).

#### Git Transport & Global Immutable Cache
- **Transport:** Shell out to the system `git` CLI (`git ls-remote`, shallow `git fetch --depth 1` / checkout).
  - Automatically inherits HTTPS, SSH (`~/.ssh`, `ssh-agent`), `.gitconfig` (`url.*.insteadOf`), private repo credentials, proxies, and `file://` URLs (ideal for offline/hermetic integration tests).
  - Schemeless Go-style paths like `"github.com/bob/sero-web"` default to `"https://github.com/bob/sero-web.git"`; explicit `https://`, `ssh://`, `git@...`, and `file://` URLs are passed through directly.
- **Global cache layout:**
  - Root directory: `$SERO_CACHE/pkg` if `SERO_CACHE` is set, else `<os.UserCacheDir()>/sero/pkg` (e.g. `~/.cache/sero/pkg` on Linux, `~/Library/Caches/sero/pkg` on macOS).
  - Materialized immutable trees stored at `<cache>/<sanitized-canonical-path>@<version-or-rev>/` with `.git/` stripped so contents are deterministic and hashable.
  - Written atomically via a temp directory + rename (and read-only permissions where supported) so interrupted downloads never corrupt the cache.

#### Strictly Offline `run` / `test` / REPL
- `sero run`, `sero test`, and the REPL **never** invoke `git` or touch the network, and **never** modify `pkg.xdn` or `pkg.lock.xdn`.
- Before evaluating any project with remote git dependencies, the loader validates:
  1. `pkg.lock.xdn` exists and satisfies every remote dependency declared in `pkg.xdn` (accounting for active `replace` overrides).
  2. Every required locked package exists in the local cache and its directory SHA-256 matches `pkg.lock.xdn` (cached per run/process for speed).
  3. On any mismatch, missing lockfile, or missing cached tree, fail immediately with a clear diagnostic telling the user to run `sero pkg sync`.

---

### 5. Language, Type System & Runtime Invariants

#### Go-Style `internal/` Module Visibility
- Any module path containing an `internal` segment (e.g. `internal`, `internal/wire`, `http/internal/parse`) may **only** be imported by files belonging to the **same package** (same canonical package root).
- Attempting to import `web/internal/parse` from outside `web` fails statically in Phase 1/2 with a clear visibility error.

#### Canonical Module Identity & Caching
- Refactor `LoadModule` in [`evaluator/module.go`](../../evaluator/module.go) and `typechecker.ModuleLoader` to accept caller context (active package graph, importing package, importing file dir, and cycle stack).
- Cache loaded `*ast.Module` instances by **canonical module key** (e.g. `core/os`, `<canonical-pkg>@<rev>/<submod>`, or cleaned absolute path for local/standalone modules) — never by raw alias string — so two packages using different aliases for the same dependency share one `*ast.Module` instance, and two packages using the same alias for different dependencies never collide.
- Attach `PackageID` and `ModuleKey` onto `*ast.Module`, `*ast.NominalDef`, `*ast.EnumDef`, and `*ast.Protocol`.

#### Package-Qualified Canonical Type Keys
- Update [`ast.TypeKey`](../../ast/type_key.go) so `NominalType`, `EnumType`, and `Protocol` include their defining canonical module key when non-empty (e.g. `Nominal:<moduleKey>::User`, `Enum:<moduleKey>::Error`, `Protocol:<moduleKey>::Encoder`), while keeping `ast.TypeName` concise for diagnostics (qualifying only when disambiguating).
- Guarantees that `pkgA/User` and `pkgB/User` never collide in `Eq`, `ToStr`, `Protocol.ExactTypes`, or lowered `*ast.ResolvedRef` nodes.

#### Rust-Style Package Ownership & Orphan Rules
- **Inherent `impl Type` ([`typechecker/inherent_impl.go`](../../typechecker/inherent_impl.go)):** Allowed only when the nominal `struct`/`type`/`enum` is defined in the **current package**. External packages cannot monkey-patch inherent methods onto another package's types.
- **Protocol `impl Proto Type` ([`typechecker/impl.go`](../../typechecker/impl.go)):** Allowed only when **either** `Proto` **or** at least one target nominal/enum `Type` in the impl head is defined in the **current package** (built-in types like `Int`/`Vec`/`List` belong to the prelude/`core` package, so `impl ExternalProto Int` is rejected outside `ExternalProto`'s package; wrap in a nominal `type` instead).
- Standalone scripts/tests without `pkg.xdn` act as their own root package, and `*_test.sr` files inside a package belong to that package, so all existing tests and `core/` impls continue to pass unchanged.

---

### 6. CLI Surface (`sero pkg <cmd>`)

Add a single `pkg` subcommand to [`main.go`](../../main.go) backed by a dedicated Go `pkgmgr/` package:

| Command | Behavior |
|---|---|
| `sero pkg init [name] [--uri <https://...>]` | Creates a starter `pkg.xdn` in the current directory (defaults `name` to directory basename or URI segment). |
| `sero pkg add [alias] <target> [--dev] [--path <dir>]` | Adds/updates a dependency in `pkg.xdn` (`<repo>`, `<repo>@latest`, `<repo>@v0.2.1`, `<repo>@<sha>`, or `--path ../dir`), resolves MVS, fetches into cache, and updates `pkg.lock.xdn`. When `alias` is omitted, uses the target package's `name`. When no version/rev is given for a git repo, resolves the latest semver tag (or HEAD commit if untagged). |
| `sero pkg remove <alias>` | Removes `<alias>` from `deps`/`dev_deps` (and any alias-keyed `replace`), prunes unused entries from `pkg.lock.xdn`. |
| `sero pkg sync` | Reads `pkg.xdn`, resolves MVS across direct + transitive deps (applying root `replace`), fetches any missing packages into cache, verifies SHA-256 hashes, and writes/updates `pkg.lock.xdn`. |
| `sero pkg update [alias...]` | Queries remote tags for the specified aliases (or all git deps if omitted), updates `pkg.xdn` to the latest compatible semver tags, re-runs MVS, fetches, and updates `pkg.lock.xdn`. |
| `sero pkg list` | Prints the active package, resolved dependency graph (versions/commits), and any active `replace` overrides. |
| `sero install <target> [--name <cmd>]` | Installs a local (`.`) or remote (`<repo>[@latest\|@version\|@rev]`) package declaring `main` into `~/.local/bin/<cmd>` with an offline-verified bundle in `~/.local/share/sero/apps/<cmd>/`. |
| `sero uninstall <name>` | Verifies the Sero-managed launcher header and removes `~/.local/bin/<name>` and its app bundle. |

---

## Staged Implementation Plan

Each stage keeps `lake check` (`gofmt` + `go vet` + `go test ./...` + `sero test`) green:

1. **Stage 1 — XDN Manifest/Lockfile Parser & Package Graph (`pkgmgr/`):**
   - Pure-AST XDN parser, validator, and formatter for `pkg.xdn` and `pkg.lock.xdn` (reusing `parser/`).
   - Project root discovery (`pkg.xdn` walk-up) and `core/` disk-override decoupling (`core/embed.go` / `SERO_CORE_DIR`, removing the `main.go` heuristic).
   - Dependency graph builder, semver parsing/comparison, MVS resolver, `replace` handling, and cycle detection.

2. **Stage 2 — Caller-Scoped Module Loader, Relative Imports & Default Bindings (`ast/`, `evaluator/`, `typechecker/`):**
   - Update `import` default binding to the final path segment (`import web/router` → `router`), with duplicate-binding collision checks for distinct modules.
   - Add quoted file-relative imports (`import "./utils"`, `import "../shared"`) with package-root escape prevention for remote packages.
   - Refactor `evaluator.LoadModule` and `typechecker.ModuleLoader` to pass caller package/file context, enforce Go-style `internal/` visibility, cache by canonical module ID, and detect module import cycles cleanly.
   - Wire `runner/` (`sero run` + `main` entrypoint), `testrunner/` (`dev_deps`), and `repl/` to the strictly offline package loader.

3. **Stage 3 — Type Identity & Cross-Package Protocol Coherence (`ast/`, `typechecker/`):**
   - Stamp `PackageID` / `ModuleKey` onto `Module`, `NominalDef`, `EnumDef`, and `Protocol`.
   - Qualify `ast.TypeKey` for nominal types, enums, and protocols so cross-package same-name types never collide.
   - Enforce Rust-style package ownership on inherent `impl Type` and orphan rules on protocol `impl Proto Type`.

4. **Stage 4 — Git Fetcher, Global Cache, SHA-256 Verification & `sero pkg` CLI (`pkgmgr/`, `main.go`):**
   - System `git` fetcher (`ls-remote`, shallow fetch/checkout, `.git` stripping, atomic cache materialization into `<UserCacheDir>/sero/pkg` / `$SERO_CACHE`).
   - Deterministic directory-tree SHA-256 hashing and offline lockfile verification in `sero run` / `sero test` / REPL.
   - Implement `sero pkg init`, `add`, `remove`, `sync`, `update`, and `list`, with end-to-end tests using local bare `file://` git repositories (no internet required for CI).
   - Update [docs/lang/09-modules.md](../lang/09-modules.md) and [readme.md](../../readme.md).
