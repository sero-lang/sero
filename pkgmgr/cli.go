package pkgmgr

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// RunCLI executes `sero pkg <subcommand>` from the current working directory.
func RunCLI(args []string, stdout, stderr io.Writer) int {
	wd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(stderr, "Error: cannot determine working directory: %v\n", err)
		return 1
	}
	return RunCLIInDir(wd, args, stdout, stderr)
}

// RunCLIInDir executes `sero pkg <subcommand>` rooted at startDir.
func RunCLIInDir(startDir string, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printPkgUsage(stderr)
		return 2
	}

	switch args[0] {
	case "-h", "--help", "help":
		printPkgUsage(stdout)
		return 0
	case "init":
		return runPkgInit(startDir, args[1:], stdout, stderr)
	case "add":
		return runPkgAdd(startDir, args[1:], stdout, stderr)
	case "remove", "rm":
		return runPkgRemove(startDir, args[1:], stdout, stderr)
	case "sync":
		return runPkgSync(startDir, args[1:], stdout, stderr)
	case "update":
		return runPkgUpdate(startDir, args[1:], stdout, stderr)
	case "list", "ls":
		return runPkgList(startDir, args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "Unknown pkg subcommand: %s\n\n", args[0])
		printPkgUsage(stderr)
		return 2
	}
}

func printPkgUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: sero pkg <command> [args...]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Commands:")
	fmt.Fprintln(w, "  init [name] [--uri <https://...>]             Create a starter pkg.xdn in the current directory")
	fmt.Fprintln(w, "  add [alias] <target> [--dev] [--path <dir>]   Add or update a dependency and sync pkg.lock.xdn")
	fmt.Fprintln(w, "  remove <alias>                                Remove a dependency and prune pkg.lock.xdn")
	fmt.Fprintln(w, "  sync                                          Resolve MVS, fetch missing packages, and update pkg.lock.xdn")
	fmt.Fprintln(w, "  update [alias...]                             Update git semver deps to latest compatible tags and sync")
	fmt.Fprintln(w, "  list                                          Print the resolved dependency graph and active replaces")
}

func requirePackageRoot(startDir string) (string, error) {
	pkgRoot, err := FindPackageRoot(startDir)
	if err != nil {
		return "", err
	}
	if pkgRoot == "" {
		return "", fmt.Errorf("no %s found in %s or any parent directory; run 'sero pkg init' first", ManifestFile, startDir)
	}
	return pkgRoot, nil
}

