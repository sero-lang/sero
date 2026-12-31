package pkgmgr

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// InstallOptions configures Install and Uninstall (empty fields default to
// standard system locations ~/.local/bin, ~/.local/share/sero/apps, CacheRoot()).
type InstallOptions struct {
	BinDir      string
	AppsDir     string
	CacheDir    string
	CommandName string // optional --name override
	WorkDir     string // base directory for resolving relative local paths
	Fetcher     *GitFetcher
	SeroBinPath string // optional fallback sero executable path written to launcher
}

// InstallResult describes a completed `sero install` operation.
type InstallResult struct {
	CommandName  string
	LauncherPath string
	AppDir       string
	SourceDesc   string
	InPath       bool
	Warnings     []string
}

// RunInstallCLI implements `sero install <target> [--name <cmd>]`.
func RunInstallCLI(args []string, stdout, stderr io.Writer) int {
	wd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(stderr, "Error: cannot determine working directory: %v\n", err)
		return 1
	}
	return RunInstallCLIInDir(wd, args, InstallOptions{}, stdout, stderr)
}

// RunInstallCLIInDir executes `sero install` with configurable base directory and options.
func RunInstallCLIInDir(workDir string, args []string, opts InstallOptions, stdout, stderr io.Writer) int {
	var cmdName string
	var positional []string

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-h" || arg == "--help" || arg == "help":
			printInstallUsage(stdout)
			return 0
		case arg == "--name":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "Error: --name requires a command name argument")
				return 2
			}
			i++
			cmdName = strings.TrimSpace(args[i])
		case strings.HasPrefix(arg, "--name="):
			cmdName = strings.TrimSpace(strings.TrimPrefix(arg, "--name="))
		case strings.HasPrefix(arg, "-"):
			fmt.Fprintf(stderr, "Error: unknown flag %q\n\n", arg)
			printInstallUsage(stderr)
			return 2
		default:
			positional = append(positional, arg)
		}
	}

	if len(positional) != 1 {
		printInstallUsage(stderr)
		return 2
	}

	opts.WorkDir = workDir
	if cmdName != "" {
		opts.CommandName = cmdName
	}

	res, err := Install(positional[0], opts)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	for _, w := range res.Warnings {
		fmt.Fprintf(stderr, "Warning: %s\n", w)
	}
	fmt.Fprintf(stdout, "Installed %s (%s) -> %s\n", res.CommandName, res.SourceDesc, res.LauncherPath)
	if !res.InPath {
		binDir := filepath.Dir(res.LauncherPath)
		fmt.Fprintf(stdout, "\nAdd %s to your PATH to run `%s` from anywhere:\n", binDir, res.CommandName)
		fmt.Fprintf(stdout, "  export PATH=\"%s:$PATH\"\n", binDir)
	}
	return 0
}

// RunUninstallCLI implements `sero uninstall <name>`.
func RunUninstallCLI(args []string, stdout, stderr io.Writer) int {
	return RunUninstallCLIInDir(args, InstallOptions{}, stdout, stderr)
}

// RunUninstallCLIInDir executes `sero uninstall` with configurable options.
func RunUninstallCLIInDir(args []string, opts InstallOptions, stdout, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
		printUninstallUsage(stdout)
		return 0
	}
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		printUninstallUsage(stderr)
		return 2
	}

	launcherPath, err := Uninstall(args[0], opts)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Uninstalled %s (%s)\n", args[0], launcherPath)
	return 0
}

func printInstallUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  sero install <repo>[@version|@rev|@latest] [--name <cmd>]")
	fmt.Fprintln(w, "  sero install . [--name <cmd>]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Installs a Sero package with a `main` entrypoint into ~/.local/bin.")
}

func printUninstallUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: sero uninstall <name>")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Removes a Sero-installed executable from ~/.local/bin.")
}

