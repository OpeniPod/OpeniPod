// Package theme defines the versioned, portable JSON format for OpeniPod themes.
// A theme is data only: validation does not depend on window, player or app state.
package theme

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// Version keeps ordinary exports compatible with the original player.
	Version = 1
	// PositionedVersion adds movable individual Now Playing elements.
	PositionedVersion = 2
	// PositionScale describes positions in hundredths of the available percent.
	PositionScale = 10000
	// MaxThemeBytes bounds memory use when reading untrusted theme files.
	MaxThemeBytes = 64 << 10
)

// Colors defines every customizable color in the built-in player palette.
// Color values use the six-digit #RRGGBB notation.
type Colors struct {
	Background string `json:"background"`
	Panel      string `json:"panel"`
	Selected   string `json:"selected"`
	Text       string `json:"text"`
	Muted      string `json:"muted"`
	Accent     string `json:"accent"`
	Error      string `json:"error"`
	ErrorPanel string `json:"error_panel"`
	Progress   string `json:"progress"`
	Paused     string `json:"paused"`
}

// Position anchors the top-left corner in the space available after
// subtracting the element's own size. The same file fits different phones.
type Position struct {
	ID string `json:"id"`
	X  int    `json:"x"`
	Y  int    `json:"y"`
}

// NowPlaying configures the order and appearance of the player screen.
// Order is a permutation of artwork, metadata, status, seek, progress, transport.
// The legacy seek block and seek_height remain accepted for v1 compatibility;
// modern playback uses the interactive progress bar instead.
type NowPlaying struct {
	Order           []string   `json:"order"`
	Artwork         string     `json:"artwork"`
	ArtworkSize     int        `json:"artwork_size"`
	MetadataHeight  int        `json:"metadata_height"`
	TransportHeight int        `json:"transport_height"`
	SeekHeight      int        `json:"seek_height"`
	ProgressHeight  int        `json:"progress_height"`
	BlockGap        int        `json:"block_gap"`
	ArtworkAlign    string     `json:"artwork_align"`
	ShowArtist      bool       `json:"show_artist"`
	ShowModes       bool       `json:"show_modes"`
	ShowNeedle      bool       `json:"show_needle"`
	Animate         bool       `json:"animate"`
	VinylColor      string     `json:"vinyl_color"`
	VinylPalette    []string   `json:"vinyl_palette"`
	Positions       []Position `json:"positions,omitempty"`
}

// Theme is a complete validated theme file. Only version 2 uses positions.
// Font sizes and geometry are logical units at the reference display scale.
type Theme struct {
	Version         int        `json:"version"`
	Name            string     `json:"name"`
	BackgroundStyle string     `json:"background_style,omitempty"`
	Colors          Colors     `json:"colors"`
	BodySize        int        `json:"body_size"`
	SmallSize       int        `json:"small_size"`
	TitleSize       int        `json:"title_size"`
	Margin          int        `json:"margin"`
	TrackRowHeight  int        `json:"track_row_height"`
	TrackGap        int        `json:"track_gap"`
	NowPlaying      NowPlaying `json:"now_playing"`
}

// UsesCassetteBackground preserves the artwork-based default of older themes.
func (t Theme) UsesCassetteBackground() bool {
	if t.BackgroundStyle == "" {
		return t.NowPlaying.Artwork == "cassette"
	}
	return t.BackgroundStyle == "cassette"
}

// Default provides the built-in vinyl-first player design.
// Every call returns fresh slices that callers can modify independently.
func Default() Theme {
	return Theme{
		Version: Version,
		Name:    "Vinyl",
		Colors: Colors{
			Background: "#100F0F",
			Panel:      "#24211F",
			Selected:   "#342B28",
			Text:       "#EFE8DF",
			Muted:      "#9E938A",
			Accent:     "#B26C58",
			Error:      "#FF8484",
			ErrorPanel: "#3B232D",
			Progress:   "#514A46",
			Paused:     "#D5AA70",
		},
		BodySize:       13,
		SmallSize:      10,
		TitleSize:      19,
		Margin:         16,
		TrackRowHeight: 33,
		TrackGap:       2,
		NowPlaying: NowPlaying{
			Order:          []string{"artwork", "metadata", "progress", "transport", "status", "seek"},
			Artwork:        "vinyl",
			ArtworkSize:    208,
			MetadataHeight: 44, TransportHeight: 40, SeekHeight: 24, ProgressHeight: 6, BlockGap: 6,
			ArtworkAlign: "center",
			ShowArtist:   true,
			ShowModes:    true,
			ShowNeedle:   true,
			Animate:      true,
			VinylColor:   "#C49391",
			VinylPalette: []string{
				"#C49391", "#CAA390", "#D0BA8E", "#AAB394", "#A2B5B8",
				"#A1AABB", "#ACA0B6", "#C1A1AD", "#BBB9B4", "#AB8A76",
				"#D8C8AE", "#D8B8A0", "#BD8B7D", "#B5A7A1", "#9CB5AC",
			},
		},
	}
}