func runPkgInit(startDir string, args []string, stdout, stderr io.Writer) int {
	var pkgName string
	var pkgURI string
	var positional []string

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--uri":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "Error: --uri requires an https:// URL argument")
				return 2
			}
			i++
			pkgURI = strings.TrimSpace(args[i])
		case strings.HasPrefix(arg, "--uri="):
			pkgURI = strings.TrimSpace(strings.TrimPrefix(arg, "--uri="))
		case arg == "--name":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "Error: --name requires a package name argument")
				return 2
			}
			i++
			pkgName = strings.TrimSpace(args[i])
		case strings.HasPrefix(arg, "--name="):
			pkgName = strings.TrimSpace(strings.TrimPrefix(arg, "--name="))
		case strings.HasPrefix(arg, "-"):
			fmt.Fprintf(stderr, "Error: unknown flag %q\n", arg)
			return 2
		default:
			positional = append(positional, arg)
		}
	}

	if len(positional) > 1 {
		fmt.Fprintln(stderr, "Usage: sero pkg init [name] [--uri <https://...>]")
		return 2
	}
	if len(positional) == 1 {
		pos := strings.TrimSpace(positional[0])
		if strings.HasPrefix(pos, "https://") {
			if pkgURI != "" {
				fmt.Fprintln(stderr, "Error: package uri specified twice")
				return 2
			}
			pkgURI = pos
		} else {
			if pkgName != "" {
				fmt.Fprintln(stderr, "Error: package name specified twice")
				return 2
			}
			pkgName = pos
		}
	}

	absDir, err := filepath.Abs(startDir)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	manifestPath := filepath.Join(absDir, ManifestFile)
	if _, err := os.Stat(manifestPath); err == nil {
		fmt.Fprintf(stderr, "Error: %s already exists in %s\n", ManifestFile, absDir)
		return 1
	}

	if pkgURI != "" {
		if err := ValidateManifestURI(pkgURI); err != nil {
			fmt.Fprintf(stderr, "Error: invalid package uri: %v\n", err)
			return 1
		}
	}
	if pkgName == "" {
		if pkgURI != "" {
			derived, err := DeriveNameFromURI(pkgURI)
			if err != nil {
				fmt.Fprintf(stderr, "Error: %v (pass an explicit name: sero pkg init <name> --uri %s)\n", err, pkgURI)
				return 1
			}
			pkgName = derived
		} else {
			pkgName = filepath.Base(absDir)
		}
	}
	if err := ValidatePackageName(pkgName); err != nil {
		fmt.Fprintf(stderr, "Error: invalid package name: %v\n", err)
		return 1
	}

	m := &Manifest{Name: pkgName, URI: pkgURI}
	if err := WriteManifest(absDir, m); err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	if pkgURI != "" {
		fmt.Fprintf(stdout, "Initialized %s for %s (%s)\n", ManifestFile, pkgName, pkgURI)
	} else {
		fmt.Fprintf(stdout, "Initialized %s for %s\n", ManifestFile, pkgName)
	}
	return 0
}

func runPkgAdd(startDir string, args []string, stdout, stderr io.Writer) int {
	var isDev bool
	var pathTarget string
	var hasPath bool
	var positional []string

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--dev":
			isDev = true
		case arg == "--path":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "Error: --path requires a directory argument")
				return 2
			}
			i++
			pathTarget = args[i]
			hasPath = true
		case strings.HasPrefix(arg, "--path="):
			pathTarget = strings.TrimPrefix(arg, "--path=")
			hasPath = true
		case strings.HasPrefix(arg, "-"):
			fmt.Fprintf(stderr, "Error: unknown flag %q\n", arg)
			return 2
		default:
			positional = append(positional, arg)
		}
	}

	var alias string
	var target string
	if hasPath {
		if len(positional) > 1 {
			fmt.Fprintln(stderr, "Usage: sero pkg add [alias] --path <dir> [--dev]")
			return 2
		}
		if len(positional) == 1 {
			alias = positional[0]
		}
	} else {
		switch len(positional) {
		case 1:
			target = positional[0]
		case 2:
			alias = positional[0]
			target = positional[1]
		default:
			fmt.Fprintln(stderr, "Usage: sero pkg add [alias] <repo>[@version|@rev|@latest] [--dev]")
			return 2
		}
	}

	if alias != "" {
		if err := ValidateImportAlias(alias); err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
	}

	pkgRoot, err := requirePackageRoot(startDir)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	manifest, err := LoadManifest(pkgRoot)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	fetcher := NewGitFetcher()
	var spec DepSpec
	if hasPath {
		if strings.TrimSpace(pathTarget) == "" {
			fmt.Fprintln(stderr, "Error: --path directory must not be empty")
			return 1
		}
		if alias == "" {
			localDir, err := resolveLocalPath(pkgRoot, pathTarget)
			if err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
			depManifest, err := LoadManifest(localDir)
			if err != nil {
				fmt.Fprintf(stderr, "Error: cannot determine default alias from %s: %v\n", localDir, err)
				return 1
			}
			alias = depManifest.Name
			if err := ValidateImportAlias(alias); err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
		}
		spec = DepSpec{
			Alias: alias,
			Kind:  DepPath,
			Path:  pathTarget,
		}
	} else {
		spec, err = buildGitDepSpec(alias, target, fetcher)
		if err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		if alias == "" {
			canon, err := CanonicalPackagePath(spec.Git)
			if err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
			gitURL, err := NormalizeGitURL(spec.Git)
			if err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
			fp, err := fetcher.Fetch(canon, gitURL, spec.Version, spec.Rev, "")
			if err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
			depManifest, err := LoadManifest(fp.Dir)
			if err != nil {
				fmt.Fprintf(stderr, "Error: remote package %q has no valid %s: %v\n", target, ManifestFile, err)
				return 1
			}
			alias = depManifest.Name
			if err := ValidateImportAlias(alias); err != nil {
				fmt.Fprintf(stderr, "Error: %v\n", err)
				return 1
			}
			spec.Alias = alias
		}
	}

	upsertManifestDep(manifest, spec, isDev)

	res, err := syncManifest(pkgRoot, manifest, fetcher, true)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	for _, w := range res.Graph.Warnings {
		fmt.Fprintf(stderr, "Warning: %s\n", w)
	}

	section := "deps"
	if isDev {
		section = "dev_deps"
	}
	fmt.Fprintf(stdout, "Added %s (%s) to %s\n", alias, describeDepSpec(spec), section)
	return 0
}

