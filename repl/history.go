package repl

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const maxHistoryEntries = 1000

// History stores submitted single- and multi-line REPL expressions and supports
// Up/Down navigation with unsent draft preservation and optional file persistence.
type History struct {
	entries  []string
	index    int
	draft    string
	filePath string
}

// NewHistory creates a History, loading prior entries from filePath if non-empty.
func NewHistory(filePath string) *History {
	h := &History{
		filePath: filePath,
	}
	if filePath != "" {
		h.load()
	}
	h.index = len(h.entries)
	return h
}

// DefaultHistoryPath returns ~/.lm_history or "" if the home directory cannot be resolved.
func DefaultHistoryPath() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".lm_history")
}

// Add records a submitted expression (ignoring empty inputs and consecutive duplicates)
// and resets navigation to the end of history.
func (h *History) Add(entry string) {
	entry = trimTrailingBlankLinesStr(entry)
	if strings.TrimSpace(entry) == "" {
		h.ResetNav()
		return
	}
	if len(h.entries) > 0 && h.entries[len(h.entries)-1] == entry {
		h.ResetNav()
		return
	}
	h.entries = append(h.entries, entry)
	if len(h.entries) > maxHistoryEntries {
		h.entries = h.entries[len(h.entries)-maxHistoryEntries:]
	}
	h.ResetNav()
	if h.filePath != "" {
		h.appendToFile(entry)
	}
}

// Prev steps backward in history. When stepping back from the live prompt, currentDraft
// is saved so stepping all the way forward with Next restores it.
func (h *History) Prev(currentDraft string) (string, bool) {
	if len(h.entries) == 0 || h.index <= 0 {
		return "", false
	}
	if h.index == len(h.entries) {
		h.draft = currentDraft
	}
	h.index--
	return h.entries[h.index], true
}

// Next steps forward in history, restoring the saved draft when returning past the latest entry.
func (h *History) Next() (string, bool) {
	if h.index >= len(h.entries) {
		return "", false
	}
	h.index++
	if h.index == len(h.entries) {
		return h.draft, true
	}
	return h.entries[h.index], true
}

// ResetNav resets the navigation cursor to the live prompt position.
func (h *History) ResetNav() {
	h.index = len(h.entries)
	h.draft = ""
}

// Len returns the number of stored entries.
func (h *History) Len() int {
	return len(h.entries)
}

func (h *History) load() {
	f, err := os.Open(h.filePath)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var entry string
		if err := json.Unmarshal([]byte(line), &entry); err == nil && strings.TrimSpace(entry) != "" {
			h.entries = append(h.entries, entry)
		}
	}
	if len(h.entries) > maxHistoryEntries {
		h.entries = h.entries[len(h.entries)-maxHistoryEntries:]
	}
}

func (h *History) appendToFile(entry string) {
	data, err := json.Marshal(entry)
	if err != nil {
		return
	}
	f, err := os.OpenFile(h.filePath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(data, '\n'))
}

func trimTrailingBlankLinesStr(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	end := len(lines)
	for end > 0 && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	return strings.Join(lines[:end], "\n")
}
