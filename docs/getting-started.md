# Getting Started

> **Status: Alpha** — Sero's syntax, standard library, and CLI APIs are not yet stable and may change in breaking ways between alpha releases (`v0.x.y-alpha.N`).

Sero compiles into a single self-contained Go binary with all `core/*` standard library modules embedded inside it.

> **Supported platforms:** Linux and macOS (`amd64`/`arm64`). Windows is not yet supported.

## Install

### Quick install script (Linux & macOS)

Download, SHA-256 verify, and install the latest published binary (including alpha releases) to `~/.local/bin/sero` (no `sudo` required; downloading via `curl` avoids macOS browser quarantine prompts):

```bash
curl -fsSL https://raw.githubusercontent.com/sero-lang/sero/main/install.sh | sh
```

Optional overrides:

```bash
# Choose a custom install directory (still installs the latest release)
curl -fsSL https://raw.githubusercontent.com/sero-lang/sero/main/install.sh | \
  SERO_INSTALL_DIR="$HOME/bin" sh

# Pin a specific release tag
curl -fsSL https://raw.githubusercontent.com/sero-lang/sero/main/install.sh | \
  SERO_VERSION=<tag> sh
```

### Manual prebuilt archives (Linux & macOS)

Download the archive for your OS and architecture (`linux`/`darwin`, `amd64`/`arm64`) from the [GitHub Releases](https://github.com/sero-lang/sero/releases) page, extract `sero`, and place it on your `PATH`:

```bash
tar -xzf sero_<version>_<os>_<arch>.tar.gz
chmod +x sero
mv sero ~/.local/bin/sero
```

On macOS, prebuilt alpha binaries are ad-hoc signed (not Apple-notarized). If downloaded through a web browser (rather than `curl`), clear the quarantine attribute before running:

```bash
xattr -d com.apple.quarantine ~/.local/bin/sero
```

### Build from source (Go 1.24+)

```bash
# Install directly onto PATH ($(go env GOPATH)/bin)
go install github.com/sero-lang/sero@latest

# Or, from a local checkout:
go install .

# Or build a static, stripped standalone binary
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o ~/.local/bin/sero .

# Cross-compile for another OS/arch
GOOS=linux  GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o dist/sero-linux-amd64 .
GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o dist/sero-darwin-arm64 .
```

Verify from outside the repo:

```bash
cd /tmp && sero --version && sero --help
```

## CLI Commands

```bash
sero                              # start the interactive multi-line REPL
sero script.sr arg1 arg2          # execute a script directly (supports #!/usr/bin/env sero)
sero run [file.sr|alias] [args...] # execute a file, pkg.xdn dep tool, or root main.sr
sero run -- --port 8080           # pass flags directly to root main.sr
sero test [-v] [-run re] [paths]  # discover and run *_test.sr suites
sero pkg <cmd> [args...]          # init | add | remove | sync | update | list
sero install <target> [--name c]  # install a Sero package executable into ~/.local/bin
sero uninstall <name>             # remove a Sero-installed executable from ~/.local/bin
sero lsp [--stdio] [--log <file>] # start the Language Server Protocol (LSP) server
sero version                      # print version and build metadata
```

## Interactive REPL

Run `sero` with no arguments for a multi-line terminal REPL:

- **4-space auto-indentation** with cumulative line prompts (`[1] `, `[2] `, ...) matching diagnostic `line:col` numbers.
- **Top-level redefinition:** unlike `.sr` files, the REPL lets you redefine `def`, `defn`, `struct`, `enum`, `type`, `alias`, `protocol`, and `impl` interactively (and rolls back cleanly if an expression fails type-checking).
- **Universal prelude:** `print`, `println`, `eprint`, `eprintln`, `dbg`, `cond`, `->`, `->>`, `and`, `or`, `derive`, `format`, `try`, `Empty`, `Option`, `Result`, `Eq`, and `ToStr` are available immediately — the same prelude loaded into every `.sr` file.

## Standalone Executable Scripts

Make any `.sr` file directly executable with a shebang:

```sero
#!/usr/bin/env sero
import core/cli [parse_args]
import core/os [args]

def {:args pos :flags fl} (parse_args (args))
println (format "args={} verbose={}" pos (fl.has? "v"))
```

```bash
chmod +x hello.sr
./hello.sr world -v
```

> **Tip:** `core/` is embedded directly inside the `sero` binary via `core/embed.go`, so standalone scripts and compiled binaries run self-contained from any directory.

## Your First Package

```bash
mkdir my_app && cd my_app
sero pkg init my_app --uri https://github.com/alice/my_app
```

Put library modules in `src/` and add a root `main.sr` entrypoint (plus `*_test.sr` tests), then run or install it into `~/.local/bin`:

```bash
sero run
sero test -v
sero install .
```

See [9. Modules & Packages](lang/09-modules.md) for `pkg.xdn`, git dependencies, `sero install`, and offline lockfile verification.

## Editor Support & LSP (`sero lsp`)

Sero ships with a built-in LSP 3.17 language server (`sero lsp`) providing live diagnostics, semantic highlighting, hover (`;;` docs & inferred types), go-to-definition (including `core/*` stdlib), completion (`.`, `/`, `:`, `import`), signature help, document symbols, document highlight, inferred-type inlay hints, find references, and workspace-wide rename for `.sr` and `.xdn` files.

- **VS Code / Cursor / VSCodium:** see [`editors/vscode/README.md`](https://github.com/sero-lang/sero/blob/main/editors/vscode/README.md)
- **Neovim:** see [`editors/neovim/README.md`](https://github.com/sero-lang/sero/blob/main/editors/neovim/README.md)
- **Helix:** see [`editors/helix/languages.toml`](https://github.com/sero-lang/sero/blob/main/editors/helix/languages.toml)
- **Zed:** see [`editors/zed/README.md`](https://github.com/sero-lang/sero/blob/main/editors/zed/README.md)
- **Emacs:** see [`editors/emacs/README.md`](https://github.com/sero-lang/sero/blob/main/editors/emacs/README.md)
