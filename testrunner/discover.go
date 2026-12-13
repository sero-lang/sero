package testrunner

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const testFileSuffix = "_test.sr"

// Discover resolves Go-style test patterns relative to baseDir and returns a
// sorted, deduplicated slice of absolute paths to matching test files.
//
// Supported patterns:
//   - empty patterns slice or "./..." / "...": recursively find *_test.sr under baseDir
//   - "<dir>/...": recursively find *_test.sr under <dir>
//   - "<dir>": find *_test.sr directly inside <dir>
//   - "<file.sr>": run that specific file directly
func Discover(baseDir string, patterns []string) ([]string, error) {
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, err
	}
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}

	seen := make(map[string]bool)
	var files []string
	addFile := func(p string) {
		clean := filepath.Clean(p)
		if !seen[clean] {
			seen[clean] = true
			files = append(files, clean)
		}
	}

	for _, raw := range patterns {
		recursive := false
		pat := raw
		if pat == "..." || pat == "./..." || pat == ".\\..." {
			recursive = true
			pat = "."
		} else if strings.HasSuffix(pat, "/...") || strings.HasSuffix(pat, string(filepath.Separator)+"...") {
			recursive = true
			pat = pat[:len(pat)-4]
			if pat == "" {
				pat = "."
			}
		}

		target := pat
		if !filepath.IsAbs(target) {
			target = filepath.Join(absBase, target)
		}
		target = filepath.Clean(target)

		info, err := os.Stat(target)
		if err != nil {
			return nil, fmt.Errorf("cannot resolve test path %q: %w", raw, err)
		}

		if !info.IsDir() {
			if recursive {
				return nil, fmt.Errorf("recursive pattern %q must refer to a directory", raw)
			}
			addFile(target)
			continue
		}

		if recursive {
			err := filepath.WalkDir(target, func(path string, d fs.DirEntry, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				if d.IsDir() {
					if path != target && strings.HasPrefix(d.Name(), ".") {
						return filepath.SkipDir
					}
					return nil
				}
				if strings.HasSuffix(d.Name(), testFileSuffix) {
					addFile(path)
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
			continue
		}

		entries, err := os.ReadDir(target)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(entry.Name(), testFileSuffix) {
				addFile(filepath.Join(target, entry.Name()))
			}
		}
	}

	sort.Strings(files)
	return files, nil
}

// DisplayPath returns a clean slash-separated path relative to baseDir when possible.
func DisplayPath(baseDir, filePath string) string {
	absBase, errBase := filepath.Abs(baseDir)
	absFile, errFile := filepath.Abs(filePath)
	if errBase == nil && errFile == nil {
		if rel, err := filepath.Rel(absBase, absFile); err == nil && !strings.HasPrefix(rel, "..") {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.ToSlash(filePath)
}
