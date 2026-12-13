package pkgmgr

import (
	"fmt"
	"strconv"
	"strings"
)

// Semver represents a parsed SemVer 2.0.0 tag with a leading 'v' (e.g. "v0.2.1", "v1.0.0-rc.1").
type Semver struct {
	Major      int
	Minor      int
	Patch      int
	Prerelease string
	Build      string
	Raw        string
}

// ParseSemver parses a strict Sero/Go-style semver tag starting with 'v'
// (vMAJOR.MINOR.PATCH[-PRERELEASE][+BUILD]).
func ParseSemver(raw string) (Semver, error) {
	if raw == "" || raw[0] != 'v' {
		return Semver{}, fmt.Errorf("invalid semver %q: must start with 'v' (e.g. v0.1.0)", raw)
	}
	rest := raw[1:]

	var build string
	if idx := strings.IndexByte(rest, '+'); idx >= 0 {
		build = rest[idx+1:]
		if !isValidBuildMetadata(build) {
			return Semver{}, fmt.Errorf("invalid semver %q: invalid build metadata %q", raw, build)
		}
		rest = rest[:idx]
	}

	var pre string
	if idx := strings.IndexByte(rest, '-'); idx >= 0 {
		pre = rest[idx+1:]
		if !isValidPrerelease(pre) {
			return Semver{}, fmt.Errorf("invalid semver %q: invalid prerelease %q", raw, pre)
		}
		rest = rest[:idx]
	}

	parts := strings.Split(rest, ".")
	if len(parts) != 3 {
		return Semver{}, fmt.Errorf("invalid semver %q: expected vMAJOR.MINOR.PATCH", raw)
	}
	major, err := parseSemverUint(parts[0])
	if err != nil {
		return Semver{}, fmt.Errorf("invalid semver %q: major %w", raw, err)
	}
	minor, err := parseSemverUint(parts[1])
	if err != nil {
		return Semver{}, fmt.Errorf("invalid semver %q: minor %w", raw, err)
	}
	patch, err := parseSemverUint(parts[2])
	if err != nil {
		return Semver{}, fmt.Errorf("invalid semver %q: patch %w", raw, err)
	}

	return Semver{
		Major:      major,
		Minor:      minor,
		Patch:      patch,
		Prerelease: pre,
		Build:      build,
		Raw:        raw,
	}, nil
}

// String returns the canonical string representation of v.
func (v Semver) String() string {
	if v.Raw != "" {
		return v.Raw
	}
	base := fmt.Sprintf("v%d.%d.%d", v.Major, v.Minor, v.Patch)
	if v.Prerelease != "" {
		base += "-" + v.Prerelease
	}
	if v.Build != "" {
		base += "+" + v.Build
	}
	return base
}

// MajorSeries returns the MVS compatibility series (0 for v0.x, 1 for v1.x, etc.).
func (v Semver) MajorSeries() int {
	return v.Major
}

// CompatibleWith reports whether v and other share the same major version series.
func (v Semver) CompatibleWith(other Semver) bool {
	return v.Major == other.Major
}

// Compare compares v and other according to SemVer 2.0.0 precedence rules,
// returning -1 if v < other, 0 if v == other, and +1 if v > other.
// Build metadata is ignored for precedence.
func (v Semver) Compare(other Semver) int {
	if v.Major != other.Major {
		return cmpInt(v.Major, other.Major)
	}
	if v.Minor != other.Minor {
		return cmpInt(v.Minor, other.Minor)
	}
	if v.Patch != other.Patch {
		return cmpInt(v.Patch, other.Patch)
	}
	if v.Prerelease == other.Prerelease {
		return 0
	}
	if v.Prerelease == "" {
		return 1
	}
	if other.Prerelease == "" {
		return -1
	}
	return comparePrerelease(v.Prerelease, other.Prerelease)
}

func comparePrerelease(a, b string) int {
	aParts := strings.Split(a, ".")
	bParts := strings.Split(b, ".")
	n := len(aParts)
	if len(bParts) < n {
		n = len(bParts)
	}
	for i := 0; i < n; i++ {
		if aParts[i] == bParts[i] {
			continue
		}
		aNum, aIsNum := tryUint(aParts[i])
		bNum, bIsNum := tryUint(bParts[i])
		switch {
		case aIsNum && bIsNum:
			return cmpInt(aNum, bNum)
		case aIsNum && !bIsNum:
			return -1
		case !aIsNum && bIsNum:
			return 1
		default:
			if aParts[i] < bParts[i] {
				return -1
			}
			return 1
		}
	}
	return cmpInt(len(aParts), len(bParts))
}

func parseSemverUint(s string) (int, error) {
	if s == "" {
		return 0, fmt.Errorf("version component is empty")
	}
	if len(s) > 1 && s[0] == '0' {
		return 0, fmt.Errorf("component %q must not have leading zeros", s)
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, fmt.Errorf("component %q must be digits", s)
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("component %q out of range", s)
	}
	return n, nil
}

func isValidPrerelease(s string) bool {
	if s == "" {
		return false
	}
	for _, ident := range strings.Split(s, ".") {
		if ident == "" {
			return false
		}
		allDigits := true
		for i := 0; i < len(ident); i++ {
			ch := ident[i]
			if ch >= '0' && ch <= '9' {
				continue
			}
			allDigits = false
			if !((ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '-') {
				return false
			}
		}
		if allDigits && len(ident) > 1 && ident[0] == '0' {
			return false
		}
	}
	return true
}

func isValidBuildMetadata(s string) bool {
	if s == "" {
		return false
	}
	for _, ident := range strings.Split(s, ".") {
		if ident == "" {
			return false
		}
		for i := 0; i < len(ident); i++ {
			ch := ident[i]
			if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '-') {
				return false
			}
		}
	}
	return true
}

func tryUint(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, false
	}
	return n, true
}

func cmpInt(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// IsValidCommitRev reports whether s is a valid git commit SHA (7..64 hex chars).
func IsValidCommitRev(s string) bool {
	if len(s) < 7 || len(s) > 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')) {
			return false
		}
	}
	return true
}

// IsValidSHA256 reports whether s is a canonical 64-character lowercase hex SHA-256 digest.
func IsValidSHA256(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f')) {
			return false
		}
	}
	return true
}
