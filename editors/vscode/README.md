# Sero for VS Code

Official VS Code extension for **Sero** (`.sr`) and **XDN** (`.xdn`) powered by the built-in `sero lsp` language server.

**[Website](https://sero-lang.github.io/sero/)** · **[GitHub](https://github.com/sero-lang/sero)** · **[Getting Started](https://sero-lang.github.io/sero/getting-started)** · **[Issues](https://github.com/sero-lang/sero/issues)**

## Features

- Zero-latency TextMate syntax highlighting for `.sr` and `.xdn` (`pkg.xdn`, `pkg.lock.xdn`)
- Full LSP 3.17 semantic highlighting, live multi-error diagnostics, hover with `;;` Markdown docs, go-to-definition (including `core/*` stdlib), completion (`.`, `/`, `:`, `import`), signature help, document symbols, document highlight, inferred-type inlay hints, find references, and workspace-wide rename
- Automatic `sero` binary discovery (`sero.server.path` -> `PATH` -> workspace `./sero` -> globalStorage) with optional SHA-256 verified download from GitHub Releases (`sero-lang/sero`)
- Default 4-space indentation settings for `[sero]` and `[xdn]`

## Install

Install from the [Visual Studio Code Marketplace](https://marketplace.visualstudio.com/items?itemName=surensth.sero) or via the CLI:

```bash
code --install-extension surensth.sero
```

## Install Locally (from Source)

To package and install a local `.vsix` build directly from source:

```bash
cd editors/vscode
npm ci
npm test

# Verify the exact file list going into the .vsix
npx vsce ls

# Package into a .vsix
npx vsce package

# Install locally into VS Code (or `cursor --install-extension ...`)
code --install-extension sero-*.vsix
```

## Development

```bash
cd editors/vscode
npm install
npm run compile
npm test
```

Press **F5** in VS Code with `editors/vscode` open to launch an Extension Development Host.
