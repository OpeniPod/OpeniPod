package ui

import (
	"image"
	"image/color"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/music"
	"golang.org/x/image/font"
)

func newTestDisplay(t *testing.T) *Display {
	t.Helper()
	display, err := NewDisplay()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := display.Close(); err != nil {
			t.Errorf("close display: %v", err)
		}
	})
	return display
}

func TestRenderAllScreens(t *testing.T) {
	display := newTestDisplay(t)
	track := music.Track{
		ID:       "russian-track",
		Title:    "Ночные огни с очень длинным названием для проверки переноса",
		Artist:   "Исполнитель",
		Duration: 4 * time.Minute,
	}
	states := []app.AppState{
		{Screen: app.ScreenHome, Navigation: app.NavigationState{HomeIndex: 2}},
		{Screen: app.ScreenTracks, Library: app.LibraryState{Tracks: []music.Track{track}}},
		{
			Screen: app.ScreenNowPlaying,
			Player: app.PlayerState{
				Track: track, HasTrack: true, Status: app.StatusPlaying, Position: time.Minute,
			},
			Settings: app.SettingsState{Volume: 70},
		},
		{
			Screen:     app.ScreenSettings,
			Navigation: app.NavigationState{SettingsIndex: 0},
			Settings:   app.SettingsState{Volume: 45},
		},
		{Screen: app.ScreenTracks},
		{Screen: app.ScreenSettings, Error: "Ошибка обновления библиотеки"},
		{Screen: app.ScreenNowPlaying, Error: "Ошибка воспроизведения"},
	}

	for i, state := range states {
		img := display.Render(state)
		if got := img.Bounds().Size(); got != image.Pt(ScreenWidth, ScreenHeight) {
			t.Errorf("state %d image size = %v, want %dx%d", i, got, ScreenWidth, ScreenHeight)
		}
		if countPixels(img, colorBackground) == ScreenWidth*ScreenHeight {
			t.Errorf("state %d rendered a blank image", i)
		}
	}
}

func TestNativePanelOwnsStatusAndQuickControls(t *testing.T) {
	display := newTestDisplay(t)
	display.UseNativePanel()
	state := app.AppState{Screen: app.ScreenHome, StatusShadeOpen: true, Battery: app.BatteryState{Known: true, Percent: 75}}

	img := display.Render(state)
	for y := 0; y < statusBarHeight; y++ {
		for x := 0; x < ScreenWidth; x++ {
			if got := img.RGBAAt(x, y); got != colorBackground {
				t.Fatalf("pixel at (%d, %d) = %v, want player background with no built-in status bar", x, y, got)
			}
		}
	}

	controls := display.ControlsForSize(state, image.Pt(ScreenWidth, ScreenHeight))
	for _, control := range controls {
		switch control.Event.(type) {
		case app.OpenStatusShade, app.CloseStatusShade, app.SetBrightness:
			t.Fatalf("native system panel mode still has player quick control %T", control.Event)
		}
	}
	if !hasControlEvent(controls, app.ItemActivated{Screen: app.ScreenHome, Index: 0}) {
		t.Fatal("native system panel mode removed the player's home controls")
	}
}

