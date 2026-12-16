package app_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/library"
	"github.com/OpeniPod/OpeniPod/internal/player"
	"github.com/OpeniPod/OpeniPod/internal/storage"
	"github.com/OpeniPod/OpeniPod/internal/theme"
)

func themeIntegrationWrite(t *testing.T, dir, id, name string) {
	t.Helper()
	f, err := os.Create(filepath.Join(dir, id+".json"))
	if err != nil {
		t.Fatal(err)
	}
	custom := theme.Default()
	custom.Name = name
	custom.Colors.Accent = "#123456"
	encodeErr := theme.Encode(f, custom)
	closeErr := f.Close()
	if encodeErr != nil || closeErr != nil {
		t.Fatalf("encode theme %s: %v; close: %v", id, encodeErr, closeErr)
	}
}

func themeIntegrationRun(t *testing.T, path, dir string, events []app.Event) (app.AppState, []app.AppState) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	view := &recordingUI{}
	p := player.NewFake()
	a := app.New(p, library.NewFake(), storage.NewFile(path), eventInput{events: events}, view,
		app.WithThemeLoader(func() ([]theme.Entry, error) { return theme.LoadDirectory(dir) }))
	if err := a.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() != nil || len(view.states) == 0 {
		t.Fatalf("run did not complete and render: ctx=%v states=%d", ctx.Err(), len(view.states))
	}
	return view.states[len(view.states)-1], view.states
}

func themeIntegrationChoose(n int) []app.Event {
	steps := []app.Event{
		app.Scroll{Delta: app.HomeSettings}, app.SelectPressed{},
		app.Scroll{Delta: app.SettingsThemes},
	}
	for i := 0; i < n; i++ {
		steps = append(steps, app.SelectPressed{})
	}
	return steps
}

func TestThemeFileBackedCycleAndPersistAfterRestart(t *testing.T) {
	dir := t.TempDir()
	settingsPath := filepath.Join(t.TempDir(), "settings.json")
	// Creation order is intentionally opposite to sorted basename order.
	themeIntegrationWrite(t, dir, "zebra", "Zebra")
	themeIntegrationWrite(t, dir, "alpha", "Alpha")
	for _, tc := range []struct {
		name   string
		clicks int
		wantID string
	}{
		{name: "first", clicks: 1, wantID: "alpha"},
		{name: "second", clicks: 2, wantID: "zebra"},
		{name: "built-in", clicks: 3},
		{name: "wrap", clicks: 4, wantID: "alpha"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Run each sequence from standard theme and save to a real file.
			path := filepath.Join(t.TempDir(), "settings.json")
			got, states := themeIntegrationRun(t, path, dir, themeIntegrationChoose(tc.clicks))
			if !got.ThemesEnabled || len(got.Themes) != 2 || got.Screen != app.ScreenSettings ||
				got.Navigation.SettingsIndex != app.SettingsThemes || got.Settings.ThemeID != tc.wantID {
				t.Fatalf("cycle state = %+v, want selected theme %q", got, tc.wantID)
			}
			if got.Settings.ThemeID == "" {
				if got.SelectedTheme() != nil {
					t.Fatalf("built-in selection has a theme: %+v", got.SelectedTheme())
				}
			} else if selected := got.SelectedTheme(); selected == nil || selected.Colors.Accent != "#123456" {
				t.Fatalf("selected theme not loaded from disk: %+v", selected)
			}
			// Every transition must have passed through the renderer.
			var observed []string
			for _, state := range states {
				if len(observed) == 0 || state.Settings.ThemeID != observed[len(observed)-1] {
					observed = append(observed, state.Settings.ThemeID)
				}
			}
			wantSequence := []string{"", "alpha", "zebra", ""}
			if tc.clicks == 4 {
				wantSequence = append(wantSequence, "alpha")
			} else {
				wantSequence = wantSequence[:tc.clicks+1]
			}
			if !reflect.DeepEqual(observed, wantSequence) {
				t.Fatalf("rendered theme sequence = %q, want %q", observed, wantSequence)
			}
			saved, err := storage.NewFile(path).LoadSettings(context.Background())
			if err != nil || saved.ThemeID != tc.wantID {
				t.Fatalf("persisted ThemeID = %q, err=%v, want %q", saved.ThemeID, err, tc.wantID)
			}
			restarted, _ := themeIntegrationRun(t, path, dir, nil)
			if restarted.Settings.ThemeID != tc.wantID || len(restarted.Themes) != 2 ||
				(restarted.SelectedTheme() == nil) != (tc.wantID == "") {
				t.Fatalf("restart lost theme selection: %+v", restarted)
			}
		})
	}
	// Selecting the first theme in a separate settings file must not affect
	// the default theme in any other settings file.
	defaultState, _ := themeIntegrationRun(t, settingsPath, dir, nil)
	if defaultState.Settings.ThemeID != "" || !defaultState.ThemesEnabled || defaultState.SelectedTheme() != nil {
		t.Fatalf("untouched settings selected custom theme: %+v", defaultState)
	}
}

