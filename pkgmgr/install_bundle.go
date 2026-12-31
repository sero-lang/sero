package pkgmgr

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const launcherMagicHeader = "#!/bin/sh\n# sero-installed-app v1\n"

func ensureLauncherWritable(launcherPath string) error {
	info, err := os.Lstat(launcherPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("cannot inspect %s: %w", launcherPath, err)
	}
	if info.IsDir() {
		return fmt.Errorf("refusing to overwrite directory %s", launcherPath)
	}
	data, err := os.ReadFile(launcherPath)
	if err != nil {
		return fmt.Errorf("cannot inspect existing file %s: %w", launcherPath, err)
	}
	if !isSeroManagedLauncher(data) {
		return fmt.Errorf("refusing to overwrite %s: existing file is not managed by sero (use --name to pick a different command name)", launcherPath)
	}
	return nil
}

func isSeroManagedLauncher(data []byte) bool {
	return bytes.HasPrefix(data, []byte(launcherMagicHeader))
}

func collectLockedPackages(graph *PackageGraph, src *onlineManifestSource) ([]LockedPackage, error) {
	var lockedPkgs []LockedPackage
	for _, canon := range graph.Order {
		pkg := graph.Packages[canon]
		if pkg == nil || pkg.IsLocal {
			continue
		}
		key := remoteCacheKey{
			canonical: pkg.CanonicalPath,
			gitURL:    pkg.GitURL,
			version:   pkg.Version,
			rev:       strings.ToLower(pkg.Rev),
		}
		fp, ok := src.fetched[key]
		if !ok {
			for _, cand := range src.fetched {
				if cand.CanonicalPath == pkg.CanonicalPath && cand.Dir == pkg.Dir {
					fp = cand
					ok = true
					break
				}
			}
		}
		if !ok {
			return nil, fmt.Errorf("internal error: remote package %q was not fetched during install", pkg.CanonicalPath)
		}
		lockedPkgs = append(lockedPkgs, LockedPackage{
			Name:    pkg.CanonicalPath,
			Version: pkg.Version,
			Git:     fp.GitURL,
			Rev:     fp.Rev,
			SHA256:  fp.SHA256,
		})
	}
	sort.Slice(lockedPkgs, func(i, j int) bool {
		return lockedPkgs[i].Name < lockedPkgs[j].Name
	})
	return lockedPkgs, nil
}

func snapshotLocalGraph(localDir string, rootManifest *Manifest, graph *PackageGraph, stageDir string) error {
	localSubdirs := make(map[string]string)
	depIdx := 0
	for _, canon := range graph.Order {
		pkg := graph.Packages[canon]
		if pkg == nil || !pkg.IsLocal {
			continue
		}
		sub := fmt.Sprintf("dep_%d", depIdx)
		depIdx++
		localSubdirs[canon] = sub
		dst := filepath.Join(stageDir, "deps", sub)
		if err := copyPackageTree(pkg.Dir, dst, true); err != nil {
			return fmt.Errorf("cannot snapshot local dependency %q: %w", canon, err)
		}
	}

	// Rewrite manifests of snapshotted local dependencies so nested :path deps stay self-contained.
	for canon, sub := range localSubdirs {
		pkg := graph.Packages[canon]
		rewritten := *pkg.Manifest
		rewritten.DevDeps = nil
		rewritten.Replace = nil
		rewritten.Deps = make([]DepSpec, len(pkg.Manifest.Deps))
		copy(rewritten.Deps, pkg.Manifest.Deps)
		for i := range rewritten.Deps {
			if rewritten.Deps[i].Kind == DepPath {
				targetCanon := pkg.AliasToCanonical[rewritten.Deps[i].Alias]
				if targetSub, ok := localSubdirs[targetCanon]; ok {
					rewritten.Deps[i].Path = "../" + targetSub
				}
			}
		}
		if err := WriteManifest(filepath.Join(stageDir, "deps", sub), &rewritten); err != nil {
			return fmt.Errorf("cannot write snapshot manifest for %q: %w", canon, err)
		}
	}

	// Snapshot root package into <stageDir>/src and rewrite local :path deps and replace rules.
	srcDir := filepath.Join(stageDir, "src")
	if err := copyPackageTree(localDir, srcDir, true); err != nil {
		return fmt.Errorf("cannot snapshot local package %s: %w", localDir, err)
	}

	rewrittenRoot := *rootManifest
	rewrittenRoot.DevDeps = nil
	rewrittenRoot.Deps = make([]DepSpec, len(rootManifest.Deps))
	copy(rewrittenRoot.Deps, rootManifest.Deps)
	runtimeAliases := make(map[string]bool, len(rewrittenRoot.Deps))
	for i := range rewrittenRoot.Deps {
		runtimeAliases[rewrittenRoot.Deps[i].Alias] = true
		if rewrittenRoot.Deps[i].Kind == DepPath {
			targetCanon := graph.Root.AliasToCanonical[rewrittenRoot.Deps[i].Alias]
			if targetSub, ok := localSubdirs[targetCanon]; ok {
				rewrittenRoot.Deps[i].Path = "../deps/" + targetSub
			}
		}
	}

	var keptReplace []ReplaceRule
	for _, r := range rootManifest.Replace {
		if r.KeyIsAlias && !runtimeAliases[r.Key] {
			continue
		}
		if r.Target.Kind == DepPath {
			var targetCanon string
			if r.KeyIsAlias {
				targetCanon = graph.Root.AliasToCanonical[r.Key]
			} else {
				targetCanon, _ = CanonicalPackagePath(r.Key)
			}
			targetSub, ok := localSubdirs[targetCanon]
			if !ok {
				continue
			}
			r.Target.Path = "../deps/" + targetSub
		}
		keptReplace = append(keptReplace, r)
	}
	rewrittenRoot.Replace = keptReplace

	return WriteManifest(srcDir, &rewrittenRoot)
}