func runPkgRemove(startDir string, args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		fmt.Fprintln(stderr, "Usage: sero pkg remove <alias>")
		return 2
	}
	alias := args[0]

	pkgRoot, err := requirePackageRoot(startDir)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	manifest, err := LoadManifest(pkgRoot)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	removed := removeManifestDep(manifest, alias)
	if !removed {
		fmt.Fprintf(stderr, "Error: dependency alias %q not found in %s\n", alias, ManifestFile)
		return 1
	}

	res, err := syncManifest(pkgRoot, manifest, NewGitFetcher(), true)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	for _, w := range res.Graph.Warnings {
		fmt.Fprintf(stderr, "Warning: %s\n", w)
	}
	fmt.Fprintf(stdout, "Removed %s\n", alias)
	return 0
}

func runPkgSync(startDir string, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		fmt.Fprintln(stderr, "Usage: sero pkg sync")
		return 2
	}
	pkgRoot, err := requirePackageRoot(startDir)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	res, err := SyncProject(pkgRoot, NewGitFetcher())
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	for _, w := range res.Graph.Warnings {
		fmt.Fprintf(stderr, "Warning: %s\n", w)
	}
	if res.LockedCount == 0 {
		fmt.Fprintln(stdout, "Synced 0 remote packages (local-only project)")
	} else {
		fmt.Fprintf(stdout, "Synced %d package(s) into %s\n", res.LockedCount, LockFile)
	}
	return 0
}

func runPkgUpdate(startDir string, args []string, stdout, stderr io.Writer) int {
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			fmt.Fprintln(stderr, "Usage: sero pkg update [alias...]")
			return 2
		}
	}

	pkgRoot, err := requirePackageRoot(startDir)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	manifest, err := LoadManifest(pkgRoot)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	filter := make(map[string]bool, len(args))
	for _, alias := range args {
		if _, _, found := manifest.FindDep(alias, true); !found {
			fmt.Fprintf(stderr, "Error: dependency alias %q not found in %s\n", alias, ManifestFile)
			return 1
		}
		filter[alias] = true
	}

	fetcher := NewGitFetcher()
	var updates []string

	updateSlice := func(deps []DepSpec) error {
		for i := range deps {
			dep := &deps[i]
			if len(filter) > 0 && !filter[dep.Alias] {
				continue
			}
			if dep.Kind != DepGitVersion {
				if len(filter) > 0 {
					return fmt.Errorf("dependency %q is not a semver-tagged git dependency (cannot update)", dep.Alias)
				}
				continue
			}
			curVer, err := ParseSemver(dep.Version)
			if err != nil {
				return fmt.Errorf("dependency %q: %w", dep.Alias, err)
			}
			gitURL, err := NormalizeGitURL(dep.Git)
			if err != nil {
				return fmt.Errorf("dependency %q: %w", dep.Alias, err)
			}
			tags, err := fetcher.ListSemverTags(gitURL)
			if err != nil {
				return fmt.Errorf("dependency %q: %w", dep.Alias, err)
			}
			best := curVer
			bestRaw := dep.Version
			for _, tag := range tags {
				if curVer.CompatibleWith(tag.Version) && tag.Version.Compare(best) > 0 {
					best = tag.Version
					bestRaw = tag.RawTag
				}
			}
			if bestRaw != dep.Version {
				updates = append(updates, fmt.Sprintf("%s: %s -> %s", dep.Alias, dep.Version, bestRaw))
				dep.Version = bestRaw
			}
		}
		return nil
	}

	if err := updateSlice(manifest.Deps); err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	if err := updateSlice(manifest.DevDeps); err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	res, err := syncManifest(pkgRoot, manifest, fetcher, len(updates) > 0)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	for _, w := range res.Graph.Warnings {
		fmt.Fprintf(stderr, "Warning: %s\n", w)
	}

	if len(updates) == 0 {
		fmt.Fprintln(stdout, "All dependencies are already up to date")
		return 0
	}
	for _, line := range updates {
		fmt.Fprintf(stdout, "Updated %s\n", line)
	}
	return 0
}

