package app_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/library"
	"github.com/OpeniPod/OpeniPod/internal/player"
	"github.com/OpeniPod/OpeniPod/internal/storage"
	"github.com/OpeniPod/OpeniPod/internal/theme"
)

func TestBuiltinCassettePersistsAndSwitchesBackToVinyl(t *testing.T) {
	dir := t.TempDir()
	file := storage.NewFile(filepath.Join(t.TempDir(), "settings.json"))
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	initial := app.SettingsState{Volume: 73, Equalizer: app.EqualizerVocal, Repeat: app.RepeatAll, Shuffle: true}
	if err := file.SaveSettings(ctx, initial); err != nil {
		t.Fatal(err)
	}
	run := func(events []app.Event) app.AppState {
		t.Helper()
		view := &recordingUI{}
		a := app.New(player.NewFake(), library.NewFake(), file, eventInput{events: append(events, app.QuitRequested{})}, view,
			app.WithThemeLoader(func() ([]theme.Entry, error) { return theme.LoadPlayerThemes(dir) }))
		if err := a.Run(ctx); err != nil {
			t.Fatal(err)
		}
		return view.states[len(view.states)-1]
	}
	selected := run(themeIntegrationChoose(1))
	if selected.Settings.ThemeID != theme.CassetteID || selected.SelectedTheme().NowPlaying.Artwork != "cassette" {
		t.Fatalf("cassette not selected: %+v", selected.Settings)
	}
	restored := run(nil)
	want := initial
	want.ThemeID = theme.CassetteID
	if !restored.Settings.Equal(want) || restored.SelectedTheme().NowPlaying.Artwork != "cassette" {
		t.Fatalf("cassette restart changed settings: %+v", restored.Settings)
	}
	vinyl := run(themeIntegrationChoose(1))
	if !vinyl.Settings.Equal(initial) || vinyl.SelectedTheme() != nil {
		t.Fatalf("classic vinyl not restored: %+v", vinyl.Settings)
	}
}
