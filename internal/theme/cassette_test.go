package theme

import (
	"bytes"
	"reflect"
	"testing"
)

func TestCassettePreservesClassicVinylDesign(t *testing.T) {
	cassette := Cassette()
	if cassette.NowPlaying.Artwork != "cassette" {
		t.Fatal("cassette artwork missing")
	}
	var data bytes.Buffer
	if err := Encode(&data, cassette); err != nil {
		t.Fatal(err)
	}
	decoded, err := Decode(&data)
	if err != nil || !reflect.DeepEqual(decoded, cassette) {
		t.Fatalf("cassette JSON: %v", err)
	}
	cassette.Name = Default().Name
	cassette.NowPlaying.Artwork = "vinyl"
	cassette.NowPlaying.ShowNeedle = true
	cassette.Colors = Default().Colors
	if !reflect.DeepEqual(cassette, Default()) {
		t.Fatal("cassette changed shared geometry or controls")
	}
}

func TestPlayerCatalogProvidesCassetteWithoutFiles(t *testing.T) {
	dir := t.TempDir()
	entries, err := LoadPlayerThemes(dir)
	if err != nil || len(entries) != 1 || entries[0].ID != CassetteID {
		t.Fatalf("built-in catalog: %+v / %v", entries, err)
	}
	files, err := LoadDirectory(dir)
	if err != nil || len(files) != 0 {
		t.Fatal("built-in cassette wrote a JSON file")
	}
}
