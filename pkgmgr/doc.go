// Package pkgmgr implements Sero's package manifest (pkg.xdn), lockfile
// (pkg.lock.xdn), installed app metadata (app.xdn), project/core root discovery,
// semver parsing, Go-style Minimal Version Selection (MVS) dependency graph
// resolution, git-backed fetching into the global immutable cache, deterministic
// tree SHA-256 verification, strictly offline lockfile enforcement, the
// `sero pkg` CLI, and `sero install` / `sero uninstall`.
//
// Manifests, lockfiles, and app metadata use XDN (Expressive Data Notation, .xdn),
// parsed directly by parser.NewParser as pure AST data without evaluation.
//
// File map:
//
//	doc.go            package overview and file map
//	root.go           FindPackageRoot, FindCoreDiskDir, PackageSrcDir/MainFile/IsDevScopeFile layout helpers, CacheRoot, BinDir, AppsRoot, name/URI/git URL validation & canonical path helpers
//	semver.go         Semver parsing/comparison, commit rev & SHA-256 validation
//	xdn.go            shared XDN parser wrapper, location errors, and string formatting helpers
//	manifest.go       Manifest/DepSpec/ReplaceRule types, XDN parser, validator, canonical formatter
//	lockfile.go       Lockfile/LockedPackage types, XDN parser, validator, canonical formatter
//	app.go            AppManifest (app.xdn) XDN parser/formatter and LoadInstalledAppOffline verification
//	graph.go          ResolveGraph: fixed-point MVS traversal and PackageGraph assembly
//	mvs.go            replace table, root rev pins, selection merging, and package cycle detection
//	hash.go           HashDir: deterministic canonical tree SHA-256 digest (skips .git)
//	git.go            GitFetcher: system git ls-remote/fetch/checkout, .git stripping, atomic cache materialization
//	offline.go        OfflineManifestSource: strictly offline pkg.lock.xdn + cached tree SHA-256 verification
//	sync.go           SyncProject / syncManifest, atomic pkg.xdn and pkg.lock.xdn writers
//	cli.go            RunCLI / RunCLIInDir: sero pkg init/add/remove/sync/update/list
//	install.go        Install, Uninstall, and sero install/uninstall CLI
//	install_bundle.go Local package graph snapshotting, lockfile collection, atomic bundle commit, and launcher generation
//	root_test.go      tests for root discovery, core override, cache root, name/URI validation, URL canonicalization
//	semver_test.go    tests for semver parsing, precedence, major-series compatibility, rev/sha checks
//	manifest_test.go  tests for pkg.xdn parsing, validation, local dir collisions, formatter round-trips
//	lockfile_test.go  tests for pkg.lock.xdn parsing, validation, formatter round-trips
//	graph_test.go     tests for MVS diamonds, upgrades/pruning, major/rev conflicts, replace, :path, dev_deps, cycles
//	git_e2e_test.go   hermetic end-to-end tests using local bare file:// git repos (hash, fetch, sync, update, offline, CLI)
//	install_test.go   tests for app.xdn, remote & local sero install/uninstall, snapshotting, and safety guards
package pkgmgr
