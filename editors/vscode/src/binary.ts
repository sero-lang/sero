import * as crypto from "crypto";
import { execFile, spawnSync } from "child_process";
import * as fs from "fs";
import * as os from "os";
import * as path from "path";
import { promisify } from "util";

const execFileAsync = promisify(execFile);

export interface GitHubReleaseAsset {
  name: string;
  browser_download_url: string;
}

export interface GitHubRelease {
  tag_name: string;
  draft: boolean;
  prerelease: boolean;
  assets: GitHubReleaseAsset[];
}

export interface SelectedRelease {
  tag: string;
  archiveAsset: GitHubReleaseAsset;
  checksumAsset: GitHubReleaseAsset;
}

export interface LookupOptions {
  configuredPath?: string;
  envPath?: string;
  workspaceDirs?: string[];
  globalStorageDir?: string;
  platform?: NodeJS.Platform;
  homeDir?: string;
  supportsLsp?: (filePath: string) => boolean;
}

export interface BinaryResolution {
  /** First valid LSP-capable `sero` binary found, or null if none found. */
  binaryPath: string | null;
  /** First executable `sero` binary found that does not support `sero lsp`, if any. */
  incompatiblePath: string | null;
  /** True when `sero.server.path` was explicitly configured. */
  fromConfiguredPath: boolean;
}

export interface DownloadOptions {
  repo: string;
  includePrerelease: boolean;
  globalStorageDir: string;
  platform?: NodeJS.Platform;
  arch?: string;
  apiBaseUrl?: string;
  fetchFn?: typeof fetch;
}

export function mapPlatformArch(
  platform: NodeJS.Platform = process.platform,
  arch: string = process.arch
): { goos: string; goarch: string } | null {
  let goos: string;
  if (platform === "linux") {
    goos = "linux";
  } else if (platform === "darwin") {
    goos = "darwin";
  } else {
    return null;
  }

  let goarch: string;
  if (arch === "x64") {
    goarch = "amd64";
  } else if (arch === "arm64") {
    goarch = "arm64";
  } else {
    return null;
  }

  return { goos, goarch };
}

export function expandHome(p: string, homeDir: string = os.homedir()): string {
  if (p === "~") {
    return homeDir;
  }
  if (p.startsWith("~/") || p.startsWith("~\\")) {
    return path.join(homeDir, p.slice(2));
  }
  return p;
}

function isExecutableFile(filePath: string, platform: NodeJS.Platform): boolean {
  try {
    const st = fs.statSync(filePath);
    if (!st.isFile()) {
      return false;
    }
    if (platform === "win32") {
      return true;
    }
    fs.accessSync(filePath, fs.constants.X_OK);
    return true;
  } catch {
    return false;
  }
}

/**
 * Verifies that `filePath` is a `sero` binary supporting the `lsp` subcommand
 * by invoking `sero lsp --help`. Older pre-LSP `sero` binaries exit non-zero
 * with `Unknown command: lsp`.
 */
export function binarySupportsLsp(filePath: string): boolean {
  const res = spawnSync(filePath, ["lsp", "--help"], {
    encoding: "utf8",
    timeout: 3000,
    stdio: ["ignore", "pipe", "pipe"],
  });
  if (res.error || res.status !== 0) {
    return false;
  }
  const output = `${res.stdout ?? ""}\n${res.stderr ?? ""}`;
  return /\bsero lsp\b/i.test(output);
}

/**
 * Resolves a local LSP-capable `sero` binary in strict priority order:
 *   1. Explicit `sero.server.path` setting
 *   2. `sero` on `PATH`
 *   3. Workspace-local `./sero`
 *   4. Previously downloaded `<globalStorage>/bin/sero`
 *
 * Outdated binaries that do not support `sero lsp` are skipped during
 * auto-discovery and reported via `incompatiblePath`.
 */
