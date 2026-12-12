package ui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/music"
	"github.com/OpeniPod/OpeniPod/internal/theme"
)

func TestAllSettingsRowsFitWithUsableTargets(t *testing.T) {
	display := newTestDisplay(t)
	for _, size := range []image.Point{image.Pt(240, 320), image.Pt(240, 480), image.Pt(480, 640)} {
		state := app.AppState{
			Screen:        app.ScreenSettings,
			ThemesEnabled: true,
			Themes:        []theme.Entry{{ID: "demo", Theme: theme.Default()}},
			Settings:      app.SettingsState{ThemeID: "demo", Volume: 50},
		}
		count := state.SettingsItemCount()
		for selected := 0; selected < count; selected++ {
			state.Navigation.SettingsIndex = selected
			layout := layoutForSize(state, size.Y)
			controls := display.ControlsForSize(state, size)
			if len(layout.settingsRows) != count {
				t.Fatalf("size %v shows %d of %d Settings rows", size, len(layout.settingsRows), count)
			}
			for _, row := range layout.settingsRows {
				if row.Bounds.Dy() < 29 {
					t.Errorf("size %v row %d height=%d, want at least 29", size, row.Index, row.Bounds.Dy())
				}
				expectedBounds := row.Bounds
				if row.Index == app.SettingsVolume {
					expectedBounds.Max.X = layout.settingsVolumeDown.Min.X - 3
				}
				expectedBounds = expectedBounds.Add(image.Pt((size.X-ScreenWidth)/2, 0))
				if !hasControlAt(controls, app.ItemActivated{Screen: app.ScreenSettings, Index: row.Index}, expectedBounds) {
					t.Errorf("size %v settings row %d has no matching activation control", size, row.Index)
				}
			}
			for _, control := range controls {
				switch control.Event.(type) {
				case app.Scroll, app.TrackListScrolledTo:
					t.Errorf("size %v Settings has a scroll control: %v", size, control)
				}
			}
		}
	}
}

func TestSleepTimerDisplayChangesOnlyRelevantRegions(t *testing.T) {
	display := newTestDisplay(t)

	track := music.Track{ID: "demo", Title: "Afterglow", Artist: "OpeniPod", Duration: 3 * time.Minute}
	for _, customTheme := range []bool{false, true} {
		themeState := app.AppState{Screen: app.ScreenNowPlaying, Player: app.PlayerState{Track: track, HasTrack: true}}
		if customTheme {
			custom := theme.Default()
			themeState.ThemesEnabled = true
			themeState.Themes = []theme.Entry{{ID: "demo", Theme: custom}}
			themeState.Settings.ThemeID = "demo"
		}
		themeState.TrackOptions = app.TrackOptionsMenu
		activeState := themeState
		activeState.SleepTimer = app.SleepTimerState{Duration: 15 * time.Minute, Remaining: 14*time.Minute + 59*time.Second}
		footer := trackPopupBounds(activeState, layoutFor(activeState).trackOptions, ScreenHeight)
		if footer.Empty() || imagesEqualInRect(display.Render(themeState), display.Render(activeState), footer) {
			t.Errorf("customTheme=%t track popup did not show the active countdown", customTheme)
		}
		activeState.TrackOptions = app.TrackOptionsClosed
		themeState.TrackOptions = app.TrackOptionsClosed
		footer = layoutFor(activeState).statusFooter
		if !reflect.DeepEqual(layoutFor(themeState), layoutFor(activeState)) ||
			!reflect.DeepEqual(Controls(themeState), Controls(activeState)) {
			t.Errorf("customTheme=%t enabling the timer moved the player layout", customTheme)
		}
		if footer.Empty() || footer.Max.Y != ScreenHeight-4 ||
			imagesEqualInRect(display.Render(themeState), display.Render(activeState), footer) {
			t.Errorf("customTheme=%t active countdown is missing at the bottom of Now Playing", customTheme)
		}
	}
}