func TestRenderSizeAndControlsUseResponsiveCanvas(t *testing.T) {
	display := newTestDisplay(t)
	tall := image.Pt(ScreenWidth, 427)
	state := app.AppState{
		Screen:     app.ScreenTracks,
		Navigation: app.NavigationState{TrackIndex: 5},
		Library: app.LibraryState{Tracks: []music.Track{
			{Title: "One"}, {Title: "Two"}, {Title: "Three"}, {Title: "Four"},
			{Title: "Five"}, {Title: "Six"}, {Title: "Seven"}, {Title: "Eight"},
		}},
	}
	img := display.RenderSize(state, tall)
	if got := img.Bounds().Size(); got != tall {
		t.Fatalf("responsive render size = %v, want %v", got, tall)
	}
	controls := ControlsForSize(state, tall)
	layout := layoutForSize(state, tall.Y)
	var indexes []int
	for _, control := range controls {
		if activated, ok := control.Event.(app.ItemActivated); ok {
			indexes = append(indexes, activated.Index)
			for _, row := range layout.trackRows {
				if row.Index == activated.Index && control.Bounds != row.Bounds {
					t.Errorf("track control bounds = %v, rendered row = %v", control.Bounds, row.Bounds)
				}
			}
		}
	}
	if !reflect.DeepEqual(indexes, []int{0, 1, 2, 3, 4, 5, 6}) {
		t.Fatalf("visible track rows = %v, want 0 through 6", indexes)
	}
	if !hasControlEvent(controls, app.Scroll{Delta: 7}) || hasControlEvent(controls, app.Scroll{Delta: -7}) {
		t.Fatal("responsive pager does not match the first page of seven visible rows")
	}

	wide := image.Pt(569, ScreenHeight)
	wideControls := ControlsForSize(app.AppState{Screen: app.ScreenHome}, wide)
	wantLeft := (wide.X-ScreenWidth)/2 + margin
	for _, control := range wideControls {
		if activated, ok := control.Event.(app.ItemActivated); ok && activated.Index == 0 {
			if control.Bounds.Min.X != wantLeft {
				t.Fatalf("centered content starts at x=%d, want %d", control.Bounds.Min.X, wantLeft)
			}
			return
		}
	}
	t.Fatal("wide canvas has no centered Home control")
}

func TestRenderPixelsRasterizesFontsAtOutputResolution(t *testing.T) {
	display := newTestDisplay(t)
	state := app.AppState{
		Screen: app.ScreenTracks,
		Library: app.LibraryState{Tracks: []music.Track{
			{Title: "A track with readable text", Artist: "An artist"},
		}},
	}
	logicalSize := image.Pt(ScreenWidth, ScreenHeight)
	pixelSize := image.Pt(ScreenWidth*2, ScreenHeight*2)

	lowResolution := display.RenderSize(state, logicalSize)
	highResolution := display.RenderPixels(state, logicalSize, pixelSize)
	if got := highResolution.Bounds().Size(); got != pixelSize {
		t.Fatalf("pixel render size = %v, want %v", got, pixelSize)
	}

	// Native-size vector text has different edge pixels from a nearest-neighbor
	// enlargement of the reference frame.
	differences := 0
	for y := 36 * 2; y < 100*2; y++ {
		for x := 16 * 2; x < 224*2; x++ {
			if highResolution.RGBAAt(x, y) != lowResolution.RGBAAt(x/2, y/2) {
				differences++
			}
		}
	}
	if differences == 0 {
		t.Fatal("high-resolution text matches nearest-neighbor enlargement")
	}

	oneX := display.RenderPixels(state, logicalSize, logicalSize)
	if !imagesEqualInRect(oneX, lowResolution, lowResolution.Bounds()) {
		t.Fatal("1x pixel rendering changed RenderSize output")
	}
}

func TestRenderDoesNotMutateState(t *testing.T) {
	display := newTestDisplay(t)
	state := app.AppState{
		Screen: app.ScreenTracks,
		Library: app.LibraryState{Tracks: []music.Track{
			{ID: "one", Title: "Один"},
		}},
	}
	before := state.Library.Tracks[0]
	display.Render(state)
	if state.Library.Tracks[0] != before {
		t.Fatalf("render modified track: got %+v, want %+v", state.Library.Tracks[0], before)
	}
}

func TestDisplayFontHasCyrillicGlyphs(t *testing.T) {
	display := newTestDisplay(t)
	advance, ok := display.bodyFace.GlyphAdvance('Я')
	if !ok || advance <= 0 {
		t.Fatal("embedded display font does not contain a visible Cyrillic glyph")
	}
}

