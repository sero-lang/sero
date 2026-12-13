package pkgmgr

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseAndFormatLockfile(t *testing.T) {
	const (
		sha1 = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
		sha2 = "2c26b46b68ffc68ff99b453c1d30413413422d706483bfa0f98a5e886266e7ae"
	)
	src := `lock_version 1

packages
    pkg {
        :name "github.com/bob/sero-web"
        :version "v0.2.1"
        :git "https://github.com/bob/sero-web.git"
        :rev "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b"
        :sha256 "` + sha1 + `"
    }
    pkg {
        :name "github.com/carol/sero-pg"
        :git "https://github.com/carol/sero-pg.git"
        :rev "a1b2c3d4e5f6789012345678901234567890abcd"
        :sha256 "` + sha2 + `"
    }
`

	lf, err := ParseLockfile(src, LockFile)
	require.NoError(t, err)
	assert.Equal(t, 1, lf.Version)
	require.Len(t, lf.Packages, 2)

	web, ok := lf.Find("github.com/bob/sero-web")
	require.True(t, ok)
	assert.Equal(t, "v0.2.1", web.Version)
	assert.Equal(t, sha1, web.SHA256)

	pg, ok := lf.Find("github.com/carol/sero-pg")
	require.True(t, ok)
	assert.Equal(t, "", pg.Version)
	assert.Equal(t, sha2, pg.SHA256)

	_, ok = lf.Find("github.com/missing/pkg")
	assert.False(t, ok)

	formatted := FormatLockfile(lf)
	reparsed, err := ParseLockfile(formatted, LockFile)
	require.NoError(t, err)
	assert.Equal(t, formatted, FormatLockfile(reparsed))
	assert.Equal(t, lf.Packages, reparsed.Packages)
}

func TestParseLockfileErrors(t *testing.T) {
	const validSHA = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

	cases := []struct {
		name    string
		src     string
		wantErr string
	}{
		{
			name:    "missing lock_version",
			src:     "packages\n",
			wantErr: "missing required `lock_version`",
		},
		{
			name:    "unsupported lock_version",
			src:     "lock_version 99\n",
			wantErr: "unsupported lock_version 99",
		},
		{
			name:    "unknown section",
			src:     "lock_version 1\nextra\n",
			wantErr: "unknown lockfile section \"extra\"",
		},
		{
			name:    "unknown pkg field",
			src:     "lock_version 1\npackages\n    pkg {:name \"github.com/a/b\" :git \"https://github.com/a/b.git\" :rev \"a1b2c3d\" :sha256 \"" + validSHA + "\" :extra \"x\"}\n",
			wantErr: "unknown lockfile pkg field :extra",
		},
		{
			name:    "missing sha256",
			src:     "lock_version 1\npackages\n    pkg {:name \"github.com/a/b\" :git \"https://github.com/a/b.git\" :rev \"a1b2c3d\"}\n",
			wantErr: "missing required :sha256",
		},
		{
			name:    "invalid sha256",
			src:     "lock_version 1\npackages\n    pkg {:name \"github.com/a/b\" :git \"https://github.com/a/b.git\" :rev \"a1b2c3d\" :sha256 \"deadbeef\"}\n",
			wantErr: "invalid :sha256",
		},
		{
			name:    "duplicate locked package",
			src:     "lock_version 1\npackages\n    pkg {:name \"github.com/a/b\" :git \"https://github.com/a/b.git\" :rev \"a1b2c3d\" :sha256 \"" + validSHA + "\"}\n    pkg {:name \"github.com/a/b\" :git \"https://github.com/a/b.git\" :rev \"a1b2c3d\" :sha256 \"" + validSHA + "\"}\n",
			wantErr: "duplicate locked package entry",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseLockfile(tc.src, LockFile)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}