// Install resolves, caches, and installs a local or remote Sero package with a
// `main` entrypoint as an executable command in ~/.local/bin (or opts.BinDir).
func Install(target string, opts InstallOptions) (*InstallResult, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return nil, fmt.Errorf("install target must not be empty")
	}

	binDir := opts.BinDir
	if binDir == "" {
		var err error
		binDir, err = BinDir()
		if err != nil {
			return nil, err
		}
	}
	binDir = filepath.Clean(binDir)

	appsDir := opts.AppsDir
	if appsDir == "" {
		var err error
		appsDir, err = AppsRoot()
		if err != nil {
			return nil, err
		}
	}
	appsDir = filepath.Clean(appsDir)

	cacheDir := opts.CacheDir
	if cacheDir == "" {
		var err error
		cacheDir, err = CacheRoot()
		if err != nil {
			return nil, err
		}
	}
	cacheDir = filepath.Clean(cacheDir)

	workDir := opts.WorkDir
	if workDir == "" {
		if wd, err := os.Getwd(); err == nil {
			workDir = wd
		}
	}

	fetcher := opts.Fetcher
	if fetcher == nil {
		fetcher = &GitFetcher{GitBin: "git", CacheDir: cacheDir}
	} else if fetcher.CacheDir == "" {
		cp := *fetcher
		cp.CacheDir = cacheDir
		fetcher = &cp
	}

	if localDir, ok := resolveLocalInstallTarget(target, workDir); ok {
		return installLocal(localDir, binDir, appsDir, cacheDir, opts.CommandName, opts.SeroBinPath, fetcher)
	}
	return installRemote(target, binDir, appsDir, cacheDir, opts.CommandName, opts.SeroBinPath, fetcher)
}

// Uninstall removes a previously installed Sero command and its app bundle.
func Uninstall(cmdName string, opts InstallOptions) (string, error) {
	if err := validateInstallCommandName(cmdName); err != nil {
		return "", err
	}

	binDir := opts.BinDir
	if binDir == "" {
		var err error
		binDir, err = BinDir()
		if err != nil {
			return "", err
		}
	}
	binDir = filepath.Clean(binDir)

	appsDir := opts.AppsDir
	if appsDir == "" {
		var err error
		appsDir, err = AppsRoot()
		if err != nil {
			return "", err
		}
	}
	appsDir = filepath.Clean(appsDir)

	launcherPath := filepath.Join(binDir, cmdName)
	data, err := os.ReadFile(launcherPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("installed command %q not found in %s", cmdName, binDir)
		}
		return "", fmt.Errorf("cannot inspect %s: %w", launcherPath, err)
	}
	if !isSeroManagedLauncher(data) {
		return "", fmt.Errorf("refusing to remove %s: file is not managed by sero", launcherPath)
	}

	if err := os.Remove(launcherPath); err != nil {
		return "", fmt.Errorf("cannot remove %s: %w", launcherPath, err)
	}

	appDir := filepath.Join(appsDir, cmdName)
	if err := os.RemoveAll(appDir); err != nil {
		return "", fmt.Errorf("removed %s, but failed to clean app directory %s: %w", launcherPath, appDir, err)
	}
	return launcherPath, nil
}

func resolveLocalInstallTarget(target, workDir string) (string, bool) {
	isExplicitLocal := target == "." || target == ".." ||
		strings.HasPrefix(target, "./") || strings.HasPrefix(target, "../") ||
		filepath.IsAbs(target)

	if isExplicitLocal {
		var full string
		if filepath.IsAbs(target) {
			full = filepath.Clean(target)
		} else {
			full = filepath.Clean(filepath.Join(workDir, target))
		}
		return full, true
	}

	if hasExplicitGitScheme(target) || isSCPGitURL(target) {
		return "", false
	}

	candidate := filepath.Clean(filepath.Join(workDir, target))
	if info, err := os.Stat(candidate); err == nil && info.IsDir() {
		return candidate, true
	}
	return "", false
}