func runPkgList(startDir string, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		fmt.Fprintln(stderr, "Usage: sero pkg list")
		return 2
	}
	pkgRoot, err := requirePackageRoot(startDir)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	manifest, err := LoadManifest(pkgRoot)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	graph, err := ResolveGraph(pkgRoot, manifest, ResolveOptions{
		IncludeDevDeps: true,
		RemoteSource:   NewOfflineManifestSource(pkgRoot),
	})
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	for _, w := range graph.Warnings {
		fmt.Fprintf(stderr, "Warning: %s\n", w)
	}

	fmt.Fprintf(stdout, "name %s (%s)\n", manifest.Name, graph.Root.Dir)
	if manifest.URI != "" {
		fmt.Fprintf(stdout, "uri %s\n", manifest.URI)
	}
	if manifest.Main != "" {
		fmt.Fprintf(stdout, "main %s\n", manifest.Main)
	}

	if len(graph.Order) == 0 {
		fmt.Fprintln(stdout, "(no dependencies)")
		return 0
	}

	// Map canonical path -> root direct alias(es) for readable listing.
	directAliases := make(map[string]string)
	devOnly := make(map[string]bool)
	for alias, canon := range graph.Root.AliasToCanonical {
		directAliases[canon] = alias
		if graph.Root.DevAliases[alias] {
			devOnly[canon] = true
		}
	}

	for _, canon := range graph.Order {
		pkg := graph.Packages[canon]
		var loc string
		if pkg.IsLocal {
			loc = "local " + pkg.Dir
		} else {
			loc = formatRef(pkg.Version, pkg.Rev)
		}
		var tags []string
		if alias, ok := directAliases[canon]; ok {
			tags = append(tags, "alias="+alias)
		}
		if devOnly[canon] {
			tags = append(tags, "dev")
		}
		if pkg.Replaced {
			tags = append(tags, "replaced")
		}
		suffix := ""
		if len(tags) > 0 {
			suffix = " [" + strings.Join(tags, ", ") + "]"
		}
		fmt.Fprintf(stdout, "  %s %s%s\n", pkg.CanonicalPath, loc, suffix)
	}
	return 0
}

// splitRepoTarget splits `<repo>[@<version-or-rev>]` without mistaking the `@`
// in SCP-style SSH URLs (`git@github.com:org/repo`) for a version separator.
func splitRepoTarget(target string) (repo, ref string) {
	lastSlash := strings.LastIndexByte(target, '/')
	lastColon := strings.LastIndexByte(target, ':')
	searchFrom := lastSlash
	if lastColon > searchFrom {
		searchFrom = lastColon
	}
	tail := target[searchFrom+1:]
	if at := strings.LastIndexByte(tail, '@'); at >= 0 {
		idx := searchFrom + 1 + at
		return target[:idx], target[idx+1:]
	}
	return target, ""
}

