package theme

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
)

func TestDefaultMatchesPlayerAndRoundTrips(t *testing.T) {
	theme := Default()
	if err := Validate(theme); err != nil {
		t.Fatalf("default invalid: %v", err)
	}
	if theme.Version != 1 || theme.Name != "Vinyl" || theme.BodySize != 13 ||
		theme.SmallSize != 10 || theme.TitleSize != 19 || theme.Margin != 16 ||
		theme.TrackRowHeight != 33 || theme.TrackGap != 2 || theme.NowPlaying.Artwork != "vinyl" || theme.NowPlaying.ArtworkSize != 208 {
		t.Fatalf("default differs from built-in player: %+v", theme)
	}
	wantVinylPalette := []string{
		"#C49391", "#CAA390", "#D0BA8E", "#AAB394", "#A2B5B8",
		"#A1AABB", "#ACA0B6", "#C1A1AD", "#BBB9B4", "#AB8A76",
		"#D8C8AE", "#D8B8A0", "#BD8B7D", "#B5A7A1", "#9CB5AC",
	}
	if theme.NowPlaying.VinylColor != wantVinylPalette[0] ||
		!reflect.DeepEqual(theme.NowPlaying.VinylPalette, wantVinylPalette) {
		t.Fatalf("default vinyl palette = %v, want %v", theme.NowPlaying.VinylPalette, wantVinylPalette)
	}
	wantColors := Colors{
		Background: "#100F0F", Panel: "#24211F", Selected: "#342B28",
		Text: "#EFE8DF", Muted: "#9E938A", Accent: "#B26C58",
		Error: "#FF8484", ErrorPanel: "#3B232D", Progress: "#514A46", Paused: "#D5AA70",
	}
	if theme.Colors != wantColors {
		t.Fatalf("default colors = %+v, want %+v", theme.Colors, wantColors)
	}
	if want := []string{"artwork", "metadata", "progress", "transport", "status", "seek"}; !reflect.DeepEqual(theme.NowPlaying.Order, want) {
		t.Fatalf("default block order = %q, want %q", theme.NowPlaying.Order, want)
	}
	var encoded bytes.Buffer
	if err := Encode(&encoded, theme); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(encoded.Bytes(), []byte("\n")) {
		t.Fatal("theme must be terminated with a newline")
	}
	original := bytes.Clone(encoded.Bytes())
	decoded, err := Decode(&encoded)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(theme, decoded) {
		t.Fatalf("decoded theme differs: %+v vs %+v", theme, decoded)
	}
	encoded2 := new(bytes.Buffer)
	if err := Encode(encoded2, decoded); err != nil || !bytes.Equal(encoded2.Bytes(), original) {
		t.Fatalf("re-encoded output changed: %v", err)
	}

	// Default must not share mutable slices between callers.
	theme.NowPlaying.Order[0] = "broken"
	theme.NowPlaying.VinylPalette = append(theme.NowPlaying.VinylPalette, "#112233")
	if got := Default(); got.NowPlaying.Order[0] != "artwork" || !reflect.DeepEqual(got.NowPlaying.VinylPalette, wantVinylPalette) {
		t.Fatalf("default returned shared slices: %+v", got.NowPlaying)
	}
}