export function resolveLocalBinaryDetailed(opts: LookupOptions): BinaryResolution {
  const platform = opts.platform ?? process.platform;
  const binName = platform === "win32" ? "sero.exe" : "sero";
  const supportsLsp = opts.supportsLsp ?? binarySupportsLsp;

  // 1. Explicit configuration path.
  if (opts.configuredPath && opts.configuredPath.trim() !== "") {
    const resolved = expandHome(opts.configuredPath.trim(), opts.homeDir);
    if (!isExecutableFile(resolved, platform)) {
      return { binaryPath: null, incompatiblePath: null, fromConfiguredPath: true };
    }
    if (!supportsLsp(resolved)) {
      return { binaryPath: null, incompatiblePath: resolved, fromConfiguredPath: true };
    }
    return { binaryPath: resolved, incompatiblePath: null, fromConfiguredPath: true };
  }

  const candidates: string[] = [];
  const seen = new Set<string>();
  const addCandidate = (p: string): void => {
    const normalized = path.resolve(p);
    if (!seen.has(normalized)) {
      seen.add(normalized);
      candidates.push(p);
    }
  };

  // 2. PATH lookup.
  const envPath = opts.envPath ?? process.env.PATH ?? "";
  const sep = platform === "win32" ? ";" : ":";
  for (const dir of envPath.split(sep)) {
    if (dir) {
      addCandidate(path.join(dir, binName));
    }
  }

  // 3. Workspace-local `./sero` (handy when developing Sero itself).
  for (const wsDir of opts.workspaceDirs ?? []) {
    if (wsDir) {
      addCandidate(path.join(wsDir, binName));
    }
  }

  // 4. Previously downloaded binary in globalStorageUri.
  if (opts.globalStorageDir) {
    addCandidate(path.join(opts.globalStorageDir, "bin", binName));
  }

  let incompatiblePath: string | null = null;
  for (const candidate of candidates) {
    if (!isExecutableFile(candidate, platform)) {
      continue;
    }
    if (supportsLsp(candidate)) {
      return { binaryPath: candidate, incompatiblePath, fromConfiguredPath: false };
    }
    if (!incompatiblePath) {
      incompatiblePath = candidate;
    }
  }

  return { binaryPath: null, incompatiblePath, fromConfiguredPath: false };
}

/**
 * Resolves a local LSP-capable `sero` binary, returning its path or `null`.
 */
export function resolveLocalBinary(opts: LookupOptions): string | null {
  return resolveLocalBinaryDetailed(opts).binaryPath;
}

/**
 * Selects the newest non-draft GitHub release matching `sero_<ver>_<goos>_<goarch>.tar.gz`
 * alongside `checksums.txt`. Queries `/releases` (not `/releases/latest`) so alpha
 * prereleases are supported when `includePrerelease` is true.
 */
export function selectReleaseAsset(
  releases: GitHubRelease[],
  includePrerelease: boolean,
  platform: NodeJS.Platform = process.platform,
  arch: string = process.arch
): SelectedRelease | null {
  const target = mapPlatformArch(platform, arch);
  if (!target) {
    return null;
  }
  const suffix = `_${target.goos}_${target.goarch}.tar.gz`;

  for (const rel of releases) {
    if (rel.draft) {
      continue;
    }
    if (rel.prerelease && !includePrerelease) {
      continue;
    }
    const archiveAsset = rel.assets.find(
      (a) => a.name.startsWith("sero_") && a.name.endsWith(suffix)
    );
    const checksumAsset = rel.assets.find((a) => a.name === "checksums.txt");
    if (archiveAsset && checksumAsset) {
      return {
        tag: rel.tag_name,
        archiveAsset,
        checksumAsset,
      };
    }
  }
  return null;
}

/**
 * Parses a GoReleaser `checksums.txt` (`<sha256>  <filename>`) into a map.
 */
export function parseChecksumsTxt(text: string): Map<string, string> {
  const out = new Map<string, string>();
  for (const rawLine of text.split(/\r?\n/)) {
    const line = rawLine.trim();
    if (!line) {
      continue;
    }
    const m = /^([a-fA-F0-9]{64})\s+\*?(.+)$/.exec(line);
    if (m) {
      out.set(m[2].trim(), m[1].toLowerCase());
    }
  }
  return out;
}

/**
 * Verifies that `data` matches the expected hex SHA-256 digest.
 */
export function verifySha256(data: Buffer, expectedHex: string): boolean {
  const actual = crypto.createHash("sha256").update(data).digest("hex");
  return actual.toLowerCase() === expectedHex.trim().toLowerCase();
}

/**
 * Downloads the latest compatible `sero` release from GitHub Releases, verifies
 * its SHA-256 digest against `checksums.txt`, extracts `sero` into
 * `<globalStorageDir>/bin/sero` with mode 0755, and stores version metadata.
 */