// Validate checks a complete theme regardless of its source (JSON or editor).
func Validate(t Theme) error {
	switch t.Version {
	case Version:
		if t.NowPlaying.Positions != nil {
			return errors.New("now_playing.positions requires theme version 2")
		}
	case PositionedVersion:
		if len(t.NowPlaying.Positions) == 0 {
			return errors.New("theme version 2 requires now_playing.positions")
		}
		seen := make(map[string]bool)
		for _, p := range t.NowPlaying.Positions {
			switch p.ID {
			case "artwork", "title", "artist", "options", "progress", "repeat", "previous", "play_pause", "next", "shuffle", "back":
			default:
				return fmt.Errorf("unknown now_playing element %q", p.ID)
			}
			if seen[p.ID] {
				return fmt.Errorf("duplicate now_playing position %q", p.ID)
			}
			if p.X < 0 || p.X > PositionScale || p.Y < 0 || p.Y > PositionScale {
				return fmt.Errorf("position %q coordinates must be within 0..%d", p.ID, PositionScale)
			}
			seen[p.ID] = true
		}
	default:
		return fmt.Errorf("unsupported theme version %d (expected 1 or 2)", t.Version)
	}
	if !utf8.ValidString(t.Name) || strings.TrimSpace(t.Name) != t.Name ||
		utf8.RuneCountInString(t.Name) < 1 || utf8.RuneCountInString(t.Name) > 64 || len(t.Name) > 128 {
		return errors.New("name must contain 1..64 characters, at most 128 bytes, without surrounding whitespace")
	}
	for _, r := range t.Name {
		if !unicode.IsPrint(r) {
			return errors.New("name contains a non-printable character")
		}
	}
	for _, entry := range []struct{ field, value string }{
		{"colors.background", t.Colors.Background},
		{"colors.panel", t.Colors.Panel},
		{"colors.selected", t.Colors.Selected},
		{"colors.text", t.Colors.Text},
		{"colors.muted", t.Colors.Muted},
		{"colors.accent", t.Colors.Accent},
		{"colors.error", t.Colors.Error},
		{"colors.error_panel", t.Colors.ErrorPanel},
		{"colors.progress", t.Colors.Progress},
		{"colors.paused", t.Colors.Paused},
		{"now_playing.vinyl_color", t.NowPlaying.VinylColor},
	} {
		if !validHex(entry.value) {
			return fmt.Errorf("%s must be a #RRGGBB color", entry.field)
		}
	}
	for i, v := range t.NowPlaying.VinylPalette {
		if !validHex(v) {
			return fmt.Errorf("now_playing.vinyl_palette[%d] must be a #RRGGBB color", i)
		}
	}
	for _, entry := range []struct {
		field           string
		value, min, max int
	}{
		{"body_size", t.BodySize, 11, 16},
		{"small_size", t.SmallSize, 8, 11},
		{"title_size", t.TitleSize, 15, 20},
		{"margin", t.Margin, 8, 24},
		{"track_row_height", t.TrackRowHeight, 32, 48},
		{"track_gap", t.TrackGap, 2, 8},
		{"now_playing.artwork_size", t.NowPlaying.ArtworkSize, 36, 208},
		{"now_playing.metadata_height", t.NowPlaying.MetadataHeight, 32, 44},
		{"now_playing.transport_height", t.NowPlaying.TransportHeight, 26, 40},
		{"now_playing.seek_height", t.NowPlaying.SeekHeight, 22, 32},
		{"now_playing.progress_height", t.NowPlaying.ProgressHeight, 6, 14},
		{"now_playing.block_gap", t.NowPlaying.BlockGap, 0, 6},
	} {
		if entry.value < entry.min || entry.value > entry.max {
			return fmt.Errorf("%s must be between %d and %d", entry.field, entry.min, entry.max)
		}
	}
	switch t.BackgroundStyle {
	case "", "vinyl", "cassette":
	default:
		return fmt.Errorf("background_style %q must be vinyl or cassette", t.BackgroundStyle)
	}
	switch t.NowPlaying.Artwork {
	case "none", "cover", "vinyl", "cassette":
	default:
		return fmt.Errorf("now_playing.artwork %q must be none, cover, vinyl, or cassette", t.NowPlaying.Artwork)
	}
	switch t.NowPlaying.ArtworkAlign {
	case "left", "center", "right":
	default:
		return fmt.Errorf("now_playing.artwork_align %q must be left, center, or right", t.NowPlaying.ArtworkAlign)
	}
	if len(t.NowPlaying.VinylPalette) > 15 {
		return errors.New("now_playing.vinyl_palette must contain at most 15 colors")
	}
	allowed := map[string]bool{
		"artwork": true, "metadata": true, "status": true,
		"seek": true, "progress": true, "transport": true,
	}
	if len(t.NowPlaying.Order) != len(allowed) {
		return errors.New("now_playing.order must contain each of the 6 blocks exactly once")
	}
	for _, block := range t.NowPlaying.Order {
		if !allowed[block] {
			return fmt.Errorf("now_playing.order contains unknown or duplicate block %q", block)
		}
		delete(allowed, block)
	}
	return nil
}

