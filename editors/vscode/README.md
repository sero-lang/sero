# Sero for VS Code (Cursor / VSCodium)

Official VS Code extension for **Sero** (`.sr`) and **XDN** (`.xdn`) powered by the built-in `sero lsp` language server.

## Features

- Zero-latency TextMate syntax highlighting for `.sr` and `.xdn` (`pkg.xdn`, `pkg.lock.xdn`)
- Full LSP 3.17 semantic highlighting, live multi-error diagnostics, hover with `;;` Markdown docs, go-to-definition (including `core/*` stdlib), completion (`.`, `/`, `:`, `import`), signature help, document symbols, document highlight, inferred-type inlay hints, find references, and workspace-wide rename
- Automatic `sero` binary discovery (`sero.server.path` -> `PATH` -> workspace `./sero` -> globalStorage) with optional SHA-256 verified download from GitHub Releases (`sero-lang/sero`)
- Default 4-space indentation settings for `[sero]` and `[xdn]`

## Install Locally (from Source)

Until the extension is published to the VS Code Marketplace and Open VSX, you can package and install it locally:

```bash
cd editors/vscode
npm ci
npm test

# Verify the exact file list going into the .vsix
npx @vscode/vsce ls

# Package sero-0.1.0.vsix
npx @vscode/vsce package

# Install locally into VS Code (or `cursor --install-extension ...`) to smoke test
code --install-extension sero-0.1.0.vsix
```

## Development

```bash
cd editors/vscode
npm install
npm run compile
npm test
```

Press **F5** in VS Code with `editors/vscode` open to launch an Extension Development Host.