export async function downloadAndVerifyRelease(opts: DownloadOptions): Promise<{
  binaryPath: string;
  tag: string;
}> {
  const platform = opts.platform ?? process.platform;
  const arch = opts.arch ?? process.arch;
  const target = mapPlatformArch(platform, arch);
  if (!target) {
    throw new Error(
      `Prebuilt Sero binaries are currently published for linux and darwin (amd64/arm64), not ${platform}/${arch}. Build from source with 'go build -o sero main.go' and set sero.server.path.`
    );
  }

  const fetchFn = opts.fetchFn ?? fetch;
  const apiBase = (opts.apiBaseUrl ?? "https://api.github.com").replace(/\/+$/, "");
  const headers = {
    Accept: "application/vnd.github+json",
    "User-Agent": "sero-vscode",
  };

  const relResp = await fetchFn(`${apiBase}/repos/${opts.repo}/releases`, { headers });
  if (!relResp.ok) {
    throw new Error(
      `Failed to fetch GitHub releases for ${opts.repo}: HTTP ${relResp.status} ${relResp.statusText}`
    );
  }
  const releases = (await relResp.json()) as GitHubRelease[];
  const selected = selectReleaseAsset(releases, opts.includePrerelease, platform, arch);
  if (!selected) {
    throw new Error(
      `No matching Sero release asset found for ${target.goos}/${target.goarch} in ${opts.repo} (includePrerelease=${opts.includePrerelease}).`
    );
  }

  const [archiveResp, checksumResp] = await Promise.all([
    fetchFn(selected.archiveAsset.browser_download_url, { headers }),
    fetchFn(selected.checksumAsset.browser_download_url, { headers }),
  ]);
  if (!archiveResp.ok) {
    throw new Error(
      `Failed to download ${selected.archiveAsset.name}: HTTP ${archiveResp.status}`
    );
  }
  if (!checksumResp.ok) {
    throw new Error(
      `Failed to download checksums.txt: HTTP ${checksumResp.status}`
    );
  }

  const archiveBuf = Buffer.from(await archiveResp.arrayBuffer());
  const checksumText = await checksumResp.text();
  const checksums = parseChecksumsTxt(checksumText);
  const expectedHash = checksums.get(selected.archiveAsset.name);
  if (!expectedHash) {
    throw new Error(
      `checksums.txt does not contain an entry for ${selected.archiveAsset.name}`
    );
  }
  if (!verifySha256(archiveBuf, expectedHash)) {
    throw new Error(
      `SHA-256 verification failed for ${selected.archiveAsset.name}; aborting installation.`
    );
  }

  const binDir = path.join(opts.globalStorageDir, "bin");
  fs.mkdirSync(binDir, { recursive: true });
  const tmpDir = fs.mkdtempSync(path.join(opts.globalStorageDir, "dl-"));
  try {
    const tarPath = path.join(tmpDir, selected.archiveAsset.name);
    fs.writeFileSync(tarPath, archiveBuf);
    await execFileAsync("tar", ["-xzf", tarPath, "-C", tmpDir]);

    const extractedBin = findFileRecursive(tmpDir, "sero");
    if (!extractedBin) {
      throw new Error(`Archive ${selected.archiveAsset.name} did not contain a 'sero' binary`);
    }

    const destBin = path.join(binDir, "sero");
    const tmpDest = destBin + ".tmp";
    fs.copyFileSync(extractedBin, tmpDest);
    fs.chmodSync(tmpDest, 0o755);
    fs.renameSync(tmpDest, destBin);

    fs.writeFileSync(
      path.join(binDir, "version.json"),
      JSON.stringify(
        {
          repo: opts.repo,
          tag: selected.tag,
          asset: selected.archiveAsset.name,
          sha256: expectedHash,
          installedAt: new Date().toISOString(),
        },
        null,
        2
      )
    );

    return { binaryPath: destBin, tag: selected.tag };
  } finally {
    fs.rmSync(tmpDir, { recursive: true, force: true });
  }
}

function findFileRecursive(dir: string, targetName: string): string | null {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isFile() && entry.name === targetName) {
      return full;
    }
    if (entry.isDirectory()) {
      const found = findFileRecursive(full, targetName);
      if (found) {
        return found;
      }
    }
  }
  return null;
}