func TestSettingsSelectionFollowsSelectedItem(t *testing.T) {
	display := newTestDisplay(t)
	for _, test := range []struct {
		name     string
		selected int
	}{
		{name: "update library", selected: 0},
		{name: "equalizer", selected: 1},
		{name: "volume", selected: app.SettingsVolume},
		{name: "repeat", selected: app.SettingsRepeat},
		{name: "shuffle", selected: app.SettingsShuffle},
	} {
		t.Run(test.name, func(t *testing.T) {
			img := display.Render(app.AppState{
				Screen:     app.ScreenSettings,
				Navigation: app.NavigationState{SettingsIndex: test.selected},
			})
			for _, row := range layoutFor(app.AppState{}).settingsRows {
				want := colorPanel
				if row.Index == test.selected {
					want = colorAccent
				}
				if got := img.RGBAAt(row.Bounds.Min.X+1, row.Bounds.Min.Y+5); got != want {
					t.Errorf("row %d selection = %v, want %v", row.Index, got, want)
				}
			}
		})
	}
}

func TestSettingsRendersEqualizerPreset(t *testing.T) {
	display := newTestDisplay(t)
	settingsState := func(preset app.EqualizerPreset) app.AppState {
		return app.AppState{
			Screen:     app.ScreenSettings,
			Navigation: app.NavigationState{SettingsIndex: 1},
			Settings:   app.SettingsState{Equalizer: preset},
		}
	}
	region := layoutFor(app.AppState{}).settingsRows[app.SettingsEqualizer].Bounds
	off := display.Render(settingsState(app.EqualizerOff))
	bassBoost := display.Render(settingsState(app.EqualizerBassBoost))
	vocal := display.Render(settingsState(app.EqualizerVocal))
	if imagesEqualInRect(off, bassBoost, region) {
		t.Fatal("Equalizer row did not change when preset changed from Off to Bass boost")
	}
	if imagesEqualInRect(bassBoost, vocal, region) {
		t.Fatal("Equalizer row did not change when preset changed from Bass boost to Vocal")
	}
}

