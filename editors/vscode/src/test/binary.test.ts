import * as assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import * as crypto from "node:crypto";
import * as fs from "node:fs";
import * as http from "node:http";
import * as os from "node:os";
import * as path from "node:path";
import { describe, it } from "node:test";
import {
  downloadAndVerifyRelease,
  GitHubRelease,
  parseChecksumsTxt,
  resolveLocalBinary,
  selectReleaseAsset,
  verifySha256,
} from "../binary";

function makeExecutable(filePath: string, content = "#!/bin/sh\necho ok\n"): void {
  fs.mkdirSync(path.dirname(filePath), { recursive: true });
  fs.writeFileSync(filePath, content);
  fs.chmodSync(filePath, 0o755);
}

describe("resolveLocalBinary precedence", () => {
  it("prefers sero.server.path > PATH > ./sero > globalStorage", () => {
    const root = fs.mkdtempSync(path.join(os.tmpdir(), "sero-bin-test-"));
    try {
      const cfgBin = path.join(root, "custom", "sero");
      const pathDir = path.join(root, "pathbin");
      const pathBin = path.join(pathDir, "sero");
      const wsDir = path.join(root, "ws");
      const wsBin = path.join(wsDir, "sero");
      const storageDir = path.join(root, "storage");
      const storageBin = path.join(storageDir, "bin", "sero");

      makeExecutable(cfgBin);
      makeExecutable(pathBin);
      makeExecutable(wsBin);
      makeExecutable(storageBin);

      assert.equal(
        resolveLocalBinary({
          configuredPath: cfgBin,
          envPath: pathDir,
          workspaceDirs: [wsDir],
          globalStorageDir: storageDir,
          platform: "linux",
        }),
        cfgBin
      );

      assert.equal(
        resolveLocalBinary({
          envPath: pathDir,
          workspaceDirs: [wsDir],
          globalStorageDir: storageDir,
          platform: "linux",
        }),
        pathBin
      );

      assert.equal(
        resolveLocalBinary({
          envPath: "",
          workspaceDirs: [wsDir],
          globalStorageDir: storageDir,
          platform: "linux",
        }),
        wsBin
      );

      assert.equal(
        resolveLocalBinary({
          envPath: "",
          workspaceDirs: [],
          globalStorageDir: storageDir,
          platform: "linux",
        }),
        storageBin
      );
    } finally {
      fs.rmSync(root, { recursive: true, force: true });
    }
  });
});

describe("selectReleaseAsset", () => {
  const releases: GitHubRelease[] = [
    {
      tag_name: "v0.2.0-draft",
      draft: true,
      prerelease: true,
      assets: [
        { name: "sero_0.2.0-draft_linux_amd64.tar.gz", browser_download_url: "https://example/draft" },
        { name: "checksums.txt", browser_download_url: "https://example/cs" },
      ],
    },
    {
      tag_name: "v0.1.0-alpha.2",
      draft: false,
      prerelease: true,
      assets: [
        { name: "sero_0.1.0-alpha.2_linux_amd64.tar.gz", browser_download_url: "https://example/alpha2" },
        { name: "checksums.txt", browser_download_url: "https://example/cs2" },
      ],
    },
    {
      tag_name: "v0.1.0",
      draft: false,
      prerelease: false,
      assets: [
        { name: "sero_0.1.0_linux_amd64.tar.gz", browser_download_url: "https://example/stable" },
        { name: "checksums.txt", browser_download_url: "https://example/cs1" },
      ],
    },
  ];

  it("includes alpha prereleases when includePrerelease=true and skips drafts", () => {
    const sel = selectReleaseAsset(releases, true, "linux", "x64");
    assert.ok(sel);
    assert.equal(sel.tag, "v0.1.0-alpha.2");
    assert.equal(sel.archiveAsset.name, "sero_0.1.0-alpha.2_linux_amd64.tar.gz");
  });

  it("skips prereleases when includePrerelease=false", () => {
    const sel = selectReleaseAsset(releases, false, "linux", "x64");
    assert.ok(sel);
    assert.equal(sel.tag, "v0.1.0");
  });

  it("returns null for unsupported platform", () => {
    assert.equal(selectReleaseAsset(releases, true, "win32", "x64"), null);
  });
});

