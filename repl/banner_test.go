package repl

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFormatBanner(t *testing.T) {
	t.Run("outside package", func(t *testing.T) {
		got := FormatBanner("0.1.0-alpha.1", "")
		assert.Equal(t,
			"Sero 0.1.0-alpha.1 (alpha)\nAlt+Enter for newline, Ctrl+C to cancel, Ctrl+D to exit.\n",
			got,
		)
		assert.NotContains(t, got, "\x1b[")
	})

	t.Run("inside package", func(t *testing.T) {
		got := FormatBanner("0.1.0-alpha.1", "github.com/alice/my_app")
		assert.Equal(t,
			"Sero 0.1.0-alpha.1 (alpha)\nPackage: github.com/alice/my_app\nAlt+Enter for newline, Ctrl+C to cancel, Ctrl+D to exit.\n",
			got,
		)
	})

	t.Run("empty version falls back to dev", func(t *testing.T) {
		got := FormatBanner("  ", "")
		assert.Equal(t,
			"Sero dev (alpha)\nAlt+Enter for newline, Ctrl+C to cancel, Ctrl+D to exit.\n",
			got,
		)
	})
}

func TestSessionPackageName(t *testing.T) {
	t.Run("outside pkg.xdn project", func(t *testing.T) {
		dir := t.TempDir()
		orig, err := os.Getwd()
		require.NoError(t, err)
		require.NoError(t, os.Chdir(dir))
		defer func() { _ = os.Chdir(orig) }()

		session, err := NewSession()
		require.NoError(t, err)
		assert.Equal(t, "", session.PackageName())
	})

	t.Run("inside pkg.xdn project", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "pkg.xdn"), []byte("name \"demo\"\nuri \"https://github.com/alice/demo\"\n"), 0o644))

		orig, err := os.Getwd()
		require.NoError(t, err)
		require.NoError(t, os.Chdir(dir))
		defer func() { _ = os.Chdir(orig) }()

		session, err := NewSession()
		require.NoError(t, err)
		assert.Equal(t, "github.com/alice/demo", session.PackageName())
	})
}

func TestNonTTYOmitsBanner(t *testing.T) {
	session, err := NewSession()
	require.NoError(t, err)

	var out bytes.Buffer
	runNonTTY(session, strings.NewReader("1.+ 2\n"), &out)
	assert.Equal(t, "3 : Int\n", out.String())
}