func validHex(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if c < '0' || c > '9' {
			if c < 'a' || c > 'f' {
				if c < 'A' || c > 'F' {
					return false
				}
			}
		}
	}
	return true
}

// Decode reads one complete theme document. It rejects unknown/missing keys,
// duplicate object keys (including case aliases), invalid values, extra JSON,
// and inputs exceeding MaxThemeBytes.
func Decode(r io.Reader) (Theme, error) {
	if r == nil {
		return Theme{}, errors.New("decode theme: nil reader")
	}
	data, err := io.ReadAll(io.LimitReader(r, MaxThemeBytes+1))
	if err != nil {
		return Theme{}, fmt.Errorf("read theme: %w", err)
	}
	if len(data) > MaxThemeBytes {
		return Theme{}, fmt.Errorf("theme exceeds %d bytes", MaxThemeBytes)
	}
	if !utf8.Valid(data) {
		return Theme{}, errors.New("theme JSON contains invalid UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := validateJSONShape(dec, reflect.TypeOf(Theme{})); err != nil {
		return Theme{}, fmt.Errorf("theme JSON: %w", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		if err == nil {
			return Theme{}, errors.New("theme JSON: unexpected content after document")
		}
		return Theme{}, fmt.Errorf("theme JSON: trailing data: %w", err)
	}
	var t Theme
	if err := json.Unmarshal(data, &t); err != nil {
		return Theme{}, fmt.Errorf("decode theme: %w", err)
	}
	if err := Validate(t); err != nil {
		return Theme{}, fmt.Errorf("invalid theme: %w", err)
	}
	return t, nil
}

// Encode writes one complete canonical JSON document, with a final newline.
// Invalid themes or oversized output are rejected before anything is written.
func Encode(w io.Writer, t Theme) error {
	if w == nil {
		return errors.New("encode theme: nil writer")
	}
	if err := Validate(t); err != nil {
		return fmt.Errorf("invalid theme: %w", err)
	}
	// A nil palette has the same meaning as an empty palette; encode as [].
	if t.NowPlaying.VinylPalette == nil {
		t.NowPlaying.VinylPalette = []string{}
	}
	data, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return fmt.Errorf("encode theme: %w", err)
	}
	if len(data)+1 > MaxThemeBytes {
		return fmt.Errorf("encoded theme exceeds %d bytes", MaxThemeBytes)
	}
	data = append(data, '\n')
	n, err := w.Write(data)
	if err != nil {
		return fmt.Errorf("write theme: %w", err)
	}
	if n != len(data) {
		return io.ErrShortWrite
	}
	return nil
}

// validateJSONShape enforces exact JSON field names, required fields and
// strict primitive types. json.Unmarshal alone accepts casing aliases and
// duplicate keys, which could silently change an imported theme.
func validateJSONShape(dec *json.Decoder, typ reflect.Type) error {
	token, err := dec.Token()
	if err != nil {
		return err
	}
	switch typ.Kind() {
	case reflect.Struct:
		if token != json.Delim('{') {
			return fmt.Errorf("expected object for %s", typ.Name())
		}
		fields := make(map[string]reflect.Type, typ.NumField())
		optional := make(map[string]bool)
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			name, option, _ := strings.Cut(field.Tag.Get("json"), ",")
			fields[name] = field.Type
			if option == "omitempty" {
				optional[name] = true
			}
		}
		seen := make(map[string]bool, len(fields))
		for dec.More() {
			keyToken, err := dec.Token()
			if err != nil {
				return err
			}
			key, ok := keyToken.(string)
			if !ok {
				return errors.New("object has non-string key")
			}
			fieldType, ok := fields[key]
			if !ok {
				return fmt.Errorf("unknown field %q", key)
			}
			if seen[key] {
				return fmt.Errorf("duplicate field %q", key)
			}
			seen[key] = true
			if err := validateJSONShape(dec, fieldType); err != nil {
				return fmt.Errorf("%s: %w", key, err)
			}
		}
		if _, err := dec.Token(); err != nil {
			return err
		}
		for name := range fields {
			if !seen[name] && !optional[name] {
				return fmt.Errorf("missing required field %q", name)
			}
		}
	case reflect.Slice:
		if token != json.Delim('[') {
			return errors.New("expected array")
		}
		for dec.More() {
			if err := validateJSONShape(dec, typ.Elem()); err != nil {
				return err
			}
		}
		if _, err := dec.Token(); err != nil {
			return err
		}
	case reflect.String:
		if _, ok := token.(string); !ok {
			return errors.New("expected string")
		}
	case reflect.Bool:
		if _, ok := token.(bool); !ok {
			return errors.New("expected boolean")
		}
	case reflect.Int:
		n, ok := token.(json.Number)
		if !ok {
			return errors.New("expected integer")
		}
		if _, err := strconv.Atoi(n.String()); err != nil {
			return fmt.Errorf("invalid integer %q: %w", n.String(), err)
		}
	default:
		return fmt.Errorf("unsupported theme field type %s", typ)
	}
	return nil
}
