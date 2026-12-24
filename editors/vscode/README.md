# Sero for VS Code (Cursor / VSCodium)

Official VS Code extension for **Sero** (`.sr`) and **XDN** (`.xdn`) powered by the built-in `sero lsp` language server.

## Features

- Zero-latency TextMate syntax highlighting for `.sr` and `.xdn` (`pkg.xdn`, `pkg.lock.xdn`)
- Full LSP 3.17 semantic highlighting, live multi-error diagnostics, hover with `;;` Markdown docs, go-to-definition (including `core/*` stdlib), completion (`.`, `/`, `:`, `import`), signature help, document symbols, document highlight, inferred-type inlay hints, find references, and workspace-wide rename
- Automatic `sero` binary discovery (`sero.server.path` -> `PATH` -> workspace `./sero` -> globalStorage) with optional SHA-256 verified download from GitHub Releases (`sero-lang/sero`)
- Default 4-space indentation settings for `[sero]` and `[xdn]`

## Development

```bash
cd editors/vscode
npm install
npm run compile
npm test
```

Press **F5** in VS Code with `editors/vscode` open to launch an Extension Development Host, or package a local `.vsix` with `npx @vscode/vsce package`.
