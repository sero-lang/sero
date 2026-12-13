package pkgmgr

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
)

const treeHashHeader = "sero-tree-v1\n"

type hashEntry struct {
	relPath string
	absPath string
	mode    fs.FileMode
}

// HashDir computes a deterministic SHA-256 hex digest over all regular files
// and symlinks in dir in sorted slash-path order, skipping any `.git` directory.
// File permissions are normalized to git's 0755/0644 executable-bit distinction
// so hashes are reproducible across umasks and machines.
func HashDir(dir string) (string, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory", dir)
	}

	var entries []hashEntry
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == dir {
			return nil
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		fi, err := os.Lstat(path)
		if err != nil {
			return err
		}
		entries = append(entries, hashEntry{
			relPath: filepath.ToSlash(rel),
			absPath: path,
			mode:    fi.Mode(),
		})
		return nil
	})
	if err != nil {
		return "", err
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].relPath < entries[j].relPath
	})

	h := sha256.New()
	_, _ = io.WriteString(h, treeHashHeader)

	for _, e := range entries {
		switch {
		case e.mode&os.ModeSymlink != 0:
			target, err := os.Readlink(e.absPath)
			if err != nil {
				return "", fmt.Errorf("readlink %s: %w", e.relPath, err)
			}
			_, _ = io.WriteString(h, "L ")
			_, _ = io.WriteString(h, e.relPath)
			_, _ = h.Write([]byte{0})
			_, _ = io.WriteString(h, strconv.Itoa(len(target)))
			_, _ = h.Write([]byte{0})
			_, _ = io.WriteString(h, target)
			_, _ = h.Write([]byte{'\n'})

		case e.mode.IsRegular():
			modeStr := "0644"
			if e.mode&0o111 != 0 {
				modeStr = "0755"
			}
			f, err := os.Open(e.absPath)
			if err != nil {
				return "", fmt.Errorf("open %s: %w", e.relPath, err)
			}
			fi, err := f.Stat()
			if err != nil {
				_ = f.Close()
				return "", fmt.Errorf("stat %s: %w", e.relPath, err)
			}
			_, _ = io.WriteString(h, "F ")
			_, _ = io.WriteString(h, modeStr)
			_, _ = h.Write([]byte{' '})
			_, _ = io.WriteString(h, e.relPath)
			_, _ = h.Write([]byte{0})
			_, _ = io.WriteString(h, strconv.FormatInt(fi.Size(), 10))
			_, _ = h.Write([]byte{0})
			if _, err := io.Copy(h, f); err != nil {
				_ = f.Close()
				return "", fmt.Errorf("read %s: %w", e.relPath, err)
			}
			_ = f.Close()
			_, _ = h.Write([]byte{'\n'})

		default:
			return "", fmt.Errorf("unsupported file type %s in package tree (%s)", e.mode.String(), e.relPath)
		}
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}