describe("parseChecksumsTxt and verifySha256", () => {
  it("parses checksums and detects mismatches", () => {
    const payload = Buffer.from("hello sero");
    const hash = crypto.createHash("sha256").update(payload).digest("hex");
    const map = parseChecksumsTxt(`${hash}  sero_0.1.0_linux_amd64.tar.gz\n`);
    assert.equal(map.get("sero_0.1.0_linux_amd64.tar.gz"), hash);
    assert.equal(verifySha256(payload, hash), true);
    assert.equal(verifySha256(Buffer.from("tampered"), hash), false);
  });
});

describe("downloadAndVerifyRelease end-to-end", () => {
  it("downloads, verifies SHA-256, extracts binary, and rejects corrupted checksums", async () => {
    const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "sero-dl-test-"));
    const srcDir = path.join(tmp, "pkg");
    const storageDir = path.join(tmp, "storage");
    fs.mkdirSync(srcDir, { recursive: true });
    makeExecutable(path.join(srcDir, "sero"), "#!/bin/sh\necho sero-test\n");

    const archiveName = "sero_0.1.0-alpha.1_linux_amd64.tar.gz";
    const archivePath = path.join(tmp, archiveName);
    execFileSync("tar", ["-czf", archivePath, "-C", srcDir, "sero"]);
    const archiveBytes = fs.readFileSync(archivePath);
    const validSha = crypto.createHash("sha256").update(archiveBytes).digest("hex");

    let serveBadChecksum = false;
    const server = http.createServer((req, res) => {
      const addr = server.address();
      const port = typeof addr === "object" && addr ? addr.port : 0;
      const base = `http://127.0.0.1:${port}`;
      if (req.url === "/repos/sero-lang/sero/releases") {
        res.setHeader("Content-Type", "application/json");
        res.end(
          JSON.stringify([
            {
              tag_name: "v0.1.0-alpha.1",
              draft: false,
              prerelease: true,
              assets: [
                { name: archiveName, browser_download_url: `${base}/dl/${archiveName}` },
                { name: "checksums.txt", browser_download_url: `${base}/dl/checksums.txt` },
              ],
            },
          ])
        );
        return;
      }
      if (req.url === `/dl/${archiveName}`) {
        res.end(archiveBytes);
        return;
      }
      if (req.url === "/dl/checksums.txt") {
        const digest = serveBadChecksum ? "0".repeat(64) : validSha;
        res.end(`${digest}  ${archiveName}\n`);
        return;
      }
      res.statusCode = 404;
      res.end("not found");
    });

    await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
    const addr = server.address();
    const port = typeof addr === "object" && addr ? addr.port : 0;
    const apiBaseUrl = `http://127.0.0.1:${port}`;

    try {
      const res = await downloadAndVerifyRelease({
        repo: "sero-lang/sero",
        includePrerelease: true,
        globalStorageDir: storageDir,
        platform: "linux",
        arch: "x64",
        apiBaseUrl,
      });
      assert.equal(res.tag, "v0.1.0-alpha.1");
      assert.equal(fs.existsSync(res.binaryPath), true);
      const mode = fs.statSync(res.binaryPath).mode & 0o777;
      assert.equal(mode, 0o755);

      serveBadChecksum = true;
      await assert.rejects(
        () =>
          downloadAndVerifyRelease({
            repo: "sero-lang/sero",
            includePrerelease: true,
            globalStorageDir: path.join(tmp, "storage2"),
            platform: "linux",
            arch: "x64",
            apiBaseUrl,
          }),
        /SHA-256 verification failed/
      );
    } finally {
      server.close();
      fs.rmSync(tmp, { recursive: true, force: true });
    }
  });
});