func TestSettingsControlsAndModeLabels(t *testing.T) {
	display := newTestDisplay(t)
	state := app.AppState{Screen: app.ScreenSettings, Settings: app.DefaultSettings()}
	before := display.Render(state)
	for _, index := range []int{app.SettingsVolume, app.SettingsRepeat, app.SettingsShuffle} {
		found := false
		for _, control := range Controls(state) {
			if event, ok := control.Event.(app.ItemActivated); ok && event.Index == index {
				if control.Bounds.Max.Y > errorTop || control.Bounds.Dy() < 29 {
					t.Fatalf("setting row overlaps errors or is too small: %+v", control)
				}
				state, _ = app.Reduce(state, event)
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("setting %d has no pointer control", index)
		}
	}
	if state.Settings.Volume != 60 || state.Settings.Repeat != app.RepeatAll || !state.Settings.Shuffle {
		t.Fatalf("pointer settings = %+v", state.Settings)
	}
	// Keep selection identical when comparing value pixels, not highlights.
	state.Navigation.SettingsIndex = 0
	after := display.Render(state)
	for _, index := range []int{app.SettingsVolume, app.SettingsRepeat, app.SettingsShuffle} {
		region := layoutFor(state).settingsRows[index].Bounds
		if imagesEqualInRect(before, after, region) {
			t.Fatalf("setting %d label did not change", index)
		}
	}
}

func TestLongCyrillicWordsWrapWithinWidth(t *testing.T) {
	display := newTestDisplay(t)
	const maxWidth = 70
	lines := wrapText(strings.Repeat("д", 30), display.bodyFace, maxWidth)
	if len(lines) < 2 {
		t.Fatalf("wrapped lines = %v, want multiple lines", lines)
	}
	for _, line := range lines {
		if width := font.MeasureString(display.bodyFace, line).Ceil(); width > maxWidth {
			t.Errorf("line width = %d, exceeds %d: %q", width, maxWidth, line)
		}
	}
}

func TestEllipsizeHandlesWidthSmallerThanEllipsis(t *testing.T) {
	display := newTestDisplay(t)
	const maxWidth = 1
	got := display.ellipsize("длинный текст", maxWidth, display.smallFace)
	if width := font.MeasureString(display.smallFace, got).Ceil(); width > maxWidth {
		t.Fatalf("ellipsized width = %d, exceeds %d", width, maxWidth)
	}
}

func TestLongErrorWrapsWithoutCoveringFooter(t *testing.T) {
	display := newTestDisplay(t)
	img := display.Render(app.AppState{
		Screen: app.ScreenSettings,
		Error:  "Не удалось обновить библиотеку: очень длинная ошибка, которая не должна перекрыть футер",
	})
	for y := footerRuleY - 4; y < footerRuleY; y++ {
		for x := margin; x < contentRight; x++ {
			if got := img.RGBAAt(x, y); got != colorBackground {
				t.Fatalf("pixel (%d, %d) = %v, want gap before footer", x, y, got)
			}
		}
	}
	if countPixelsInRect(img, image.Rect(margin, errorTop, contentRight, footerRuleY-5), colorErrorPanel) == 0 {
		t.Fatal("error message panel was not rendered")
	}
	if countPixelsInRect(img, image.Rect(margin+8, 242, contentRight-8, errorBottom), colorText) == 0 {
		t.Fatal("second line of the error message was not rendered")
	}
}

func TestTrackPagerShowsConsecutivePages(t *testing.T) {
	state := app.AppState{
		Screen:     app.ScreenTracks,
		Navigation: app.NavigationState{TrackIndex: 3},
		Library:    app.LibraryState{Tracks: make([]music.Track, 10)},
	}
	steps := []struct {
		indexes  []int
		up, down bool
		delta    int
	}{
		{[]int{0, 1, 2, 3}, false, true, 4},
		{[]int{4, 5, 6, 7}, true, true, 4},
		{[]int{8, 9}, true, false, -4},
		{[]int{4, 5, 6, 7}, true, true, -4},
		{[]int{0, 1, 2, 3}, false, true, 0},
	}
	for step, want := range steps {
		controls := Controls(state)
		var indexes []int
		for _, control := range controls {
			if activated, ok := control.Event.(app.ItemActivated); ok {
				if activated.Screen != app.ScreenTracks {
					t.Errorf("track control screen = %v, want Tracks", activated.Screen)
				}
				indexes = append(indexes, activated.Index)
			}
		}
		if !reflect.DeepEqual(indexes, want.indexes) {
			t.Errorf("step %d: visible track indexes = %v, want %v", step, indexes, want.indexes)
		}
		up := hasControlEvent(controls, app.Scroll{Delta: -4})
		down := hasControlEvent(controls, app.Scroll{Delta: 4})
		if up != want.up || down != want.down {
			t.Errorf("step %d: pager buttons up/down = %t/%t, want %t/%t", step, up, down, want.up, want.down)
		}
		state, _ = app.Reduce(state, app.Scroll{Delta: want.delta})
	}
}

func TestControlsOmitTrackActivationForEmptyLibrary(t *testing.T) {
	controls := Controls(app.AppState{Screen: app.ScreenTracks})
	for _, control := range controls {
		switch control.Event.(type) {
		case app.ItemActivated, app.Scroll:
			t.Fatalf("empty library exposed track action: %#v", control.Event)
		}
	}
}

func TestControlsExposeGlobalActionsOnEveryScreen(t *testing.T) {
	for _, screen := range []app.Screen{app.ScreenHome, app.ScreenTracks, app.ScreenNowPlaying, app.ScreenSettings} {
		controls := Controls(app.AppState{Screen: screen})
		for _, event := range []app.Event{
			app.BackPressed{}, app.PreviousPressed{}, app.PlayPausePressed{}, app.NextPressed{},
			app.VolumeChanged{Delta: -10}, app.VolumeChanged{Delta: 10},
			app.OpenStatusShade{},
		} {
			if !hasControlEvent(controls, event) {
				t.Errorf("screen %v missing control event %#v", screen, event)
			}
		}
	}
}

func TestNowPlayingSeekControlsAreAvailableWhilePlayingAndPaused(t *testing.T) {
	display := newTestDisplay(t)
	for _, status := range []app.PlaybackStatus{app.StatusPlaying, app.StatusPaused} {
		state := app.AppState{
			Screen: app.ScreenNowPlaying,
			Player: app.PlayerState{
				Track:    music.Track{Title: "Track", Duration: time.Minute},
				HasTrack: true,
				Status:   status,
			},
		}
		controls := Controls(state)
		layout := layoutFor(state)
		for _, test := range []struct {
			event  app.SeekBy
			bounds image.Rectangle
		}{
			{event: app.SeekBy{Delta: -app.SeekStep}, bounds: layout.seekBackward},
			{event: app.SeekBy{Delta: app.SeekStep}, bounds: layout.seekForward},
		} {
			var found *Control
			for i := range controls {
				if controls[i].Event == test.event {
					found = &controls[i]
					break
				}
			}
			if found == nil {
				t.Fatalf("status %v missing seek control %#v", status, test.event)
			}
			if found.Bounds != test.bounds {
				t.Errorf("status %v seek control bounds = %v, want %v", status, found.Bounds, test.bounds)
			}
			if found.Bounds.Overlaps(layout.previous) ||
				found.Bounds.Overlaps(layout.playPause) ||
				found.Bounds.Overlaps(layout.next) {
				t.Errorf("status %v seek control overlaps transport: %v", status, found.Bounds)
			}
		}

		img := display.Render(state)
		for _, bounds := range []image.Rectangle{layout.seekBackward, layout.seekForward} {
			if got := img.RGBAAt(bounds.Min.X, bounds.Min.Y); got != colorPanel {
				t.Errorf("status %v seek button background = %v, want %v", status, got, colorPanel)
			}
			if countPixelsInRect(img, bounds, colorPanel) == bounds.Dx()*bounds.Dy() {
				t.Errorf("status %v seek button has no visible label in %v", status, bounds)
			}
		}
	}
}

func TestNowPlayingPlaybackModesRenderWithoutCoveringOtherContent(t *testing.T) {
	display := newTestDisplay(t)
	track := music.Track{
		Title:    "A long track title that needs two lines to fit",
		Artist:   "A fairly long artist name",
		Duration: 4 * time.Minute,
	}

	for _, test := range []struct {
		name     string
		size     image.Point
		hasTrack bool
	}{
		{name: "240x320 playing", size: image.Pt(240, 320), hasTrack: true},
		{name: "240x320 no track", size: image.Pt(240, 320)},
		{name: "240x427 playing", size: image.Pt(240, 427), hasTrack: true},
		{name: "569x427 playing", size: image.Pt(569, 427), hasTrack: true},
		{name: "569x427 no track", size: image.Pt(569, 427)},
	} {
		t.Run(test.name, func(t *testing.T) {
			state := app.AppState{
				Screen: app.ScreenNowPlaying,
				Player: app.PlayerState{
					Track: track, HasTrack: test.hasTrack,
					Status: app.StatusPlaying, Position: time.Minute,
				},
				Settings: app.DefaultSettings(),
			}
			layout := layoutForSize(state, test.size.Y)
			offset := image.Pt((test.size.X-ScreenWidth)/2, 0)
			modeBounds := layout.playbackModes.Add(offset)
			for _, label := range []string{
				"Repeat: Off", "Repeat: All", "Repeat: One",
				"Shuffle: Off", "Shuffle: On",
			} {
				if width := measure(display.smallFace, label) + 12; width > modeBounds.Dx() {
					t.Fatalf("%q requires %d px, panel width is %d", label, width, modeBounds.Dx())
				}
			}
			repeatLine := image.Rect(modeBounds.Min.X, modeBounds.Min.Y,
				modeBounds.Max.X, modeBounds.Min.Y+12)
			shuffleLine := image.Rect(modeBounds.Min.X, modeBounds.Min.Y+12,
				modeBounds.Max.X, modeBounds.Max.Y)

			for _, other := range []image.Rectangle{
				image.Rect(margin, 52, contentRight, 120),
				layout.playbackInfo,
				layout.seekBackward, layout.seekForward,
				layout.progress, layout.back, layout.previous, layout.playPause,
				layout.next, layout.volumeDown, layout.volumeUp,
			} {
				if modeBounds.Overlaps(other.Add(offset)) {
					t.Fatalf("mode labels %v overlap other content %v", modeBounds, other.Add(offset))
				}
			}

			off := display.RenderSize(state, test.size)
			if countPixelsInRect(off, repeatLine, colorMuted) == 0 ||
				countPixelsInRect(off, shuffleLine, colorMuted) == 0 {
				t.Fatal("Repeat Off and Shuffle Off must be visible even with no track")
			}

			state.Settings.Repeat = app.RepeatAll
			all := display.RenderSize(state, test.size)
			state.Settings.Repeat = app.RepeatOne
			one := display.RenderSize(state, test.size)
			state.Settings.Repeat = app.RepeatOff
			state.Settings.Shuffle = true
			shuffled := display.RenderSize(state, test.size)

			for _, change := range []struct {
				name               string
				before, after      *image.RGBA
				changed, unchanged image.Rectangle
			}{
				{"Off to All", off, all, repeatLine, shuffleLine},
				{"All to One", all, one, repeatLine, shuffleLine},
				{"Shuffle Off to On", off, shuffled, shuffleLine, repeatLine},
			} {
				if imagesEqualInRect(change.before, change.after, change.changed) {
					t.Errorf("%s has no visible mode label change", change.name)
				}
				if !imagesEqualInRect(change.before, change.after, change.unchanged) {
					t.Errorf("%s unexpectedly altered the other mode label", change.name)
				}
				for y := 0; y < test.size.Y; y++ {
					for x := 0; x < test.size.X; x++ {
						if image.Pt(x, y).In(modeBounds) {
							continue
						}
						if change.before.RGBAAt(x, y) != change.after.RGBAAt(x, y) {
							t.Fatalf("%s changed content outside mode panel at (%d,%d)", change.name, x, y)
						}
					}
				}
			}
			if countPixelsInRect(all, repeatLine, colorAccent) == 0 ||
				countPixelsInRect(one, repeatLine, colorAccent) == 0 ||
				countPixelsInRect(shuffled, shuffleLine, colorAccent) == 0 {
				t.Fatal("active playback modes are not highlighted")
			}
			for _, control := range ControlsForSize(state, test.size) {
				switch control.Event.(type) {
				case app.RepeatChanged, app.ShuffleChanged:
					t.Fatalf("Now Playing mode indicator unexpectedly became interactive: %#v", control)
				}
			}
		})
	}
}

func TestSeekControlsAreOmittedWhenPlaybackCannotSeek(t *testing.T) {
	for _, state := range []app.AppState{
		{Screen: app.ScreenHome, Player: app.PlayerState{HasTrack: true, Status: app.StatusPlaying}},
		{Screen: app.ScreenNowPlaying, Player: app.PlayerState{Status: app.StatusPlaying}},
		{Screen: app.ScreenNowPlaying, Player: app.PlayerState{HasTrack: true, Status: app.StatusStarting}},
		{Screen: app.ScreenNowPlaying, Player: app.PlayerState{HasTrack: true, Status: app.StatusStopped}},
	} {
		for _, control := range Controls(state) {
			if _, ok := control.Event.(app.SeekBy); ok {
				t.Fatalf("screen %v status %v exposed seek control without seekable playback", state.Screen, state.Player.Status)
			}
		}
	}
}

func TestControlsDoNotOverlapErrorPanel(t *testing.T) {
	state := app.AppState{Screen: app.ScreenSettings, Error: "library failed"}
	for _, control := range Controls(state) {
		if control.Bounds.Overlaps(image.Rect(margin, errorTop, contentRight, errorBottom)) {
			t.Fatalf("control %v overlaps error panel", control.Bounds)
		}
	}
	display := newTestDisplay(t)
	img := display.Render(state)
	if got := img.RGBAAt(margin, errorTop); got != colorErrorPanel {
		t.Fatalf("error panel pixel = %v, want %v", got, colorErrorPanel)
	}
}

func TestRenderShowsUnselectedRowsAndPlaybackStatus(t *testing.T) {
	display := newTestDisplay(t)
	state := app.AppState{
		Screen:     app.ScreenTracks,
		Navigation: app.NavigationState{TrackIndex: 1},
		Library:    app.LibraryState{Tracks: []music.Track{{Title: "one"}, {Title: "two"}}},
		Player:     app.PlayerState{Status: app.StatusPlaying, HasTrack: true},
	}
	img := display.Render(state)
	if got := img.RGBAAt(margin+1, trackFirstY); got != colorPanel {
		t.Fatalf("unselected track row pixel = %v, want %v", got, colorPanel)
	}
	if got := img.RGBAAt(margin+1, trackFirstY+trackRowStep); got != colorAccent {
		t.Fatalf("selected track marker = %v, want %v", got, colorAccent)
	}
	if countPixelsInRect(img, image.Rect(112, transportTop, 166, transportBottom), colorPanel) == 0 {
		t.Fatal("playback control was not rendered")
	}
}

func hasControlEvent(controls []Control, want app.Event) bool {
	for _, control := range controls {
		if reflect.DeepEqual(control.Event, want) {
			return true
		}
	}
	return false
}

func countPixels(img *image.RGBA, target color.Color) int {
	return countPixelsInRect(img, img.Bounds(), target)
}

func countPixelsInRect(img *image.RGBA, rect image.Rectangle, target color.Color) int {
	count := 0
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			if img.At(x, y) == target {
				count++
			}
		}
	}
	return count
}

