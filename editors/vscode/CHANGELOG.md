# Changelog

All notable changes to the Sero VS Code extension will be documented in this file.

## [0.1.1]

### Changed
- Updated XDN TextMate grammar (`pkg.xdn`) to remove the deprecated `main` section keyword.
- Added website, GitHub, Getting Started, and Issues links to the extension README.

## [0.1.0]

### Added
- TextMate syntax highlighting for Sero (`.sr`) and XDN (`.xdn`, including `pkg.xdn` and `pkg.lock.xdn`).
- Language configuration with 4-space indentation defaults and block-opening indentation rules for `[sero]` and `[xdn]`.
- LSP client (`vscode-languageclient`) launching `sero lsp --stdio` with semantic highlighting, live diagnostics, hover docs, go-to-definition, completion, signature help, document symbols, inlay hints, find references, and workspace-wide rename.
- Automatic `sero` binary resolution (`sero.server.path` -> `PATH` -> workspace `./sero` -> globalStorage) with SHA-256 verified downloads from GitHub Releases (`sero-lang/sero`).
- Commands `Sero: Restart Language Server` and `Sero: Download Latest Language Server Binary`.