func TestCustomThemeRoundTripAndNilPalette(t *testing.T) {
	custom := Default()
	custom.Name = "Blue · 夜"
	custom.BodySize, custom.SmallSize, custom.TitleSize = 11, 8, 20
	custom.Margin, custom.TrackRowHeight, custom.TrackGap = 24, 48, 8
	custom.NowPlaying.Order[0], custom.NowPlaying.Order[5] = custom.NowPlaying.Order[5], custom.NowPlaying.Order[0]
	custom.NowPlaying.Artwork, custom.NowPlaying.ArtworkAlign = "vinyl", "right"
	custom.NowPlaying.ArtworkSize = 96
	custom.NowPlaying.ShowArtist, custom.NowPlaying.ShowModes = false, false
	custom.NowPlaying.ShowNeedle, custom.NowPlaying.Animate = false, false
	custom.NowPlaying.VinylPalette = []string{"#abcdef", "#F01234"}
	var buf bytes.Buffer
	if err := Encode(&buf, custom); err != nil {
		t.Fatal(err)
	}
	decoded, err := Decode(&buf)
	if err != nil || !reflect.DeepEqual(decoded, custom) {
		t.Fatalf("custom theme roundtrip failed: decoded=%+v err=%v", decoded, err)
	}

	custom.NowPlaying.VinylPalette = nil
	buf.Reset()
	if err := Encode(&buf, custom); err != nil {
		t.Fatal(err)
	}
	decoded, err = Decode(&buf)
	if err != nil || decoded.NowPlaying.VinylPalette == nil || len(decoded.NowPlaying.VinylPalette) != 0 {
		t.Fatalf("nil palette was not encoded as empty array: palette=%v err=%v", decoded.NowPlaying.VinylPalette, err)
	}
}

func TestValidateRejectsBadFields(t *testing.T) {
	cases := []struct {
		name   string
		modify func(*Theme)
	}{
		{"version", func(t *Theme) { t.Version = 2 }},
		{"empty name", func(t *Theme) { t.Name = "" }},
		{"blank name", func(t *Theme) { t.Name = "  " }},
		{"long name", func(t *Theme) { t.Name = strings.Repeat("N", 65) }},
		{"nonprintable name", func(t *Theme) { t.Name = "Hi\nbye" }},
		{"invalid color", func(t *Theme) { t.Colors.Background = "#GG0011" }},
		{"short color", func(t *Theme) { t.Colors.Panel = "#FFF" }},
		{"missing color", func(t *Theme) { t.Colors.Text = "" }},
		{"invalid vinyl color", func(t *Theme) { t.NowPlaying.VinylColor = "blue" }},
		{"invalid palette entry", func(t *Theme) { t.NowPlaying.VinylPalette = []string{"#T12012"} }},
		{"palette too large", func(t *Theme) { t.NowPlaying.VinylPalette = make([]string, 16) }},
		{"body too small", func(t *Theme) { t.BodySize = 10 }},
		{"body too large", func(t *Theme) { t.BodySize = 17 }},
		{"small too small", func(t *Theme) { t.SmallSize = 7 }},
		{"small too large", func(t *Theme) { t.SmallSize = 12 }},
		{"title too small", func(t *Theme) { t.TitleSize = 14 }},
		{"title too large", func(t *Theme) { t.TitleSize = 21 }},
		{"margin too small", func(t *Theme) { t.Margin = 7 }},
		{"margin too large", func(t *Theme) { t.Margin = 25 }},
		{"row too small", func(t *Theme) { t.TrackRowHeight = 31 }},
		{"row too large", func(t *Theme) { t.TrackRowHeight = 49 }},
		{"gap too small", func(t *Theme) { t.TrackGap = 1 }},
		{"gap too large", func(t *Theme) { t.TrackGap = 9 }},
		{"artwork size too small", func(t *Theme) { t.NowPlaying.ArtworkSize = 35 }},
		{"artwork size too large", func(t *Theme) { t.NowPlaying.ArtworkSize = 209 }},
		{"unknown artwork", func(t *Theme) { t.NowPlaying.Artwork = "picture" }},
		{"unknown alignment", func(t *Theme) { t.NowPlaying.ArtworkAlign = "top" }},
		{"missing block", func(t *Theme) { t.NowPlaying.Order = t.NowPlaying.Order[:5] }},
		{"duplicate block", func(t *Theme) { t.NowPlaying.Order[0] = "seek" }},
		{"unknown block", func(t *Theme) { t.NowPlaying.Order[0] = "lyrics" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			candidate := Default()
			tc.modify(&candidate)
			if err := Validate(candidate); err == nil {
				t.Fatal("invalid theme passed validation")
			}
			var buf bytes.Buffer
			if err := Encode(&buf, candidate); err == nil || buf.Len() != 0 {
				t.Fatalf("Encode wrote invalid theme (%d bytes): %v", buf.Len(), err)
			}
		})
	}
}

