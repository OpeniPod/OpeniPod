package theme

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Entry identifies a theme by its JSON filename, without the .json extension.
// IDs do not depend on the display name stored in the theme file.
type Entry struct {
	ID    string
	Theme Theme
}

// LoadDirectory lists valid .json themes in stable ID order. A missing
// directory is an empty catalog. Invalid, oversized, unreadable, duplicate,
// symlinked, and nonregular entries are omitted without aborting the catalog.
// The directory itself must be a real directory, not a symlink.
func LoadDirectory(dir string) ([]Entry, error) {
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return []Entry{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("inspect theme directory %q: %w", dir, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("theme directory %q is not a regular directory", dir)
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read theme directory %q: %w", dir, err)
	}

	result := make([]Entry, 0)
	seenIDs := make(map[string]bool)
	seenNames := make(map[string]bool)
	for _, file := range files {
		name := file.Name()
		if !strings.EqualFold(filepath.Ext(name), ".json") {
			continue
		}
		id := name[:len(name)-len(filepath.Ext(name))]
		if !validID(id) || seenIDs[strings.ToLower(id)] {
			continue
		}
		// Check the directory entry and its current inode. Following a symlink
		// at any point in this process must never admit a theme.
		if file.Type()&os.ModeSymlink != 0 || !file.Type().IsRegular() {
			continue
		}
		path := filepath.Join(dir, name)
		before, err := os.Lstat(path)
		if err != nil || !before.Mode().IsRegular() || before.Size() > MaxThemeBytes {
			continue
		}
		opened, err := os.Open(path)
		if err != nil {
			continue
		}
		after, statErr := opened.Stat()
		if statErr != nil || !after.Mode().IsRegular() || !os.SameFile(before, after) {
			_ = opened.Close()
			continue
		}
		t, err := Decode(opened)
		closeErr := opened.Close()
		if err != nil || closeErr != nil {
			continue
		}
		key := strings.ToLower(t.Name)
		if seenNames[key] {
			continue
		}
		seenIDs[strings.ToLower(id)] = true
		seenNames[key] = true
		result = append(result, Entry{ID: id, Theme: t})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result, nil
}

// IDs are display-friendly file basenames, so names such as "My Theme.json"
// remain importable. Reject hidden/control/path components and bound their size.
func validID(s string) bool {
	if !utf8.ValidString(s) || len(s) == 0 || len(s) > 128 ||
		utf8.RuneCountInString(s) > 64 || strings.TrimSpace(s) != s ||
		strings.HasPrefix(s, ".") || strings.ContainsAny(s, "/\\") {
		return false
	}
	for _, r := range s {
		if !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}