func buildGitDepSpec(alias, target string, fetcher *GitFetcher) (DepSpec, error) {
	repo, ref := splitRepoTarget(strings.TrimSpace(target))
	gitURL, err := NormalizeGitURL(repo)
	if err != nil {
		return DepSpec{}, err
	}

	if ref != "" && ref != "latest" {
		if _, err := ParseSemver(ref); err == nil {
			return DepSpec{
				Alias:   alias,
				Kind:    DepGitVersion,
				Git:     repo,
				Version: ref,
			}, nil
		}
		if IsValidCommitRev(ref) {
			return DepSpec{
				Alias: alias,
				Kind:  DepGitRev,
				Git:   repo,
				Rev:   strings.ToLower(ref),
			}, nil
		}
		return DepSpec{}, fmt.Errorf("invalid version or commit rev %q in %q", ref, target)
	}

	tags, err := fetcher.ListSemverTags(gitURL)
	if err != nil {
		return DepSpec{}, err
	}
	if len(tags) > 0 {
		latest := tags[len(tags)-1]
		return DepSpec{
			Alias:   alias,
			Kind:    DepGitVersion,
			Git:     repo,
			Version: latest.RawTag,
		}, nil
	}

	headSHA, err := fetcher.ResolveHead(gitURL)
	if err != nil {
		return DepSpec{}, err
	}
	return DepSpec{
		Alias: alias,
		Kind:  DepGitRev,
		Git:   repo,
		Rev:   headSHA,
	}, nil
}

func upsertManifestDep(m *Manifest, spec DepSpec, isDev bool) {
	// Remove any prior entry for alias in the opposite section so no duplicate alias remains.
	if isDev {
		m.Deps = deleteDepByAlias(m.Deps, spec.Alias)
		m.DevDeps = upsertDepInSlice(m.DevDeps, spec)
	} else {
		m.DevDeps = deleteDepByAlias(m.DevDeps, spec.Alias)
		m.Deps = upsertDepInSlice(m.Deps, spec)
	}
}

func upsertDepInSlice(deps []DepSpec, spec DepSpec) []DepSpec {
	for i := range deps {
		if deps[i].Alias == spec.Alias {
			deps[i] = spec
			return deps
		}
	}
	return append(deps, spec)
}

func deleteDepByAlias(deps []DepSpec, alias string) []DepSpec {
	out := deps[:0]
	for _, d := range deps {
		if d.Alias != alias {
			out = append(out, d)
		}
	}
	return out
}

func removeManifestDep(m *Manifest, alias string) bool {
	removed := false
	newDeps := make([]DepSpec, 0, len(m.Deps))
	for _, d := range m.Deps {
		if d.Alias == alias {
			removed = true
			continue
		}
		newDeps = append(newDeps, d)
	}
	m.Deps = newDeps

	newDevDeps := make([]DepSpec, 0, len(m.DevDeps))
	for _, d := range m.DevDeps {
		if d.Alias == alias {
			removed = true
			continue
		}
		newDevDeps = append(newDevDeps, d)
	}
	m.DevDeps = newDevDeps

	if removed && len(m.Replace) > 0 {
		newReplace := make([]ReplaceRule, 0, len(m.Replace))
		for _, r := range m.Replace {
			if r.KeyIsAlias && r.Key == alias {
				continue
			}
			newReplace = append(newReplace, r)
		}
		m.Replace = newReplace
	}
	return removed
}

func describeDepSpec(d DepSpec) string {
	switch d.Kind {
	case DepPath:
		return "path " + d.Path
	case DepGitVersion:
		return d.Git + "@" + d.Version
	case DepGitRev:
		return d.Git + "@" + d.Rev
	default:
		return d.Git
	}
}