func copyPackageTree(srcRoot, dstRoot string, skipRootLock bool) error {
	if err := os.MkdirAll(dstRoot, 0o755); err != nil {
		return err
	}
	return filepath.WalkDir(srcRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(srcRoot, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if skipRootLock && rel == LockFile && !d.IsDir() {
			return nil
		}
		dstPath := filepath.Join(dstRoot, rel)
		if d.IsDir() {
			return os.MkdirAll(dstPath, 0o755)
		}
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		mode := os.FileMode(0o644)
		if info.Mode()&0o111 != 0 {
			mode = 0o755
		}
		return os.WriteFile(dstPath, data, mode)
	})
}

func createAppStageDir(appsDir, cmdName string) (string, error) {
	if err := os.MkdirAll(appsDir, 0o755); err != nil {
		return "", fmt.Errorf("cannot create apps directory %s: %w", appsDir, err)
	}
	return os.MkdirTemp(appsDir, ".install-"+cmdName+"-*")
}

func commitInstalledApp(stageDir, finalAppDir, binDir, launcherPath, cmdName, seroBin string) error {
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return fmt.Errorf("cannot create bin directory %s: %w", binDir, err)
	}

	var backupDir string
	if _, err := os.Stat(finalAppDir); err == nil {
		backupDir = finalAppDir + ".bak-" + filepath.Base(stageDir)
		if err := os.Rename(finalAppDir, backupDir); err != nil {
			return fmt.Errorf("cannot back up previous app installation %s: %w", finalAppDir, err)
		}
	}

	rollback := func() {
		_ = os.RemoveAll(finalAppDir)
		if backupDir != "" {
			_ = os.Rename(backupDir, finalAppDir)
		}
	}

	if err := os.Rename(stageDir, finalAppDir); err != nil {
		if backupDir != "" {
			_ = os.Rename(backupDir, finalAppDir)
		}
		return fmt.Errorf("cannot finalize app directory %s: %w", finalAppDir, err)
	}

	fallbackSero := seroBin
	if fallbackSero == "" {
		if exe, err := os.Executable(); err == nil {
			fallbackSero = exe
		}
	}

	script := renderLauncherScript(cmdName, finalAppDir, fallbackSero)
	if err := writeExecutableAtomic(launcherPath, []byte(script)); err != nil {
		rollback()
		return fmt.Errorf("cannot write executable launcher %s: %w", launcherPath, err)
	}

	if backupDir != "" {
		_ = os.RemoveAll(backupDir)
	}
	return nil
}

func renderLauncherScript(cmdName, appDir, fallbackSero string) string {
	var b strings.Builder
	b.WriteString(launcherMagicHeader)
	fmt.Fprintf(&b, "# name: %s\n", cmdName)
	b.WriteString("set -eu\n")
	b.WriteString("if command -v sero >/dev/null 2>&1; then\n")
	fmt.Fprintf(&b, "    exec sero run --app %s -- \"$@\"\n", shellSingleQuote(appDir))
	b.WriteString("fi\n")
	if fallbackSero != "" {
		fmt.Fprintf(&b, "if [ -x %s ]; then\n", shellSingleQuote(fallbackSero))
		fmt.Fprintf(&b, "    exec %s run --app %s -- \"$@\"\n", shellSingleQuote(fallbackSero), shellSingleQuote(appDir))
		b.WriteString("fi\n")
	}
	b.WriteString("printf 'error: sero executable not found on PATH\\n' >&2\n")
	b.WriteString("exit 127\n")
	return b.String()
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

func writeExecutableAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".sero-bin-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, 0o755); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	ok = true
	return nil
}

func isDirInPath(dir, pathEnv string) bool {
	if dir == "" || pathEnv == "" {
		return false
	}
	cleanTarget := filepath.Clean(dir)
	resolvedTarget, errTarget := filepath.EvalSymlinks(cleanTarget)
	for _, entry := range filepath.SplitList(pathEnv) {
		if entry == "" {
			continue
		}
		cleanEntry := filepath.Clean(entry)
		if cleanEntry == cleanTarget {
			return true
		}
		if errTarget == nil {
			if resolvedEntry, err := filepath.EvalSymlinks(cleanEntry); err == nil && resolvedEntry == resolvedTarget {
				return true
			}
		}
	}
	return false
}
