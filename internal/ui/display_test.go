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
	"github.com/OpeniPod/OpeniPod/internal/theme"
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
		if countPixels(img, parseThemeColor(theme.Default().Colors.Background)) == ScreenWidth*ScreenHeight {
			t.Errorf("state %d rendered a blank image", i)
		}
	}
}

func TestAllScreensHaveNoAppStatusStripOrShade(t *testing.T) {
	for _, screen := range []app.Screen{app.ScreenHome, app.ScreenTracks, app.ScreenNowPlaying, app.ScreenSettings} {
		state := app.AppState{Screen: screen, Settings: app.DefaultSettings()}
		for _, size := range []image.Point{image.Pt(240, 320), image.Pt(240, 480), image.Pt(569, 480)} {
			plain := newTestDisplay(t)
			compat := newTestDisplay(t)
			compat.UseNativePanel()
			want := plain.RenderSize(state, size)
			got := compat.RenderSize(state, size)
			if !imagesEqualInRect(want, got, want.Bounds()) {
				t.Errorf("UseNativePanel changed player pixels on screen %v at %v", screen, size)
			}
			for _, c := range plain.ControlsForSize(state, size) {
				if c.Bounds.Min.Y == 0 && c.Bounds.Max.Y == 18 && c.Bounds.Dx() == size.X {
					t.Errorf("screen %v exposes a fake status bar hit region: %+v", screen, c)
				}
			}
			first := want.RGBAAt(0, 0)
			if first != parseThemeColor(theme.Default().Colors.Background) {
				t.Errorf("screen %v has fake panel strip at top-left: %v", screen, first)
			}
			if !reflect.DeepEqual(plain.ControlsForSize(state, size), compat.ControlsForSize(state, size)) {
				t.Errorf("UseNativePanel changed controls on screen %v at %v", screen, size)
			}
		}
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

func TestTracksUseScrollableRowsAndStickyMiniPlayer(t *testing.T) {
	display := newTestDisplay(t)
	tracks := make([]music.Track, 20)
	for i := range tracks {
		tracks[i] = music.Track{ID: music.TrackID(fmt.Sprintf("track-%d", i)), Title: "A long track title", Artist: "An artist"}
	}
	state := app.AppState{
		Screen:     app.ScreenTracks,
		Navigation: app.NavigationState{TrackIndex: 10},
		Player: app.PlayerState{
			Track:    music.Track{ID: tracks[10].ID, Title: tracks[10].Title, Artist: tracks[10].Artist},
			HasTrack: true, Status: app.StatusPlaying,
		},
		Library: app.LibraryState{Tracks: tracks},
	}
	layout := layoutForSize(state, ScreenHeight)
	if len(layout.trackRows) == 0 || layout.trackRows[0].Index != 5 || layout.trackRows[len(layout.trackRows)-1].Index != 10 {
		t.Fatalf("visible window = %+v, want indexes 5 through 10", layout.trackRows)
	}
	for _, row := range layout.trackRows {
		if row.Bounds.Max.Y > layout.miniPlayer.Min.Y-6 {
			t.Errorf("track row %v overlaps sticky player %v", row.Bounds, layout.miniPlayer)
		}
	}
	controls := display.ControlsForSize(state, image.Pt(ScreenWidth, ScreenHeight))
	for _, pair := range []struct {
		event  app.Event
		bounds image.Rectangle
	}{
		{app.OpenNowPlaying{}, layout.miniOpen},
		{app.PreviousPressed{}, layout.miniPrevious},
		{app.PlayPausePressed{}, layout.miniPlayPause},
		{app.NextPressed{}, layout.miniNext},
	} {
		if !themeUIHasControl(controls, pair.event, pair.bounds) {
			t.Errorf("missing mini-player control %T at %v", pair.event, pair.bounds)
		}
	}
	img := display.Render(state)
	centerX := (layout.miniPlayPause.Min.X + layout.miniPlayPause.Max.X) / 2
	centerY := (layout.miniPlayPause.Min.Y + layout.miniPlayPause.Max.Y) / 2
	if got, want := img.RGBAAt(centerX, centerY-10), parseThemeColor(theme.Default().Colors.Panel); got != want {
		t.Errorf("mini-player transport has a circular background: got %v, want panel %v", got, want)
	}
	paused := state
	paused.Player.Status = app.StatusPaused
	if pausedImage := display.Render(paused); imagesEqualInRect(img, pausedImage, layout.miniPlayPause) {
		t.Fatal("mini-player button did not switch between pause and play icons")
	}
}

func TestHomeRowsHighlightSelection(t *testing.T) {
	display := newTestDisplay(t)
	state := app.AppState{Screen: app.ScreenHome}
	img := display.Render(state)
	layout := layoutFor(state)
	row := layout.homeRows[0].Bounds

	state.Navigation.HomeIndex = 1
	otherSelection := display.Render(state)
	point := image.Pt(row.Min.X+4, row.Min.Y+6)
	if got, want := img.RGBAAt(point.X, point.Y), otherSelection.RGBAAt(point.X, point.Y); got == want {
		t.Fatal("selected home row has no panel highlight")
	}
	if got, want := img.RGBAAt(row.Min.X+1, row.Min.Y+8), parseThemeColor(theme.Default().Colors.Accent); got != want {
		t.Fatalf("selected home row marker = %v, want %v", got, want)
	}
	if got, want := otherSelection.RGBAAt(row.Min.X+5, row.Max.Y), parseThemeColor(theme.Default().Colors.Panel); got != want {
		t.Fatalf("home row separator = %v, want %v", got, want)
	}
}

func TestTrackViewportStaysInPlaceAsSelectionMovesUp(t *testing.T) {
	tracks := make([]music.Track, 20)
	for i := range tracks {
		tracks[i].ID = music.TrackID(fmt.Sprintf("track-%d", i))
	}
	state := app.AppState{
		Screen: app.ScreenTracks,
		Navigation: app.NavigationState{
			TrackIndex:        19,
			TrackScrollOffset: 14,
		},
		Library: app.LibraryState{Tracks: tracks},
	}
	atBottom := layoutFor(state)
	state.Navigation.TrackIndex = 18
	movingUp := layoutFor(state)
	if len(atBottom.trackRows) != len(movingUp.trackRows) {
		t.Fatalf("visible row count changed: bottom=%d moving up=%d",
			len(atBottom.trackRows), len(movingUp.trackRows))
	}
	for i := range atBottom.trackRows {
		if atBottom.trackRows[i] != movingUp.trackRows[i] {
			t.Fatalf("viewport moved before selection reached its top: bottom=%+v moving up=%+v",
				atBottom.trackRows, movingUp.trackRows)
		}
	}
	if got := movingUp.trackRows[0].Index; got != 14 {
		t.Fatalf("first visible track = %d, want 14", got)
	}
}

func TestTopEdgeShowsScreenHeader(t *testing.T) {
	display := newTestDisplay(t)
	headings := map[app.Screen]string{
		app.ScreenTracks: "Tracks", app.ScreenNowPlaying: "OpeniPod", app.ScreenSettings: "Settings",
	}
	for _, visual := range []theme.Theme{theme.Default(), theme.Cassette()} {
		for _, screen := range []app.Screen{app.ScreenHome, app.ScreenTracks, app.ScreenNowPlaying, app.ScreenSettings} {
			state := themeUITestState(visual, screen)
			state.Library.Refreshing = true
			state.SleepTimer = app.SleepTimerState{Duration: 15 * time.Minute, Remaining: 14 * time.Minute}
			layout := layoutFor(state)
			img := display.Render(state)
			want := image.NewRGBA(img.Bounds())
			background := *display
			background.palette = &visual.Colors
			background.scaleX, background.scaleY = 1, 1
			background.canvasSize = img.Bounds().Size()
			background.drawBackground(want, layout, visual.NowPlaying.Artwork == "cassette")
			bottom := 24
			if screen == app.ScreenHome &&
				countPixelsInRect(img, image.Rect(margin, 25, contentRight, 50), parseThemeColor(visual.Colors.Text)) == 0 {
				t.Errorf("%s Home is missing the OpeniPod title", visual.Name)
			}
			if screen != app.ScreenHome {
				background.renderBackHeader(want, layout.back, time.Now())
				bottom = backButtonSize
			}
			if title := headings[screen]; title != "" {
				background.renderScreenHeading(want, layout.back, title)
				if countPixelsInRect(img, image.Rect(ScreenWidth/2, 0, contentRight, bottom), parseThemeColor(visual.Colors.Text)) == 0 {
					t.Errorf("%s heading %q is missing from the right side", visual.Name, title)
				}
			}
			if !imagesEqualInRect(img, want, image.Rect(0, 0, ScreenWidth, bottom)) {
				t.Errorf("%s screen %v drew additional content in the top row", visual.Name, screen)
			}
		}
	}
}

func TestTrackArtworkAndDurationAreRendered(t *testing.T) {
	display := newTestDisplay(t)
	cover := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			cover.SetRGBA(x, y, color.RGBA{R: 220, G: 35, B: 45, A: 255})
		}
	}
	track := music.Track{ID: "covered", Title: "Track", Artist: "Artist", Duration: 4*time.Minute + 7*time.Second}
	state := app.AppState{
		Screen: app.ScreenTracks,
		Library: app.LibraryState{
			Tracks:  []music.Track{track},
			Artwork: map[music.TrackID]image.Image{track.ID: cover},
		},
	}
	img := display.Render(state)
	artwork := layoutFor(state).trackRows[0].Bounds
	if got := img.RGBAAt(artwork.Min.X+20, artwork.Min.Y+16); got != (color.RGBA{R: 220, G: 35, B: 45, A: 255}) {
		t.Fatalf("track cover center = %v", got)
	}
	if got := trackDuration(track.Duration); got != "4:07" {
		t.Fatalf("track duration = %q, want 4:07", got)
	}
	if got := trackDuration(0); got != "--:--" {
		t.Fatalf("unknown duration = %q, want --:--", got)
	}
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
	} {
		t.Run(test.name, func(t *testing.T) {
			state := app.AppState{
				Screen:     app.ScreenSettings,
				Navigation: app.NavigationState{SettingsIndex: test.selected},
			}
			img := display.Render(state)
			for _, row := range layoutFor(state).settingsRows {
				want := parseThemeColor(theme.Default().Colors.Panel)
				if row.Index == test.selected {
					want = parseThemeColor(theme.Default().Colors.Accent)
				}
				if got := img.RGBAAt(row.Bounds.Min.X+1, row.Bounds.Min.Y+5); got != want {
					t.Errorf("row %d selection = %v, want %v", row.Index, got, want)
				}
			}
		})
	}
}

