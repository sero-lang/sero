// Package workspace manages open-document overlays, pkg.xdn project roots,
// read-only embedded core/* stdlib materialization, isolated pure Phase 1 + Phase 2
// directory-module analysis, XDN manifest/lockfile validation, and the per-file /
// workspace-wide semantic symbol index backing `sero lsp`.
//
// File map:
//
//	doc.go           package overview and file map
//	core_cache.go    on-disk core/ detection & read-only embedded core.FS materialization
//	xdn.go           pkg.xdn / pkg.lock.xdn / *.xdn diagnostics and semantic tokenization
//	index.go         SymbolID canonicalization, FileIndex, CheckObserver collector, position queries
//	analyzer.go      pure sandboxed Phase 1 + Phase 2 analysis of directory modules, tests, and scripts
//	workspace.go     VFS overlays, isolated module cache, dependency invalidation, workspace scanner
//	workspace_test.go unit tests for pure macro sandbox, overlays, directory modules, core cache, and XDN
package workspace
