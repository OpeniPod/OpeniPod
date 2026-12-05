package ui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/music"
	"github.com/OpeniPod/OpeniPod/internal/theme"
)

func TestSleepTimerSettingsRowsPageWithUsableTargets(t *testing.T) {
	display := newTestDisplay(t)
	for _, size := range []image.Point{image.Pt(240, 320), image.Pt(240, 480), image.Pt(480, 640)} {
		state := app.AppState{
			Screen:        app.ScreenSettings,
			ThemesEnabled: true,
			Themes:        []theme.Entry{{ID: "demo", Theme: theme.Default()}},
			Settings:      app.SettingsState{ThemeID: "demo", Volume: 50},
		}
		count := state.SettingsItemCount()
		seen := make(map[int]bool, count)
		for selected := 0; selected < count; selected += layoutForSize(state, size.Y).settingsPageRows {
			state.Navigation.SettingsIndex = selected
			layout := layoutForSize(state, size.Y)
			controls := display.ControlsForSize(state, size)
			for _, row := range layout.settingsRows {
				if row.Bounds.Dy() < 29 {
					t.Errorf("size %v row %d height=%d, want at least 29", size, row.Index, row.Bounds.Dy())
				}
				seen[row.Index] = true
				if !hasControlAt(controls, app.ItemActivated{Screen: app.ScreenSettings, Index: row.Index}, row.Bounds.Add(image.Pt((size.X-ScreenWidth)/2, 0))) {
					t.Errorf("size %v settings row %d has no matching activation control", size, row.Index)
				}
			}
			if layout.settingsCanPageUp && !hasControlEvent(controls, app.Scroll{Delta: -layout.settingsPageRows}) {
				t.Errorf("size %v page %d has no previous control", size, selected)
			}
			if layout.settingsCanPageDown && !hasControlEvent(controls, app.Scroll{Delta: layout.settingsPageRows}) {
				t.Errorf("size %v page %d has no next control", size, selected)
			}
		}
		if len(seen) != count || !seen[count-1] {
			t.Errorf("size %v exposed settings rows %v, want all %d including Themes", size, seen, count)
		}
	}
}

func TestSleepTimerDisplayChangesOnlyRelevantRegions(t *testing.T) {
	display := newTestDisplay(t)
	off := app.AppState{Screen: app.ScreenSettings}
	active := off
	active.SleepTimer = app.SleepTimerState{Duration: 15 * time.Minute, Remaining: 14*time.Minute + 59*time.Second}
	off.Navigation.SettingsIndex = app.SettingsSleepTimer
	active.Navigation.SettingsIndex = app.SettingsSleepTimer
	var row image.Rectangle
	for _, candidate := range layoutFor(off).settingsRows {
		if candidate.Index == app.SettingsSleepTimer {
			row = candidate.Bounds
		}
	}
	if row.Empty() {
		t.Fatal("selected sleep timer row is not visible")
	}
	offImage, activeImage := display.Render(off), display.Render(active)
	if imagesEqualInRect(offImage, activeImage, row) {
		t.Fatal("sleep timer settings row did not show the active countdown")
	}
	if got := activeImage.RGBAAt(row.Min.X+1, row.Min.Y+5); got != parseThemeColor(theme.Default().Colors.Accent) {
		t.Fatalf("sleep timer row is not selected: got %v", got)
	}
	update := off
	update.Navigation.SettingsIndex = app.SettingsUpdateLibrary
	if imagesEqualInRect(activeImage, display.Render(update), image.Rect(margin, contentBottom-14, contentRight, contentBottom)) {
		t.Fatal("sleep timer selection retained the Update Library hint")
	}

	track := music.Track{ID: "demo", Title: "Afterglow", Artist: "OpeniPod", Duration: 3 * time.Minute}
	for _, customTheme := range []bool{false, true} {
		themeState := app.AppState{Screen: app.ScreenNowPlaying, Player: app.PlayerState{Track: track, HasTrack: true}}
		if customTheme {
			custom := theme.Default()
			themeState.ThemesEnabled = true
			themeState.Themes = []theme.Entry{{ID: "demo", Theme: custom}}
			themeState.Settings.ThemeID = "demo"
		}
		activeState := themeState
		activeState.SleepTimer = active.SleepTimer
		if imagesEqualInRect(display.Render(themeState), display.Render(activeState), image.Rect(0, 0, ScreenWidth, headerRuleY)) {
			t.Errorf("customTheme=%t Now Playing header did not show the active countdown", customTheme)
		}
	}

	custom := theme.Default()
	custom.SmallSize = 11
	custom.Margin = 24
	state := app.AppState{
		Screen:        app.ScreenNowPlaying,
		ThemesEnabled: true,
		Themes:        []theme.Entry{{ID: "large-label", Theme: custom}},
		Settings:      app.SettingsState{ThemeID: "large-label"},
		Library:       app.LibraryState{Refreshing: true},
		SleepTimer:    active.SleepTimer,
	}
	display.Render(state) // Populate the selected theme font face.
	layout := layoutFor(state)
	label, _ := nowPlayingHeaderLabel(state, display.themeFonts.small, contentRight-layout.back.Max.X-8)
	if got, want := measure(display.themeFonts.small, label), contentRight-layout.back.Max.X-8; got > want {
		t.Fatalf("header label width=%d, available=%d: %q", got, want, label)
	}
	if label != "Sleep 14:59" && !strings.HasPrefix(label, "UPDATING...") {
		t.Fatalf("active refresh header lost its status or timer: %q", label)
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
	state := app.AppState{Screen: app.ScreenSettings, Navigation: app.NavigationState{SettingsIndex: app.SettingsSleepTimer}, SleepTimer: app.SleepTimerState{Duration: 15 * time.Minute, Remaining: 14*time.Minute + 59*time.Second}}
	writePreviewPNG(t, filepath.Join(dir, "settings-active.png"), display.Render(state))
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