func imagesEqualInRect(first, second *image.RGBA, rect image.Rectangle) bool {
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			if first.RGBAAt(x, y) != second.RGBAAt(x, y) {
				return false
			}
		}
	}
	return true
}

func TestLibraryRefreshStatusVisibleAcrossScreens(t *testing.T) {
	display := newTestDisplay(t)
	header := image.Rect(150, statusBarHeight, contentRight, headerRuleY)
	for _, screen := range []app.Screen{app.ScreenHome, app.ScreenTracks, app.ScreenNowPlaying, app.ScreenSettings} {
		state := app.AppState{Screen: screen, Settings: app.DefaultSettings()}
		idle := display.Render(state)
		state.Library.Refreshing = true
		busy := display.Render(state)
		if imagesEqualInRect(idle, busy, header) || countPixelsInRect(busy, header, colorAccent) == 0 {
			t.Errorf("screen %v did not show refresh status", screen)
		}
		if screen == app.ScreenSettings {
			row := layoutFor(state).settingsRows[app.SettingsUpdateLibrary].Bounds
			if imagesEqualInRect(idle, busy, row) {
				t.Error("Update Library row did not show busy status")
			}
		}
	}
}

func TestContinueListeningRowAndHitArea(t *testing.T) {
	display := newTestDisplay(t)
	track := music.Track{ID: "saved", Title: "A very long saved track title to check clipping", Duration: time.Minute}
	state, _ := app.Reduce(app.AppState{Library: app.LibraryState{Tracks: []music.Track{track}}}, app.PlaybackRestored{Track: track, Position: 15 * time.Second})
	for _, size := range []image.Point{image.Pt(ScreenWidth, ScreenHeight), image.Pt(ScreenWidth, 427), image.Pt(569, ScreenHeight)} {
		layout := layoutForSize(state, size.Y)
		if len(layout.homeRows) != 4 {
			t.Fatalf("home rows = %d, want four", len(layout.homeRows))
		}
		row := layout.homeRows[app.HomeContinueListening].Bounds
		if row.Min.Y < layout.homeRows[2].Bounds.Max.Y || row.Max.Y > layout.contentBottom-20 {
			t.Fatalf("continue row overlaps another row or track count: %v", row)
		}
		want := row.Add(image.Pt((size.X-ScreenWidth)/2, 0))
		event := app.ItemActivated{Screen: app.ScreenHome, Index: app.HomeContinueListening, TrackID: track.ID}
		found := false
		for _, control := range ControlsForSize(state, size) {
			if control.Event == event {
				found = control.Bounds == want
			}
		}
		if !found {
			t.Fatalf("no matching continue hit area for %v", size)
		}
		if img := display.RenderSize(state, size); img.Bounds().Size() != size {
			t.Fatalf("wrong rendered size %v", img.Bounds())
		}
		stateWithoutTrack, _ := app.Reduce(state, app.LibraryLoaded{})
		if hasControlEvent(ControlsForSize(stateWithoutTrack, size), event) || len(layoutForSize(stateWithoutTrack, size.Y).homeRows) != 3 {
			t.Fatal("continue visible for missing track")
		}
	}
}