func TestSettingsRowsAreTransparentAndSeparated(t *testing.T) {
	display := newTestDisplay(t)
	state := app.AppState{Screen: app.ScreenSettings, Navigation: app.NavigationState{SettingsIndex: 0}}
	img := display.Render(state)
	otherSelection := state
	otherSelection.Navigation.SettingsIndex = 1
	otherImg := display.Render(otherSelection)
	row := layoutFor(state).settingsRows[0].Bounds
	point := image.Pt(row.Min.X+4, row.Min.Y+5)
	if got, want := img.RGBAAt(point.X, point.Y), otherImg.RGBAAt(point.X, point.Y); got != want {
		t.Fatalf("settings row has an opaque background: selected=%v unselected=%v", got, want)
	}
	if got, want := img.RGBAAt(row.Min.X+5, row.Max.Y), parseThemeColor(theme.Default().Colors.Panel); got != want {
		t.Fatalf("settings row separator = %v, want %v", got, want)
	}
}

func TestTrackPopupRendersEqualizerPreset(t *testing.T) {
	display := newTestDisplay(t)
	settingsState := func(preset app.EqualizerPreset) app.AppState {
		return app.AppState{
			Screen:       app.ScreenNowPlaying,
			TrackOptions: app.TrackOptionsEqualizer,
			Settings:     app.SettingsState{Equalizer: preset},
		}
	}
	state := settingsState(app.EqualizerOff)
	region := trackPopupBounds(state, layoutFor(state).trackOptions, ScreenHeight)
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
	for _, index := range []int{app.SettingsVolume} {
		state.Navigation.SettingsIndex = index
		before := display.Render(state)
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
		var region image.Rectangle
		for _, row := range layoutFor(state).settingsRows {
			if row.Index == index {
				region = row.Bounds
				break
			}
		}
		if region.Empty() || imagesEqualInRect(before, display.Render(state), region) {
			t.Fatalf("setting %d label did not change", index)
		}
	}
	if state.Settings.Volume != 60 {
		t.Fatalf("pointer settings = %+v", state.Settings)
	}
	// Keep selection identical when comparing value pixels, not highlights.
	state.Navigation.SettingsIndex = 0
	after := display.Render(state)
	for _, index := range []int{app.SettingsVolume} {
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
			if got := img.RGBAAt(x, y); got != parseThemeColor(theme.Default().Colors.Background) {
				t.Fatalf("pixel (%d, %d) = %v, want gap before footer", x, y, got)
			}
		}
	}
	if countPixelsInRect(img, image.Rect(margin, errorTop, contentRight, footerRuleY-5), colorErrorPanel) == 0 {
		t.Fatal("error message panel was not rendered")
	}
	if countPixelsInRect(img, image.Rect(margin+8, 242, contentRight-8, errorBottom), parseThemeColor(theme.Default().Colors.Text)) == 0 {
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
	for _, screen := range []app.Screen{app.ScreenHome, app.ScreenNowPlaying, app.ScreenSettings} {
		controls := Controls(app.AppState{Screen: screen, Player: app.PlayerState{HasTrack: true}})
		events := []app.Event{app.PreviousPressed{}, app.PlayPausePressed{}, app.NextPressed{}}
		if screen != app.ScreenHome {
			events = append(events, app.BackPressed{})
		}
		if screen == app.ScreenSettings {
			events = append(events, app.VolumeChanged{Delta: -10}, app.VolumeChanged{Delta: 10})
		}
		for _, event := range events {
			if !hasControlEvent(controls, event) {
				t.Errorf("screen %v missing control event %#v", screen, event)
			}
		}
	}
	state := app.AppState{
		Screen: app.ScreenTracks,
		Player: app.PlayerState{HasTrack: true},
	}
	controls := Controls(state)
	for _, event := range []app.Event{app.BackPressed{}, app.OpenNowPlaying{}, app.PreviousPressed{}, app.PlayPausePressed{}, app.NextPressed{}} {
		if !hasControlEvent(controls, event) {
			t.Errorf("Tracks mini-player missing control event %#v", event)
		}
	}
	for _, event := range []app.Event{app.VolumeChanged{Delta: -10}, app.VolumeChanged{Delta: 10}} {
		if hasControlEvent(controls, event) {
			t.Errorf("Tracks still exposes global control event %#v", event)
		}
	}
}