func TestDecodeStrictShapeAndSize(t *testing.T) {
	var buf bytes.Buffer
	if err := Encode(&buf, Default()); err != nil {
		t.Fatal(err)
	}
	valid := buf.String()
	emptyPalette := Default()
	emptyPalette.NowPlaying.VinylPalette = []string{}
	buf.Reset()
	if err := Encode(&buf, emptyPalette); err != nil {
		t.Fatal(err)
	}
	nullPalette := strings.Replace(buf.String(), `"vinyl_palette": []`, `"vinyl_palette": null`, 1)
	cases := []struct{ name, json string }{
		{"unknown field", strings.Replace(valid, `"name":`, `"unexpected": false, "name":`, 1)},
		{"duplicate top field", strings.Replace(valid, `"name":`, `"name": "first", "name":`, 1)},
		{"case alias", strings.Replace(valid, `"name":`, `"Name":`, 1)},
		{"duplicate nested field", strings.Replace(valid, `"accent":`, `"accent": "#000000", "accent":`, 1)},
		{"missing name", strings.Replace(valid, `"name": "Vinyl",`, ``, 1)},
		{"missing boolean", strings.Replace(valid, `"animate": true,`, ``, 1)},
		{"wrong string type", strings.Replace(valid, `"name": "Vinyl"`, `"name": true`, 1)},
		{"wrong boolean type", strings.Replace(valid, `"show_modes": true`, `"show_modes": "yes"`, 1)},
		{"fractional integer", strings.Replace(valid, `"margin": 16`, `"margin": 16.0`, 1)},
		{"exponent integer", strings.Replace(valid, `"margin": 16`, `"margin": 1.6e1`, 1)},
		{"null array", nullPalette},
		{"duplicate order", strings.Replace(valid, `"metadata",`, `"artwork",`, 1)},
		{"invalid version", strings.Replace(valid, `"version": 1`, `"version": 99`, 1)},
		{"trailing object", valid + ` {}`},
		{"trailing garbage", valid + `oops`},
		{"truncated", valid[:len(valid)/2]},
		{"oversized", strings.Repeat(" ", MaxThemeBytes+1)},
		{"invalid UTF8", string([]byte{0xff, 0xfe})},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Decode(strings.NewReader(tc.json)); err == nil {
				t.Fatal("invalid JSON was accepted")
			}
		})
	}
}

func TestDecodeRejectsNilReaderAndEncodeRejectsWriterFailures(t *testing.T) {
	if _, err := Decode(nil); err == nil {
		t.Fatal("nil Decode reader accepted")
	}
	if err := Encode(nil, Default()); err == nil {
		t.Fatal("nil Encode writer accepted")
	}
	wantErr := errors.New("write failed")
	if err := Encode(writerFunc(func(p []byte) (int, error) { return 0, wantErr }), Default()); !errors.Is(err, wantErr) {
		t.Fatalf("Encode writer error = %v", err)
	}
	if err := Encode(writerFunc(func(p []byte) (int, error) { return 0, nil }), Default()); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("Encode short write error = %v", err)
	}
	if _, err := Decode(readerFunc(func(p []byte) (int, error) { return 0, wantErr })); !errors.Is(err, wantErr) {
		t.Fatalf("Decode reader error = %v", err)
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

func TestJSONUsesSnakeCaseFields(t *testing.T) {
	var buf bytes.Buffer
	if err := Encode(&buf, Default()); err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(buf.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"version", "name", "colors", "body_size", "small_size", "title_size", "margin", "track_row_height", "track_gap", "now_playing"} {
		if _, ok := doc[key]; !ok {
			t.Errorf("missing key %q", key)
		}
	}
}
