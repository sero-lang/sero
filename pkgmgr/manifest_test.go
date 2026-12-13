package pkgmgr

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseAndFormatManifest(t *testing.T) {
	src := `; Example Sero manifest in XDN
package "github.com/alice/my_web_app"
main "cmd/app.sr"

deps
    web  {:git "github.com/bob/sero-web" :version "v0.2.1"}
    pg   {:git "github.com/carol/sero-pg" :rev "a1b2c3d4e5f6"}
    util {:path "../util"}

dev_deps
    mock {:git "github.com/dave/sero-mock" :version "v0.1.0"}

replace
    ; Direct dep by alias -> string shorthand
    web "../sero-web"
    ; Transitive dep by canonical path -> {:path ...}
    "github.com/carol/sero-util" {:path "../sero-util"}
    ; Git fork replacement
    "github.com/carol/sero-fork" {:git "github.com/alice/sero-fork" :rev "9876543"}
`

	m, err := ParseManifest(src, "pkg.xdn")
	require.NoError(t, err)

	assert.Equal(t, "github.com/alice/my_web_app", m.Package)
	assert.Equal(t, "cmd/app.sr", m.Main)
	require.Len(t, m.Deps, 3)
	assert.Equal(t, DepSpec{Alias: "web", Kind: DepGitVersion, Git: "github.com/bob/sero-web", Version: "v0.2.1"}, m.Deps[0])
	assert.Equal(t, DepSpec{Alias: "pg", Kind: DepGitRev, Git: "github.com/carol/sero-pg", Rev: "a1b2c3d4e5f6"}, m.Deps[1])
	assert.Equal(t, DepSpec{Alias: "util", Kind: DepPath, Path: "../util"}, m.Deps[2])

	require.Len(t, m.DevDeps, 1)
	assert.Equal(t, DepSpec{Alias: "mock", Kind: DepGitVersion, Git: "github.com/dave/sero-mock", Version: "v0.1.0"}, m.DevDeps[0])

	require.Len(t, m.Replace, 3)
	assert.Equal(t, ReplaceRule{Key: "web", KeyIsAlias: true, Target: DepSpec{Kind: DepPath, Path: "../sero-web"}}, m.Replace[0])
	assert.Equal(t, ReplaceRule{Key: "github.com/carol/sero-util", KeyIsAlias: false, Target: DepSpec{Kind: DepPath, Path: "../sero-util"}}, m.Replace[1])
	assert.Equal(t, ReplaceRule{Key: "github.com/carol/sero-fork", KeyIsAlias: false, Target: DepSpec{Kind: DepGitRev, Git: "github.com/alice/sero-fork", Rev: "9876543"}}, m.Replace[2])

	// Canonical formatting round-trips deterministically.
	formatted := FormatManifest(m)
	reparsed, err := ParseManifest(formatted, "pkg.xdn")
	require.NoError(t, err)
	assert.Equal(t, formatted, FormatManifest(reparsed))
	assert.Equal(t, m.Package, reparsed.Package)
	assert.Equal(t, m.Main, reparsed.Main)
	assert.Len(t, reparsed.Deps, 3)
	assert.Equal(t, "pg", reparsed.Deps[0].Alias)
	assert.Equal(t, "util", reparsed.Deps[1].Alias)
	assert.Equal(t, "web", reparsed.Deps[2].Alias)
}