func TestNowPlayingUsesOnlyAbsoluteTimelineSeeking(t *testing.T) {
	display := newTestDisplay(t)
	for _, status := range []app.PlaybackStatus{app.StatusPlaying, app.StatusPaused} {
		state := app.AppState{
			Screen: app.ScreenNowPlaying,
			Player: app.PlayerState{Track: music.Track{ID: "actual-track", Title: "Track", Duration: time.Minute}, HasTrack: true, Status: status},
		}
		controls := Controls(state)
		layout := layoutFor(state)
		if !layout.modern || layout.progressHit.Empty() || layout.progress.Empty() {
			t.Fatalf("modern seek timeline absent for status %v: %+v", status, layout)
		}
		if !hasControlEvent(controls, app.SeekTo{TrackID: state.Player.Track.ID}) {
			t.Fatalf("status %v has no current-track absolute seek target", status)
		}
		if !themeUIHasControl(controls, app.SeekTo{TrackID: state.Player.Track.ID}, layout.progressHit) {
			t.Fatalf("status %v seek target does not match progress bar hit bounds", status)
		}
		for _, c := range controls {
			if _, ok := c.Event.(app.SeekBy); ok {
				t.Errorf("status %v exposes deprecated +/-5s seek: %+v", status, c)
			}
		}
		img := display.Render(state)
		if countPixelsInRect(img, layout.progress, parseThemeColor(theme.Default().Colors.Progress)) == 0 {
			t.Errorf("status %v does not visibly render its seek rail", status)
		}
	}
}