func validateInstallCommandName(cmdName string) error {
	if err := ValidatePackageName(cmdName); err != nil {
		return fmt.Errorf("invalid command name: %w", err)
	}
	if cmdName == "sero" {
		return fmt.Errorf("refusing to use reserved command name %q", cmdName)
	}
	return nil
}

func installRemote(target, binDir, appsDir, cacheDir, cmdOverride, seroBin string, fetcher *GitFetcher) (*InstallResult, error) {
	spec, err := buildGitDepSpec("_install", target, fetcher)
	if err != nil {
		return nil, err
	}
	canon, err := CanonicalPackagePath(spec.Git)
	if err != nil {
		return nil, err
	}
	gitURL, err := NormalizeGitURL(spec.Git)
	if err != nil {
		return nil, err
	}

	fp, err := fetcher.Fetch(canon, gitURL, spec.Version, spec.Rev, "")
	if err != nil {
		return nil, err
	}

	manifest, err := LoadManifest(fp.Dir)
	if err != nil {
		return nil, fmt.Errorf("remote package %q has no valid %s: %w", target, ManifestFile, err)
	}
	if err := ValidateManifestOnDir(manifest, fp.Dir, false, false); err != nil {
		return nil, err
	}
	if manifest.Main == "" {
		return nil, fmt.Errorf("package %q does not declare a `main` entrypoint in %s", manifest.Name, ManifestFile)
	}
	mainPath := filepath.Join(fp.Dir, filepath.FromSlash(manifest.Main))
	if info, err := os.Stat(mainPath); err != nil || info.IsDir() {
		return nil, fmt.Errorf("main entrypoint %q does not exist in package %q", manifest.Main, manifest.Name)
	}

	cmdName := manifest.Name
	if cmdOverride != "" {
		cmdName = cmdOverride
	}
	if err := validateInstallCommandName(cmdName); err != nil {
		return nil, err
	}

	launcherPath := filepath.Join(binDir, cmdName)
	if err := ensureLauncherWritable(launcherPath); err != nil {
		return nil, err
	}

	var warnings []string
	cleanManifest := *manifest
	if len(cleanManifest.Replace) > 0 {
		warnings = append(warnings, fmt.Sprintf("ignoring replace rules in remote package %q", canon))
		cleanManifest.Replace = nil
	}
	cleanManifest.DevDeps = nil

	src := &onlineManifestSource{
		fetcher: fetcher,
		fetched: make(map[remoteCacheKey]FetchedPackage),
	}
	graph, err := ResolveGraph(fp.Dir, &cleanManifest, ResolveOptions{
		IncludeDevDeps:        false,
		RemoteSource:          src,
		RootCanonicalOverride: canon,
	})
	if err != nil {
		return nil, err
	}
	warnings = append(warnings, graph.Warnings...)

	lockedPkgs, err := collectLockedPackages(graph, src)
	if err != nil {
		return nil, err
	}

	app := &AppManifest{
		Version:       AppVersion,
		Name:          cmdName,
		Main:          manifest.Main,
		SourceKind:    AppSourceGit,
		CanonicalPath: canon,
		Git:           fp.GitURL,
		TagVersion:    spec.Version,
		Rev:           fp.Rev,
		SHA256:        fp.SHA256,
	}

	stageDir, err := createAppStageDir(appsDir, cmdName)
	if err != nil {
		return nil, err
	}
	cleanupStage := true
	defer func() {
		if cleanupStage {
			_ = os.RemoveAll(stageDir)
		}
	}()

	if err := WriteAppManifest(stageDir, app); err != nil {
		return nil, err
	}
	if len(lockedPkgs) > 0 {
		if err := WriteLockfile(stageDir, &Lockfile{Version: LockVersion, Packages: lockedPkgs}); err != nil {
			return nil, err
		}
	}

	if _, _, err := LoadInstalledAppOffline(stageDir, cacheDir); err != nil {
		return nil, fmt.Errorf("failed offline verification of installed app: %w", err)
	}

	finalAppDir := filepath.Join(appsDir, cmdName)
	if err := commitInstalledApp(stageDir, finalAppDir, binDir, launcherPath, cmdName, seroBin); err != nil {
		return nil, err
	}
	cleanupStage = false

	refDesc := spec.Version
	if refDesc == "" {
		refDesc = fp.Rev
		if len(refDesc) > 12 {
			refDesc = refDesc[:12]
		}
	}
	return &InstallResult{
		CommandName:  cmdName,
		LauncherPath: launcherPath,
		AppDir:       finalAppDir,
		SourceDesc:   canon + "@" + refDesc,
		InPath:       isDirInPath(binDir, os.Getenv("PATH")),
		Warnings:     warnings,
	}, nil
}