func TestParseManifestValidationErrors(t *testing.T) {
	cases := []struct {
		name    string
		src     string
		wantErr string
	}{
		{
			name:    "missing package declaration",
			src:     "main \"app.sr\"\n",
			wantErr: "missing required `package` declaration",
		},
		{
			name:    "reserved core package path",
			src:     "package \"core/foo\"\n",
			wantErr: "reserved for the standard library",
		},
		{
			name:    "unknown top-level section",
			src:     "package \"app\"\nscripts\n    build \"go build\"\n",
			wantErr: "unknown manifest section \"scripts\"",
		},
		{
			name:    "duplicate deps section",
			src:     "package \"app\"\ndeps\n    a {:path \"../a\"}\ndeps\n    b {:path \"../b\"}\n",
			wantErr: "duplicate \"deps\" section",
		},
		{
			name:    "absolute main entrypoint rejected",
			src:     "package \"app\"\nmain \"/etc/passwd\"\n",
			wantErr: "must be a relative path",
		},
		{
			name:    "escaping main entrypoint rejected",
			src:     "package \"app\"\nmain \"../outside.sr\"\n",
			wantErr: "must stay within the package root",
		},
		{
			name:    "reserved core alias rejected",
			src:     "package \"app\"\ndeps\n    core {:path \"../c\"}\n",
			wantErr: "reserved for the standard library",
		},
		{
			name:    "multi-segment alias with slash rejected",
			src:     "package \"app\"\ndeps\n    web/router {:path \"../w\"}\n",
			wantErr: "must be a single segment",
		},
		{
			name:    "duplicate alias across deps and dev_deps rejected",
			src:     "package \"app\"\ndeps\n    web {:path \"../w\"}\ndev_deps\n    web {:path \"../w2\"}\n",
			wantErr: "duplicate dependency alias \"web\"",
		},
		{
			name:    "unknown spec field rejected",
			src:     "package \"app\"\ndeps\n    web {:git \"github.com/org/web\" :branch \"main\"}\n",
			wantErr: "unknown dependency spec field :branch",
		},
		{
			name:    "mixing :path and :git rejected",
			src:     "package \"app\"\ndeps\n    web {:path \"../w\" :git \"github.com/org/web\"}\n",
			wantErr: ":path cannot be combined",
		},
		{
			name:    "mixing :version and :rev rejected",
			src:     "package \"app\"\ndeps\n    web {:git \"github.com/org/web\" :version \"v1.0.0\" :rev \"a1b2c3d\"}\n",
			wantErr: "cannot specify both :version and :rev",
		},
		{
			name:    "missing :version and :rev on :git rejected",
			src:     "package \"app\"\ndeps\n    web {:git \"github.com/org/web\"}\n",
			wantErr: "must specify either :version or :rev",
		},
		{
			name:    "invalid semver rejected",
			src:     "package \"app\"\ndeps\n    web {:git \"github.com/org/web\" :version \"1.0.0\"}\n",
			wantErr: "invalid semver",
		},
		{
			name:    "invalid rev rejected",
			src:     "package \"app\"\ndeps\n    web {:git \"github.com/org/web\" :rev \"not-hex\"}\n",
			wantErr: "invalid :rev",
		},
		{
			name:    "duplicate replace key rejected",
			src:     "package \"app\"\ndeps\n    web {:path \"../w\"}\nreplace\n    web \"../a\"\n    web \"../b\"\n",
			wantErr: "duplicate replace rule for alias \"web\"",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseManifest(tc.src, "pkg.xdn")
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}

func TestValidateManifestOnDir(t *testing.T) {
	t.Run("rejects :path dependency in remote package", func(t *testing.T) {
		m, err := ParseManifest("package \"github.com/org/lib\"\ndeps\n    local {:path \"../local\"}\n", "")
		require.NoError(t, err)

		err = ValidateManifestOnDir(m, "", false, false)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "remote package")
		assert.Contains(t, err.Error(), ":path")

		// Allowed for local packages.
		require.NoError(t, ValidateManifestOnDir(m, "", true, false))
	})

	t.Run("rejects alias colliding with local directory", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(dir, "web"), 0o755))

		m, err := ParseManifest("package \"my_app\"\ndeps\n    web {:git \"github.com/org/web\" :version \"v0.1.0\"}\n", "")
		require.NoError(t, err)

		err = ValidateManifestOnDir(m, dir, true, false)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "collides with local directory \"web\"")
	})
}
