package theme

const CassetteID = "builtin/cassette"

// Cassette keeps the classic layout with a cool, late-eighties palette.
func Cassette() Theme {
	t := Default()
	t.Name = "Cassette"
	t.NowPlaying.Artwork = "cassette"
	t.NowPlaying.ShowNeedle = false
	t.Colors.Background = "#181322"
	t.Colors.Panel = "#292237"
	t.Colors.Selected = "#423653"
	t.Colors.Text = "#F1EAF5"
	t.Colors.Muted = "#AEA1BA"
	t.Colors.Accent = "#CAB0E8"
	t.Colors.Progress = "#51445F"
	t.Colors.Paused = "#E3BD8C"
	return t
}

// LoadPlayerThemes adds the built-in cassette without writing a theme to disk.
// The slash in its ID cannot collide with a theme filename.
func LoadPlayerThemes(dir string) ([]Entry, error) {
	entries, err := LoadDirectory(dir)
	if err != nil {
		return nil, err
	}
	return append([]Entry{{ID: CassetteID, Theme: Cassette()}}, entries...), nil
}