func TestSleepTimerPreviewPNGs(t *testing.T) {
	dir := os.Getenv("OPENIPOD_SLEEP_PREVIEW_DIR")
	if dir == "" {
		t.Skip("set OPENIPOD_SLEEP_PREVIEW_DIR to generate review images")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	display := newTestDisplay(t)
	track := music.Track{ID: "demo", Title: "Afterglow in the City", Artist: "OpeniPod Demo", Duration: 3 * time.Minute}
	for _, size := range []image.Point{image.Pt(240, 320), image.Pt(480, 640)} {
		for _, modern := range []bool{false, true} {
			for _, active := range []bool{false, true} {
				state := app.AppState{Screen: app.ScreenNowPlaying, Player: app.PlayerState{Track: track, HasTrack: true, Status: app.StatusPlaying, Position: 45 * time.Second}}
				if modern {
					custom := theme.Default()
					custom.Colors.Background = "#101A28"
					custom.Colors.Panel = "#26374A"
					custom.Colors.Accent = "#FFB33B"
					state.ThemesEnabled = true
					state.Themes = []theme.Entry{{ID: "preview", Theme: custom}}
					state.Settings.ThemeID = "preview"
				}
				if active {
					state.SleepTimer = app.SleepTimerState{Duration: 15 * time.Minute, Remaining: 14*time.Minute + 59*time.Second}
				}
				name := "now-playing"
				if modern {
					name += "-modern"
				} else {
					name += "-default"
				}
				if active {
					name += "-active"
				} else {
					name += "-off"
				}
				name += "-" + strconv.Itoa(size.X) + "x" + strconv.Itoa(size.Y) + ".png"
				writePreviewPNG(t, filepath.Join(dir, name), display.RenderSize(state, size))
			}
		}
	}
	state := app.AppState{Screen: app.ScreenNowPlaying, TrackOptions: app.TrackOptionsMenu, SleepEditor: app.SleepEditorState{Open: true, Parts: [3]int{1, 24, 35}}}
	writePreviewPNG(t, filepath.Join(dir, "sleep-editor.png"), display.RenderPixels(state, image.Pt(240, 320), image.Pt(480, 640)))
	menu := themeUITestState(theme.Cassette(), app.ScreenNowPlaying)
	menu.Player.Track.Title, menu.Player.Track.Artist = "Samurai", "Basta & Guf"
	menu.TrackOptions = app.TrackOptionsMenu
	writePreviewPNG(t, filepath.Join(dir, "track-menu.png"), display.RenderPixels(menu, image.Pt(240, 320), image.Pt(480, 640)))
	menu.SleepEditor = state.SleepEditor
	writePreviewPNG(t, filepath.Join(dir, "cassette-sleep-menu.png"), display.RenderPixels(menu, image.Pt(240, 320), image.Pt(480, 640)))
	menu.TrackOptions, menu.SleepEditor = app.TrackOptionsClosed, app.SleepEditorState{}
	menu.SleepTimer = app.SleepTimerState{Duration: 15 * time.Minute, Remaining: 7*time.Minute + 7*time.Second}
	writePreviewPNG(t, filepath.Join(dir, "cassette-now-playing.png"), display.RenderPixels(menu, image.Pt(240, 320), image.Pt(480, 640)))
	display.cassette.motion.started = time.Now().Add(-cassetteEjectDuration - 20*time.Millisecond)
	display.cassette.motion.replacing = true
	writePreviewPNG(t, filepath.Join(dir, "cassette-mechanism.png"), display.RenderPixels(menu, image.Pt(240, 320), image.Pt(480, 640)))
	empty := themeUITestState(theme.Cassette(), app.ScreenHome)
	empty.Player = app.PlayerState{}
	writePreviewPNG(t, filepath.Join(dir, "cassette-empty.png"), display.RenderPixels(empty, image.Pt(240, 320), image.Pt(480, 640)))
}

func writePreviewPNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, img); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func hasControlAt(controls []Control, event app.Event, bounds image.Rectangle) bool {
	for _, control := range controls {
		if reflect.DeepEqual(control.Event, event) && control.Bounds == bounds {
			return true
		}
	}
	return false
}