func installLocal(localDir, binDir, appsDir, cacheDir, cmdOverride, seroBin string, fetcher *GitFetcher) (*InstallResult, error) {
	info, err := os.Stat(localDir)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("local package directory %q does not exist", localDir)
	}
	manifest, err := LoadManifest(localDir)
	if err != nil {
		return nil, err
	}
	if manifest.Main == "" {
		return nil, fmt.Errorf("package %q does not declare a `main` entrypoint in %s", manifest.Name, ManifestFile)
	}
	mainPath := filepath.Join(localDir, filepath.FromSlash(manifest.Main))
	if mainInfo, err := os.Stat(mainPath); err != nil || mainInfo.IsDir() {
		return nil, fmt.Errorf("main entrypoint %q does not exist in %s", manifest.Main, localDir)
	}

	cmdName := manifest.Name
	if cmdOverride != "" {
		cmdName = cmdOverride
	}
	if err := validateInstallCommandName(cmdName); err != nil {
		return nil, err
	}

	launcherPath := filepath.Join(binDir, cmdName)
	if err := ensureLauncherWritable(launcherPath); err != nil {
		return nil, err
	}

	existingLock, _ := LoadLockfile(localDir)
	src := &onlineManifestSource{
		fetcher:      fetcher,
		existingLock: existingLock,
		fetched:      make(map[remoteCacheKey]FetchedPackage),
	}
	graph, err := ResolveGraph(localDir, manifest, ResolveOptions{
		IncludeDevDeps: false,
		RemoteSource:   src,
	})
	if err != nil {
		return nil, err
	}

	lockedPkgs, err := collectLockedPackages(graph, src)
	if err != nil {
		return nil, err
	}

	stageDir, err := createAppStageDir(appsDir, cmdName)
	if err != nil {
		return nil, err
	}
	cleanupStage := true
	defer func() {
		if cleanupStage {
			_ = os.RemoveAll(stageDir)
		}
	}()

	if err := snapshotLocalGraph(localDir, manifest, graph, stageDir); err != nil {
		return nil, err
	}

	app := &AppManifest{
		Version:       AppVersion,
		Name:          cmdName,
		Main:          manifest.Main,
		SourceKind:    AppSourceLocal,
		CanonicalPath: graph.Root.CanonicalPath,
		SourcePath:    localDir,
	}
	if err := WriteAppManifest(stageDir, app); err != nil {
		return nil, err
	}
	if len(lockedPkgs) > 0 {
		if err := WriteLockfile(stageDir, &Lockfile{Version: LockVersion, Packages: lockedPkgs}); err != nil {
			return nil, err
		}
	}

	if _, _, err := LoadInstalledAppOffline(stageDir, cacheDir); err != nil {
		return nil, fmt.Errorf("failed offline verification of installed app: %w", err)
	}

	finalAppDir := filepath.Join(appsDir, cmdName)
	if err := commitInstalledApp(stageDir, finalAppDir, binDir, launcherPath, cmdName, seroBin); err != nil {
		return nil, err
	}
	cleanupStage = false

	return &InstallResult{
		CommandName:  cmdName,
		LauncherPath: launcherPath,
		AppDir:       finalAppDir,
		SourceDesc:   "local " + localDir,
		InPath:       isDirInPath(binDir, os.Getenv("PATH")),
		Warnings:     graph.Warnings,
	}, nil
}