func TestNowPlayingPlaybackModesRenderWithoutCoveringOtherContent(t *testing.T) {
	display := newTestDisplay(t)
	for _, size := range []image.Point{image.Pt(240, 320), image.Pt(240, 427), image.Pt(569, 427)} {
		state := app.AppState{
			Screen:   app.ScreenNowPlaying,
			Player:   app.PlayerState{Track: music.Track{ID: "mode", Title: "Music", Artist: "Artist", Duration: 4 * time.Minute}, HasTrack: true, Status: app.StatusPlaying, Position: time.Minute},
			Settings: app.DefaultSettings(),
		}
		layout := layoutForSize(state, size.Y)
		offset := image.Pt((size.X-ScreenWidth)/2, 0)
		modes := layout.playbackModes.Add(offset)
		if modes.Empty() || modes.Overlaps(layout.progressHit.Add(offset)) || modes.Overlaps(layout.artwork.Add(offset)) {
			t.Fatalf("mode labels missing or overlap visible blocks at %v: %v", size, modes)
		}
		baseline := display.RenderSize(state, size)
		state.Settings.Repeat = app.RepeatOne
		repeatOne := display.RenderSize(state, size)
		state.Settings.Repeat = app.RepeatOff
		state.Settings.Shuffle = true
		shuffleOn := display.RenderSize(state, size)
		if imagesEqualInRect(baseline, repeatOne, modes) || imagesEqualInRect(baseline, shuffleOn, modes) {
			t.Errorf("changing repeat/shuffle did not update visible mode indicator at %v", size)
		}
		for _, variant := range []*image.RGBA{repeatOne, shuffleOn} {
			for y := 0; y < size.Y; y++ {
				for x := 0; x < size.X; x++ {
					if image.Pt(x, y).In(modes) {
						continue
					}
					if baseline.RGBAAt(x, y) != variant.RGBAAt(x, y) {
						t.Fatalf("changing playback modes altered other UI pixels at %v (%d,%d)", size, x, y)
					}
				}
			}
		}
		for _, control := range ControlsForSize(state, size) {
			switch control.Event.(type) {
			case app.RepeatChanged, app.ShuffleChanged:
				t.Fatalf("mode indicator should remain display-only: %+v", control)
			}
		}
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
			switch control.Event.(type) {
			case app.SeekBy, app.SeekTo:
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
	if got := img.RGBAAt(margin+1, trackFirstY); got != parseThemeColor(theme.Default().Colors.Panel) {
		t.Fatalf("unselected track row pixel = %v, want themed panel", got)
	}
	if got := img.RGBAAt(margin+1, trackFirstY+trackRowStep); got != parseThemeColor(theme.Default().Colors.Accent) {
		t.Fatalf("selected track marker = %v, want themed accent", got)
	}
	if countPixelsInRect(img, image.Rect(112, transportTop, 166, transportBottom), parseThemeColor(theme.Default().Colors.Panel)) == 0 {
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
	header := image.Rect(130, 0, contentRight, headerRuleY)
	for _, screen := range []app.Screen{app.ScreenHome, app.ScreenTracks, app.ScreenNowPlaying, app.ScreenSettings} {
		state := app.AppState{Screen: screen, Settings: app.DefaultSettings()}
		idle := display.Render(state)
		state.Library.Refreshing = true
		busy := display.Render(state)
		layout := layoutFor(state)
		region := layout.statusFooter
		switch screen {
		case app.ScreenHome:
			region = layout.homeRows[app.HomeLibrary].Bounds
		case app.ScreenSettings:
			region = layout.settingsRows[app.SettingsUpdateLibrary].Bounds
		}
		if imagesEqualInRect(idle, busy, header) || countPixelsInRect(busy, header, parseThemeColor(theme.Default().Colors.Accent)) == 0 {
			t.Errorf("screen %v did not show refresh status at the reclaimed top edge", screen)
		}
		if screen == app.ScreenSettings {
			row := layoutFor(state).settingsRows[app.SettingsUpdateLibrary].Bounds
			if imagesEqualInRect(idle, busy, row) {
				t.Error("Update Library row did not show busy status")
			}
		}
	}
}

func TestContinueListeningHeroAndHitArea(t *testing.T) {
	display := newTestDisplay(t)
	track := music.Track{ID: "saved", Title: "A very long saved track title to check clipping", Duration: time.Minute}
	state, _ := app.Reduce(app.AppState{Library: app.LibraryState{Tracks: []music.Track{track}}}, app.PlaybackRestored{Track: track, Position: 15 * time.Second})
	for _, size := range []image.Point{image.Pt(ScreenWidth, ScreenHeight), image.Pt(ScreenWidth, 427), image.Pt(569, ScreenHeight)} {
		layout := layoutForSize(state, size.Y)
		if len(layout.homeRows) != 3 {
			t.Fatalf("home rows = %d, want three", len(layout.homeRows))
		}
		row := layout.homeArtwork
		want := row.Add(image.Pt((size.X-ScreenWidth)/2, 0))
		event := app.ItemActivated{Screen: app.ScreenHome, Index: app.HomeContinueListening, TrackID: track.ID}
		found := false
		for _, control := range ControlsForSize(state, size) {
			if control.Event == event {
				found = found || control.Bounds == want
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
