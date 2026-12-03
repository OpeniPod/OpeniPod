package theme

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoadDirectorySortsAndFiltersUntrustedFiles(t *testing.T) {
	dir := t.TempDir()
	write := func(filename, displayName string) {
		t.Helper()
		candidate := Default()
		candidate.Name = displayName
		var data bytes.Buffer
		if err := Encode(&data, candidate); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, filename), data.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("zebra.json", "Zebra")
	write("alpha.json", "Alpha")
	write("beta.json", "Beta")
	write("duplicate-name.json", "Alpha")
	write("ZEBRA.JSON", "Different Name") // casefolded basename ID duplicates zebra
	write("invalid-name.json", "Valid Name")
	write("invalid-json.json", "Temporary")
	write("oversize.json", "Oversize")
	write("symlink-source.json", "Source")
	write("other.txt", "Other")
	write("nonexistent.json", "Temporary")

	if err := os.WriteFile(filepath.Join(dir, "invalid-json.json"), []byte(`{"version":1,"name":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "oversize.json"), bytes.Repeat([]byte(" "), MaxThemeBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "nonexistent.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "directory.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "symlink-source.json"), filepath.Join(dir, "symlink.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "invalid-name.json"), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	first, err := LoadDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}
	second, err := LoadDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("catalog changed between reads: %+v then %+v", first, second)
	}
	// Both zebra and ZEBRA are valid. The lexically first basename wins,
	// so the precise retained spelling remains deterministic.
	want := []string{"ZEBRA", "alpha", "beta", "symlink-source"}
	ids := make([]string, 0, len(first))
	for _, entry := range first {
		ids = append(ids, entry.ID)
		if err := Validate(entry.Theme); err != nil {
			t.Fatalf("invalid catalog entry %q: %v", entry.ID, err)
		}
	}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("catalog IDs = %q, want %q", ids, want)
	}
	if first[0].Theme.Name != "Different Name" {
		t.Fatalf("duplicate basename policy selected %q", first[0].Theme.Name)
	}
}

func TestLoadDirectoryRejectsSymlinkDirectoryAndNonregularRoot(t *testing.T) {
	dir := t.TempDir()
	if entries, err := LoadDirectory(filepath.Join(dir, "not-created")); err != nil || len(entries) != 0 {
		t.Fatalf("missing directory = %+v, %v; want empty catalog", entries, err)
	}
	file := filepath.Join(dir, "not-directory")
	if err := os.WriteFile(file, []byte("text"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadDirectory(file); err == nil {
		t.Fatal("regular file accepted as directory")
	}
	link := filepath.Join(dir, "linked-directory")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadDirectory(link); err == nil {
		t.Fatal("symlink accepted as directory")
	}
}

func TestLoadDirectorySkipsInvalidBasenames(t *testing.T) {
	dir := t.TempDir()
	var b bytes.Buffer
	if err := Encode(&b, Default()); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".hidden.json", " trailing .json", strings.Repeat("a", 65) + ".json"} {
		if err := os.WriteFile(filepath.Join(dir, name), b.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := LoadDirectory(dir); err != nil || len(got) != 0 {
		t.Fatalf("catalog allowed invalid basenames: entries=%+v err=%v", got, err)
	}
}

func TestLoadDirectoryAllowsHumanReadableBasenames(t *testing.T) {
	dir := t.TempDir()
	var b bytes.Buffer
	if err := Encode(&b, Default()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "My Custom Theme.json"), b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := LoadDirectory(dir)
	if err != nil || len(got) != 1 || got[0].ID != "My Custom Theme" {
		t.Fatalf("human-readable theme ID: entries=%+v err=%v", got, err)
	}
}

func TestLoadDirectoryPreservesValidThemeData(t *testing.T) {
	dir := t.TempDir()
	candidate := Default()
	candidate.Name = "Custom Theme"
	candidate.NowPlaying.Artwork = "vinyl"
	candidate.NowPlaying.VinylPalette = []string{"#E0ACD0", "#224466"}
	candidate.NowPlaying.Order[0], candidate.NowPlaying.Order[1] = candidate.NowPlaying.Order[1], candidate.NowPlaying.Order[0]
	var data bytes.Buffer
	if err := Encode(&data, candidate); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "custom.json"), data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	entries, err := LoadDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].ID != "custom" || !reflect.DeepEqual(entries[0].Theme, candidate) {
		t.Fatalf("catalog lost custom theme data: %+v", entries)
	}
}
