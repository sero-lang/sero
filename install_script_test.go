package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func buildTestArchive(t *testing.T, scriptBody string) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)
	data := []byte(scriptBody)
	require.NoError(t, tw.WriteHeader(&tar.Header{
		Name: "sero",
		Mode: 0o755,
		Size: int64(len(data)),
	}))
	_, err := tw.Write(data)
	require.NoError(t, err)
	require.NoError(t, tw.Close())
	require.NoError(t, gw.Close())

	sum := sha256.Sum256(buf.Bytes())
	return buf.Bytes(), hex.EncodeToString(sum[:])
}

func TestInstallScript(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("install.sh supports linux and darwin")
	}
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl not available")
	}

	tag := "v0.1.0-alpha.9"
	ver := "0.1.0-alpha.9"
	archiveName := fmt.Sprintf("sero_%s_%s_%s.tar.gz", ver, runtime.GOOS, runtime.GOARCH)
	archiveBytes, archiveSHA := buildTestArchive(t, "#!/bin/sh\necho \"sero "+ver+" (alpha)\"\n")

	var corruptChecksum atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/sero-lang/sero/releases":
			w.Header().Set("Content-Type", "application/json")
			// Include a newer draft release first and an older published alpha after
			// to verify install.sh skips drafts and picks only the newest published release.
			_, _ = fmt.Fprintf(w, `[{"tag_name":"v9.9.9","draft":true,"prerelease":false},{"tag_name":"%s","draft":false,"prerelease":true},{"tag_name":"v0.1.0-alpha.1","draft":false,"prerelease":true}]`, tag)
		case fmt.Sprintf("/sero-lang/sero/releases/download/%s/%s", tag, archiveName):
			_, _ = w.Write(archiveBytes)
		case fmt.Sprintf("/sero-lang/sero/releases/download/%s/checksums.txt", tag):
			sha := archiveSHA
			if corruptChecksum.Load() {
				sha = "0000000000000000000000000000000000000000000000000000000000000000"
			}
			_, _ = fmt.Fprintf(w, "%s  %s\n", sha, archiveName)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	runInstall := func(t *testing.T, installDir, pinnedVersion string) ([]byte, error) {
		t.Helper()
		cmd := exec.Command("sh", "install.sh")
		cmd.Env = append(os.Environ(),
			"SERO_API_URL="+srv.URL,
			"SERO_DOWNLOAD_URL="+srv.URL,
			"SERO_INSTALL_DIR="+installDir,
			"SERO_VERSION="+pinnedVersion,
		)
		return cmd.CombinedOutput()
	}

	t.Run("auto-resolves latest non-draft alpha release and verifies sha256", func(t *testing.T) {
		corruptChecksum.Store(false)
		installDir := filepath.Join(t.TempDir(), "bin")

		out, err := runInstall(t, installDir, "")
		require.NoError(t, err, "install.sh output:\n%s", string(out))
		assert.Contains(t, string(out), "Downloading Sero "+tag)
		assert.Contains(t, string(out), "sero "+ver+" (alpha)")
		assert.Contains(t, string(out), "export PATH=\""+installDir+":$PATH\"")

		installed := filepath.Join(installDir, "sero")
		info, err := os.Stat(installed)
		require.NoError(t, err)
		assert.NotZero(t, info.Mode()&0o111)
	})

	t.Run("supports pinned SERO_VERSION without leading v", func(t *testing.T) {
		corruptChecksum.Store(false)
		installDir := filepath.Join(t.TempDir(), "bin")

		out, err := runInstall(t, installDir, ver)
		require.NoError(t, err, "install.sh output:\n%s", string(out))
		assert.Contains(t, string(out), "Installed "+filepath.Join(installDir, "sero"))
	})

	t.Run("treats SERO_VERSION=latest as auto-resolved latest release", func(t *testing.T) {
		corruptChecksum.Store(false)
		installDir := filepath.Join(t.TempDir(), "bin")

		out, err := runInstall(t, installDir, "latest")
		require.NoError(t, err, "install.sh output:\n%s", string(out))
		assert.Contains(t, string(out), "Downloading Sero "+tag)
	})

	t.Run("aborts on SHA-256 mismatch without installing binary", func(t *testing.T) {
		corruptChecksum.Store(true)
		installDir := filepath.Join(t.TempDir(), "bin")

		out, err := runInstall(t, installDir, "")
		require.Error(t, err)
		assert.Contains(t, string(out), "SHA-256 mismatch")
		_, statErr := os.Stat(filepath.Join(installDir, "sero"))
		assert.True(t, os.IsNotExist(statErr))
	})
}
