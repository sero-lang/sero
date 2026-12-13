package pkgmgr

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseSemver(t *testing.T) {
	valid := []struct {
		raw   string
		major int
		minor int
		patch int
		pre   string
		build string
	}{
		{"v0.0.0", 0, 0, 0, "", ""},
		{"v0.2.1", 0, 2, 1, "", ""},
		{"v1.12.3", 1, 12, 3, "", ""},
		{"v2.0.0-alpha.1", 2, 0, 0, "alpha.1", ""},
		{"v1.0.0-rc.1+build.42", 1, 0, 0, "rc.1", "build.42"},
		{"v1.0.0+20130313144700", 1, 0, 0, "", "20130313144700"},
	}
	for _, tc := range valid {
		t.Run(tc.raw, func(t *testing.T) {
			v, err := ParseSemver(tc.raw)
			require.NoError(t, err)
			assert.Equal(t, tc.major, v.Major)
			assert.Equal(t, tc.minor, v.Minor)
			assert.Equal(t, tc.patch, v.Patch)
			assert.Equal(t, tc.pre, v.Prerelease)
			assert.Equal(t, tc.build, v.Build)
			assert.Equal(t, tc.raw, v.String())
		})
	}

	invalid := []string{
		"",
		"1.2.3",
		"v1.2",
		"v1.2.3.4",
		"v01.2.3",
		"v1.02.3",
		"v1.2.03",
		"v1.2.3-",
		"v1.2.3+",
		"v1.2.3-01",
		"v1.2.3-alpha..1",
		"v1.2.3-alpha_1",
		"v-1.0.0",
	}
	for _, raw := range invalid {
		t.Run("invalid_"+raw, func(t *testing.T) {
			_, err := ParseSemver(raw)
			require.Error(t, err)
		})
	}
}

func TestSemverCompareAndCompatibility(t *testing.T) {
	ordered := []string{
		"v0.0.1",
		"v0.1.0",
		"v0.2.0",
		"v0.10.0",
		"v1.0.0-alpha",
		"v1.0.0-alpha.1",
		"v1.0.0-alpha.beta",
		"v1.0.0-beta",
		"v1.0.0-beta.2",
		"v1.0.0-beta.11",
		"v1.0.0-rc.1",
		"v1.0.0",
		"v1.0.1",
		"v1.2.0",
		"v2.0.0",
	}

	for i := 0; i < len(ordered); i++ {
		vi, err := ParseSemver(ordered[i])
		require.NoError(t, err)
		assert.Equal(t, 0, vi.Compare(vi))
		for j := i + 1; j < len(ordered); j++ {
			vj, err := ParseSemver(ordered[j])
			require.NoError(t, err)
			assert.Equal(t, -1, vi.Compare(vj), "%s should be < %s", ordered[i], ordered[j])
			assert.Equal(t, 1, vj.Compare(vi), "%s should be > %s", ordered[j], ordered[i])
		}
	}

	t.Run("build metadata ignored in comparison", func(t *testing.T) {
		a, err := ParseSemver("v1.2.3+build.1")
		require.NoError(t, err)
		b, err := ParseSemver("v1.2.3+build.2")
		require.NoError(t, err)
		assert.Equal(t, 0, a.Compare(b))
	})

	t.Run("major series compatibility", func(t *testing.T) {
		v01, _ := ParseSemver("v0.1.0")
		v09, _ := ParseSemver("v0.9.5")
		v10, _ := ParseSemver("v1.0.0")
		v19, _ := ParseSemver("v1.9.0")
		v20, _ := ParseSemver("v2.0.0")

		assert.True(t, v01.CompatibleWith(v09))
		assert.True(t, v10.CompatibleWith(v19))
		assert.False(t, v09.CompatibleWith(v10))
		assert.False(t, v19.CompatibleWith(v20))
	})
}

func TestCommitRevAndSHA256Validation(t *testing.T) {
	assert.True(t, IsValidCommitRev("a1b2c3d"))
	assert.True(t, IsValidCommitRev("9f86d081884c7d659a2feaa0c55ad015a3bf4f1b"))
	assert.True(t, IsValidCommitRev("A1B2C3D4E5F6"))
	assert.False(t, IsValidCommitRev("abc123"))
	assert.False(t, IsValidCommitRev("zzzzzzz"))
	assert.False(t, IsValidCommitRev(""))

	assert.True(t, IsValidSHA256("e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"))
	assert.False(t, IsValidSHA256("E3B0C44298FC1C149AFBF4C8996FB92427AE41E4649B934CA495991B7852B855"))
	assert.False(t, IsValidSHA256("e3b0c442"))
	assert.False(t, IsValidSHA256("g3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"))
}