func TestThemeMissingOrCorruptFileFallsBackAndPersists(t *testing.T) {
	for _, tc := range []struct {
		name      string
		breakFile func(t *testing.T, path string)
	}{
		{"removed", func(t *testing.T, path string) {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		}},
		{"corrupt JSON", func(t *testing.T, path string) {
			if err := os.WriteFile(path, []byte(`{"version":1,"name":true}`), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{"oversized", func(t *testing.T, path string) {
			if err := os.WriteFile(path, make([]byte, theme.MaxThemeBytes+1), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, path := t.TempDir(), filepath.Join(t.TempDir(), "settings.json")
			themeIntegrationWrite(t, dir, "custom", "Custom")
			selected, _ := themeIntegrationRun(t, path, dir, themeIntegrationChoose(1))
			if selected.Settings.ThemeID != "custom" {
				t.Fatalf("did not select theme before breaking file: %+v", selected)
			}
			tc.breakFile(t, filepath.Join(dir, "custom.json"))
			fallback, states := themeIntegrationRun(t, path, dir, nil)
			if fallback.Settings.ThemeID != "" || fallback.SelectedTheme() != nil || !fallback.ThemesEnabled ||
				len(fallback.Themes) != 0 || fallback.Error != "" {
				t.Fatalf("invalid theme did not gracefully fall back: %+v", fallback)
			}
			for _, state := range states {
				if state.Settings.ThemeID == "custom" && state.SelectedTheme() != nil {
					t.Fatalf("invalid theme was rendered during startup: %+v", state)
				}
			}
			saved, err := storage.NewFile(path).LoadSettings(context.Background())
			if err != nil || saved.ThemeID != "" {
				t.Fatalf("fallback not persisted: saved %+v err=%v", saved, err)
			}
		})
	}
}

func TestThemeOldSettingsWithoutThemeIDKeepBuiltInDefault(t *testing.T) {
	dir, settingsPath := t.TempDir(), filepath.Join(t.TempDir(), "settings.json")
	themeIntegrationWrite(t, dir, "custom", "Custom")
	if err := os.WriteFile(settingsPath, []byte(`{"volume":73,"repeat":"all","shuffle":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, _ := themeIntegrationRun(t, settingsPath, dir, nil)
	if got.Settings.ThemeID != "" || got.SelectedTheme() != nil || got.Settings.Volume != 73 ||
		got.Settings.Repeat != app.RepeatAll || !got.Settings.Shuffle || len(got.Themes) != 1 {
		t.Fatalf("old settings did not use standard theme or preserve preferences: %+v", got)
	}
	// Loading a custom theme catalog must not silently activate it for an
	// existing installation whose settings predate theme_id.
	restarted, _ := themeIntegrationRun(t, settingsPath, dir, nil)
	if restarted.Settings.ThemeID != "" || restarted.Settings.Volume != 73 || !restarted.Settings.Shuffle {
		t.Fatalf("old settings changed on restart: %+v", restarted)
	}
}

func TestThemeMalformedSettingsUsesDefaults(t *testing.T) {
	dir, path := t.TempDir(), filepath.Join(t.TempDir(), "settings.json")
	themeIntegrationWrite(t, dir, "custom", "Custom")
	broken := []byte("{\"theme_id\":")
	if err := os.WriteFile(path, broken, 0600); err != nil {
		t.Fatal(err)
	}
	state, _ := themeIntegrationRun(t, path, dir, nil)
	if !state.Settings.Equal(app.DefaultSettings()) || state.SelectedTheme() != nil {
		t.Fatalf("malformed settings did not recover: %+v", state.Settings)
	}
	original, err := os.ReadFile(path)
	if err != nil || string(original) != string(broken) {
		t.Fatalf("startup overwrote malformed file: %q, %v", original, err)
	}
	state, _ = themeIntegrationRun(t, path, dir, themeIntegrationChoose(1))
	if state.Settings.ThemeID != "custom" {
		t.Fatal("cannot select a theme after recovering malformed settings")
	}
	state, _ = themeIntegrationRun(t, path, dir, nil)
	if state.Settings.ThemeID != "custom" {
		t.Fatal("recovered selection did not persist")
	}
}
