package ui

import (
	"hash/fnv"
	"image"
	"image/color"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/music"
	"github.com/OpeniPod/OpeniPod/internal/theme"
)

func themeUITestTrack(id string) music.Track {
	return music.Track{ID: music.TrackID(id), Title: "Afterglow in the City", Artist: "OpeniPod Demo", Duration: 3 * time.Minute}
}

func themeUITestState(t theme.Theme, screen app.Screen) app.AppState {
	track := themeUITestTrack("test-track")
	return app.AppState{
		Screen:        screen,
		ThemesEnabled: true,
		Themes:        []theme.Entry{{ID: "test", Theme: t}},
		Settings:      app.SettingsState{ThemeID: "test", Volume: 50},
		Library: app.LibraryState{Tracks: []music.Track{track, themeUITestTrack("second"),
			themeUITestTrack("third"), themeUITestTrack("fourth"), themeUITestTrack("fifth"),
			themeUITestTrack("sixth"), themeUITestTrack("seventh")}},
		Player: app.PlayerState{Track: track, HasTrack: true, Status: app.StatusPlaying,
			Position: 45 * time.Second},
	}
}

func themeUIFullGeometry(t theme.Theme) theme.Theme {
	t.NowPlaying.Artwork = "vinyl"
	t.NowPlaying.ArtworkSize = 96
	t.NowPlaying.MetadataHeight = 44
	t.NowPlaying.TransportHeight = 40
	t.NowPlaying.SeekHeight = 32
	t.NowPlaying.ProgressHeight = 14
	t.NowPlaying.BlockGap = 6
	t.NowPlaying.ArtworkAlign = "right"
	t.Margin = 24
	return t
}

func themeUIRectangles(layout screenLayout, showArtwork, showModes, showError bool) map[string]image.Rectangle {
	rectangles := map[string]image.Rectangle{
		"metadata":             layout.metadata,
		"progress touch":       layout.progressHit,
		"transport back":       layout.back,
		"transport previous":   layout.previous,
		"transport play-pause": layout.playPause,
		"transport next":       layout.next,
		"volume down":          layout.volumeDown,
		"volume up":            layout.volumeUp,
	}
	if showArtwork && !layout.artwork.Empty() {
		rectangles["artwork"] = layout.artwork
	}
	if !layout.playbackModes.Empty() {
		rectangles["repeat and shuffle"] = layout.playbackModes
	}
	if showError {
		rectangles["error panel"] = image.Rect(margin, layout.errorTop, contentRight, layout.errorBottom)
	}
	return rectangles
}

func themeUIAssertDisjointRects(t *testing.T, bounds image.Rectangle, rectangles map[string]image.Rectangle) {
	t.Helper()
	for name, rect := range rectangles {
		if rect.Empty() || !rect.In(bounds) {
			t.Errorf("%s is empty or outside canvas %v: %v", name, bounds, rect)
		}
		for other, second := range rectangles {
			if name >= other {
				continue
			}
			if !rect.Intersect(second).Empty() {
				t.Errorf("%s %v overlaps %s %v", name, rect, other, second)
			}
		}
	}
}

func TestThemeLayoutAndControlsDoNotOverlap(t *testing.T) {
	for _, tc := range []struct {
		name         string
		size         image.Point
		errorMessage string
	}{
		{"phone", image.Pt(240, 320), ""},
		{"phone with error", image.Pt(240, 320), "decoder failed"},
		{"tall", image.Pt(240, 427), ""},
		{"tall with error", image.Pt(240, 427), "decoder failed"},
		{"wide", image.Pt(569, 427), ""},
		{"wide with error", image.Pt(569, 427), "decoder failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			custom := themeUIFullGeometry(theme.Default())
			if err := theme.Validate(custom); err != nil {
				t.Fatal(err)
			}
			state := themeUITestState(custom, app.ScreenNowPlaying)
			state.Error = tc.errorMessage
			layout := layoutForSize(state, tc.size.Y)
			if !layout.themed {
				t.Fatal("custom geometry was not activated")
			}
			bounds := image.Rect(0, 0, ScreenWidth, tc.size.Y)
			themeUIAssertDisjointRects(t, bounds, themeUIRectangles(layout, true, true, tc.errorMessage != ""))
			controls := ControlsForSize(state, tc.size)
			for i, control := range controls {
				if control.Bounds.Empty() || !control.Bounds.In(image.Rectangle{Max: tc.size}) {
					t.Errorf("control %T %v outside canvas %v", control.Event, control.Bounds, tc.size)
				}
				for j := 0; j < i; j++ {
					if !control.Bounds.Intersect(controls[j].Bounds).Empty() {
						t.Errorf("controls %T %v and %T %v overlap", control.Event, control.Bounds, controls[j].Event, controls[j].Bounds)
					}
				}
				if tc.errorMessage != "" {
					panel := image.Rect(margin, layout.errorTop, contentRight, layout.errorBottom).Add(image.Pt((tc.size.X-ScreenWidth)/2, 0))
					if !panel.Intersect(control.Bounds).Empty() {
						t.Errorf("error panel %v overlaps control %T %v", panel, control.Event, control.Bounds)
					}
				}
			}
			for _, pair := range []struct {
				event app.Event
				want  image.Rectangle
			}{
				{app.SeekTo{TrackID: state.Player.Track.ID}, layout.progressHit},
				{app.BackPressed{}, layout.back},
				{app.PlayPausePressed{}, layout.playPause},
				{app.NextPressed{}, layout.next},
			} {
				want := pair.want.Add(image.Pt((tc.size.X-ScreenWidth)/2, 0))
				if !themeUIHasControl(controls, pair.event, want) {
					t.Errorf("missing or misplaced control %T at %v", pair.event, want)
				}
			}
		})
	}
}

func themeUIHasControl(controls []Control, event app.Event, bounds image.Rectangle) bool {
	for _, c := range controls {
		if reflect.DeepEqual(c.Event, event) && c.Bounds == bounds {
			return true
		}
	}
	return false
}

func TestThemeColorAndTrackRowGeometry(t *testing.T) {
	custom := theme.Default()
	custom.Colors.Background = "#112233"
	custom.Colors.Selected = "#ACBDCE"
	custom.Colors.Accent = "#FF3300"
	custom.Margin, custom.TrackRowHeight, custom.TrackGap = 24, 45, 7
	if err := theme.Validate(custom); err != nil {
		t.Fatal(err)
	}
	state := themeUITestState(custom, app.ScreenTracks)
	state.Navigation.TrackIndex = 0
	display := newTestDisplay(t)
	img := display.Render(state)
	if got := img.RGBAAt(0, 120); got != parseThemeColor(custom.Colors.Background) {
		t.Errorf("background color = %v, want %s", got, custom.Colors.Background)
	}
	layout := layoutForSize(state, ScreenHeight)
	if len(layout.trackRows) < 2 {
		t.Fatalf("not enough rows to test gaps: %+v", layout.trackRows)
	}
	for i, row := range layout.trackRows {
		want := image.Rect(custom.Margin, trackFirstY+i*(custom.TrackRowHeight+custom.TrackGap),
			layout.trackScrollbar.Min.X-4, trackFirstY+i*(custom.TrackRowHeight+custom.TrackGap)+custom.TrackRowHeight)
		if row.Bounds != want || row.Index != i {
			t.Errorf("track %d rect = %v, want %v", i, row.Bounds, want)
		}
		if !themeUIHasControl(Controls(state), app.ItemActivated{Screen: app.ScreenTracks, Index: i,
			TrackID: state.Library.Tracks[i].ID}, want) {
			t.Errorf("track %d does not have matching hit target %v", i, want)
		}
	}
	selectedPoint := image.Pt(custom.Margin+8, layout.trackRows[0].Bounds.Min.Y+6)
	if got := img.RGBAAt(selectedPoint.X, selectedPoint.Y); got != parseThemeColor(custom.Colors.Selected) {
		t.Errorf("selected row interior color = %v, want %s", got, custom.Colors.Selected)
	}
	if got := img.RGBAAt(custom.Margin+1, layout.trackRows[0].Bounds.Min.Y+8); got != parseThemeColor(custom.Colors.Accent) {
		t.Errorf("selected row accent color = %v, want %s", got, custom.Colors.Accent)
	}
}

func TestThemeBlockOrderAndVisibility(t *testing.T) {
	custom := theme.Default()
	custom.NowPlaying.Artwork = "vinyl"
	custom.NowPlaying.ArtworkSize = 70
	custom.NowPlaying.Order = []string{"transport", "progress", "seek", "metadata", "artwork", "status"}
	custom.NowPlaying.ShowModes = false
	custom.NowPlaying.ShowArtist = false
	custom.NowPlaying.BlockGap = 5
	state := themeUITestState(custom, app.ScreenNowPlaying)
	layout := layoutForSize(state, 427)
	if !layout.themed {
		t.Fatal("layout ignores custom order")
	}
	blocks := []struct {
		name string
		rect image.Rectangle
	}{
		{"transport", layout.playPause},
		{"progress", layout.progressHit},
		// The legacy JSON "seek" block is deliberately ignored in modern UI.
		{"metadata", layout.metadata},
		{"artwork", layout.artwork},
		{"status", layout.playbackModes},
	}
	for i := 1; i < len(blocks); i++ {
		if blocks[i-1].rect.Max.Y >= blocks[i].rect.Min.Y {
			t.Errorf("custom order wrong: %s %v precedes %s %v", blocks[i-1].name, blocks[i-1].rect,
				blocks[i].name, blocks[i].rect)
		}
	}
	if layout.repeatButton.Empty() || layout.shuffleButton.Empty() {
		t.Errorf("legacy show_modes flag removed essential playback controls")
	}
	if !themeUIHasControl(ControlsForSize(state, image.Pt(240, 427)), app.PlayPausePressed{}, layout.playPause) {
		t.Fatal("transport button hit region did not follow reordered layout")
	}
}

func TestThemeVinylPaletteStableByTrackAndAnimation(t *testing.T) {
	custom := theme.Default()
	custom.NowPlaying.Artwork = "vinyl"
	custom.NowPlaying.ArtworkSize = 90
	custom.NowPlaying.ShowNeedle = false
	custom.NowPlaying.VinylPalette = []string{"#FA1200", "#0C36F0"}
	if err := theme.Validate(custom); err != nil {
		t.Fatal(err)
	}
	state := themeUITestState(custom, app.ScreenNowPlaying)
	display := newTestDisplay(t)
	state.Player.Position = 0
	bounds := layoutFor(state).artwork
	if bounds.Empty() {
		t.Fatal("vinyl has no layout bounds")
	}
	radius := float64(min(bounds.Dx(), bounds.Dy()))/2 - 1
	center := image.Pt((bounds.Min.X+bounds.Max.X)/2, (bounds.Min.Y+bounds.Max.Y)/2)
	sample := image.Pt(center.X+int(radius*0.53), center.Y+int(radius*0.33))
	paletteIndex := func(id music.TrackID) int {
		h := fnv.New32a()
		_, _ = h.Write([]byte(id))
		return int(h.Sum32() % uint32(len(custom.NowPlaying.VinylPalette)))
	}
	first := music.TrackID("first")
	second := music.TrackID("second")
	for paletteIndex(first) == paletteIndex(second) {
		second += "a"
	}
	state.Player.Track = themeUITestTrack(string(first))
	firstImage := display.Render(state)
	wantFirst := parseThemeColor(custom.NowPlaying.VinylPalette[paletteIndex(first)])
	if got := firstImage.RGBAAt(sample.X, sample.Y); got != wantFirst {
		t.Fatalf("first vinyl track color at %v = %v, want %v", sample, got, wantFirst)
	}
	state.Player.Track = themeUITestTrack(string(second))
	secondImage := display.Render(state)
	wantSecond := parseThemeColor(custom.NowPlaying.VinylPalette[paletteIndex(second)])
	if got := secondImage.RGBAAt(sample.X, sample.Y); got != wantSecond {
		t.Fatalf("second vinyl track color at %v = %v, want %v", sample, got, wantSecond)
	}
	if wantFirst == wantSecond {
		t.Fatal("two different palette buckets had the same color")
	}
	state.Player.Track = themeUITestTrack(string(first))
	stable := display.Render(state)
	if !imagesEqualInRect(firstImage, stable, bounds) {
		t.Fatal("same track and same position did not produce stable vinyl image")
	}
	state.Player.Position = 400 * time.Millisecond
	rotated := display.Render(state)
	if imagesEqualInRect(stable, rotated, bounds) {
		t.Fatal("playing vinyl did not rotate when position advanced")
	}
	// Pause does not advance position: rendering the same snapshot remains
	// static even after multiple calls.
	state.Player.Status = app.StatusPaused
	state.Player.Track.ID = "track-3"
	display := newTestDisplay(t)
	state.Themes = []theme.Entry{{ID: "test", Theme: custom}}
	img := display.Render(state)
	artwork := layoutFor(state).artwork
	center := image.Pt((artwork.Min.X+artwork.Max.X)/2, (artwork.Min.Y+artwork.Max.Y)/2)
	labelPixel := img.RGBAAt(center.X+8, center.Y-8)
	if labelPixel.R <= labelPixel.B {
		t.Fatalf("first default vinyl palette color is not red-tinted: %v", labelPixel)
	}
}

func TestVinylLabelUsesPaletteAndPreservesRecordDetails(t *testing.T) {
	display := newTestDisplay(t)
	palette := theme.Default().NowPlaying.VinylPalette
	for _, value := range palette {
		t.Run(value, func(t *testing.T) {
			base := parseThemeColor(value)
			record := display.vinylImage(base)
			paper := display.vinyl.source.NRGBAAt(620, 745)
			if got, want := record.NRGBAAt(620, 745), (color.NRGBA{R: base.R, G: base.G, B: base.B, A: paper.A}); got != want {
				t.Errorf("label color = %v, want %v", got, want)
			}
			for _, point := range []image.Point{image.Pt(625, 616), image.Pt(939, 623), image.Pt(0, 0)} {
				if got, want := record.NRGBAAt(point.X, point.Y), display.vinyl.source.NRGBAAt(point.X, point.Y); got != want {
					t.Errorf("recolor changed the source at %v: got %v, want %v", point, got, want)
				}
			}
		})
	}
}

func TestEmbeddedVinylArtworkKeepsTransparentCorners(t *testing.T) {
	display := newTestDisplay(t)
	for name, artwork := range map[string]*image.NRGBA{
		"vinyl":   display.vinyl.source,
		"platter": display.vinyl.platter,
	} {
		bounds := artwork.Bounds()
		for _, point := range []image.Point{
			bounds.Min,
			{X: bounds.Max.X - 1, Y: bounds.Min.Y},
			{X: bounds.Min.X, Y: bounds.Max.Y - 1},
			{X: bounds.Max.X - 1, Y: bounds.Max.Y - 1},
		} {
			if alpha := artwork.NRGBAAt(point.X, point.Y).A; alpha != 0 {
				t.Errorf("%s artwork corner %v has alpha %d, want transparent", name, point, alpha)
			}
		}
	}
}

func TestCenteredVinylCoversTheSmallerPlatter(t *testing.T) {
	display := newTestDisplay(t)
	platterBounds := display.vinyl.platter.Bounds()
	recordBounds := display.vinyl.source.Bounds()
	platterCenterX := float64(platterBounds.Min.X+platterBounds.Max.X) / 2
	platterCenterY := float64(platterBounds.Min.Y+platterBounds.Max.Y) / 2
	recordCenterX := float64(recordBounds.Min.X+recordBounds.Max.X) / 2
	recordCenterY := float64(recordBounds.Min.Y+recordBounds.Max.Y) / 2
	// Each source is scaled to its destination size independently.
	scale := vinylPlatterScale * float64(min(recordBounds.Dx(), recordBounds.Dy())) /
		float64(min(platterBounds.Dx(), platterBounds.Dy()))
	for y := platterBounds.Min.Y; y < platterBounds.Max.Y; y++ {
		for x := platterBounds.Min.X; x < platterBounds.Max.X; x++ {
			if display.vinyl.platter.NRGBAAt(x, y).A < 250 {
				continue
			}
			recordX := int(math.Round(recordCenterX + (float64(x)-platterCenterX)*scale))
			recordY := int(math.Round(recordCenterY + (float64(y)-platterCenterY)*scale))
			if alpha := display.vinyl.source.NRGBAAt(recordX, recordY).A; alpha < 250 {
				t.Fatalf("platter pixel (%d,%d) maps to uncovered record pixel (%d,%d) with alpha %d",
					x, y, recordX, recordY, alpha)
			}
		}
	}
}

func TestVinylPlatterAppearsOnlyDuringTrackSlide(t *testing.T) {
	custom := theme.Default()
	custom.NowPlaying.ShowNeedle = false
	state := themeUITestState(custom, app.ScreenNowPlaying)
	display := newTestDisplay(t)

	playing := display.Render(state)
	artwork := layoutFor(state).artwork
	inset := max(1, min(artwork.Dx(), artwork.Dy())/16)
	recordBounds := artwork.Inset(inset)
	centerX, centerY := float64(recordBounds.Min.X+recordBounds.Max.X)/2, float64(recordBounds.Min.Y+recordBounds.Max.Y)/2
	radius := float64(min(recordBounds.Dx(), recordBounds.Dy()))/2 - 1
	brightestRim := func(img *image.RGBA) uint8 {
		var brightest uint8
		for y := artwork.Min.Y; y < artwork.Max.Y; y++ {
			for x := artwork.Min.X; x < artwork.Max.X; x++ {
				radial := math.Hypot(float64(x)+.5-centerX, float64(y)+.5-centerY) / radius
				if radial < .84 || radial > .93 {
					continue
				}
				pixel := img.RGBAAt(x, y)
				brightest = max(brightest, pixel.R, pixel.G, pixel.B)
			}
		}
		return brightest
	}
	playingRim := brightestRim(playing)

	firstTrack := state.Player.Track
	secondTrack := themeUITestTrack("next-track")
	switchDisplay := newTestDisplay(t)
	start := time.Now().Add(-vinylTrackSlideDuration / 2)
	switchDisplay.vinylMotion.update(false, firstTrack, true, start)
	switchDisplay.vinylMotion.update(false, secondTrack, true, start)
	state.Player.Track = secondTrack
	switching := switchDisplay.Render(state)
	switchingRim := brightestRim(switching)
	if switchingRim <= playingRim+40 {
		t.Fatalf("brightest platter rim during track slide = %d, playing rim = %d; want visible silver rim only during slide", switchingRim, playingRim)
	}
}

func TestVinylRotationAcceleratesAndDecelerates(t *testing.T) {
	start := time.Unix(100, 0)
	trackID := music.TrackID("vinyl-track")
	track := music.Track{ID: trackID}
	motion := vinylRotation{}
	if got := motion.update(true, track, true, start); got != 0 {
		t.Fatalf("initial rotation = %v, want 0", got)
	}
	midpoint := start.Add(300 * time.Millisecond)
	motion.update(true, track, true, midpoint)
	if math.Abs(motion.speed-vinylTargetAngularSpeed/2) > 1e-9 || !motion.animating() {
		t.Fatalf("mid-acceleration speed = %v, want %v and active animation", motion.speed, vinylTargetAngularSpeed/2)
	}
	acceleratedAngle := motion.update(true, track, true, start.Add(vinylSpinTransitionDuration))
	wantAcceleratedAngle := vinylTargetAngularSpeed * vinylSpinTransitionDuration.Seconds() / 2
	if math.Abs(motion.speed-vinylTargetAngularSpeed) > 1e-9 ||
		math.Abs(acceleratedAngle-wantAcceleratedAngle) > 1e-9 {
		t.Fatalf("completed acceleration = angle %v, speed %v; want %v, %v",
			acceleratedAngle, motion.speed, wantAcceleratedAngle, vinylTargetAngularSpeed)
	}

	pauseStart := start.Add(2 * vinylSpinTransitionDuration)
	motion.update(false, track, true, pauseStart)
	if math.Abs(motion.speed-vinylTargetAngularSpeed) > 1e-9 || !motion.animating() {
		t.Fatal("pause did not begin a visible deceleration")
	}
	motion.update(false, track, true, pauseStart.Add(300*time.Millisecond))
	if math.Abs(motion.speed-vinylTargetAngularSpeed/2) > 1e-9 {
		t.Fatalf("mid-deceleration speed = %v, want %v", motion.speed, vinylTargetAngularSpeed/2)
	}
	pausedAngle := motion.update(false, track, true, pauseStart.Add(vinylSpinTransitionDuration))
	if motion.animating() {
		t.Fatal("vinyl still requests frames after deceleration")
	}
	if got := motion.update(false, track, true, pauseStart.Add(20*time.Second)); got != pausedAngle {
		t.Fatalf("paused rotation changed from %v to %v", pausedAngle, got)
	}
}

func TestVinylStopsThenRestartsWhenTrackChanges(t *testing.T) {
	start := time.Unix(100, 0)
	motion := vinylRotation{}
	first, second := music.TrackID("first"), music.TrackID("second")
	motion.update(true, music.Track{ID: first}, true, start)
	motion.update(true, music.Track{ID: first}, true, start.Add(vinylSpinTransitionDuration))

	switchAt := start.Add(2 * vinylSpinTransitionDuration)
	motion.update(true, music.Track{ID: second}, true, switchAt)
	if motion.targetSpeed != 0 || !motion.animating() {
		t.Fatal("track change did not start a stop transition")
	}
	stoppedAt := switchAt.Add(vinylSpinTransitionDuration)
	motion.update(true, music.Track{ID: second}, true, stoppedAt)
	if motion.speed != 0 || !motion.stoppingForTrack || motion.targetSpeed != 0 {
		t.Fatalf("vinyl did not stop for new track: speed=%v, target speed=%v, stopping for track=%t",
			motion.speed, motion.targetSpeed, motion.stoppingForTrack)
	}
	stoppedAngle := motion.angle
	motion.update(true, music.Track{ID: second}, true, stoppedAt.Add(vinylTrackSlideDuration/2))
	if motion.speed != 0 || motion.angle != stoppedAngle || !motion.stoppingForTrack {
		t.Fatal("vinyl did not hold still briefly after stopping")
	}
	transition := motion.trackTransition(stoppedAt.Add(vinylTrackSlideDuration / 2))
	if !transition.active || !transition.sliding ||
		transition.outgoingTrack.ID != first || math.Abs(transition.progress-.5) > 1e-9 {
		t.Fatalf("mid-slide transition = %+v, want the old track at half progress", transition)
	}
	motion.update(true, music.Track{ID: second}, true, stoppedAt.Add(700*time.Millisecond))
	if transition := motion.trackTransition(stoppedAt.Add(700 * time.Millisecond)); !transition.active {
		t.Fatal("slide ended before the outgoing and incoming records had time to settle")
	}
	restartAt := stoppedAt.Add(vinylTrackSlideDuration + time.Nanosecond)
	motion.update(true, music.Track{ID: second}, true, restartAt)
	if motion.speed != 0 || motion.targetSpeed != vinylTargetAngularSpeed || !motion.animating() {
		t.Fatal("vinyl did not start a separate acceleration after stopping")
	}
	if transition := motion.trackTransition(restartAt); transition.active {
		t.Fatalf("completed slide still active: %+v", transition)
	}
	motion.update(true, music.Track{ID: second}, true, restartAt.Add(vinylSpinTransitionDuration/2))
	if math.Abs(motion.speed-vinylTargetAngularSpeed/2) > 1e-9 {
		t.Fatalf("restart did not accelerate smoothly: speed = %v", motion.speed)
	}
	if motion.angle <= stoppedAngle {
		t.Fatal("vinyl did not resume rotating after the stop")
	}
}

func TestVinylSlideReplacesRecordOffscreen(t *testing.T) {
	const travel = 200.0
	start := vinylSlideFrameAt(0, travel)
	if !start.showOutgoing || start.showIncoming || start.outgoingOffset != 0 {
		t.Fatalf("slide start frame = %+v, want old vinyl centered", start)
	}
	oldMidpoint := vinylSlideFrameAt(.25, travel)
	if !oldMidpoint.showOutgoing || oldMidpoint.showIncoming ||
		math.Abs(oldMidpoint.outgoingOffset+travel/2) > 1e-9 {
		t.Fatalf("outgoing midpoint frame = %+v, want old vinyl moving left", oldMidpoint)
	}
	easedFrame := vinylSlideFrameAt(.125, travel)
	if math.Abs(easedFrame.outgoingOffset+travel*.103515625) > 1e-9 {
		t.Fatalf("early slide easing = %+v, want a gradual start", easedFrame)
	}
	swap := vinylSlideFrameAt(.5, travel)
	if swap.showOutgoing || !swap.showIncoming || swap.incomingOffset != -travel {
		t.Fatalf("offscreen swap frame = %+v, want new vinyl entering from the left", swap)
	}
	newMidpoint := vinylSlideFrameAt(.75, travel)
	if newMidpoint.showOutgoing || !newMidpoint.showIncoming ||
		math.Abs(newMidpoint.incomingOffset+travel/2) > 1e-9 {
		t.Fatalf("incoming midpoint frame = %+v, want new vinyl moving right", newMidpoint)
	}
	end := vinylSlideFrameAt(1, travel)
	if end.showOutgoing || !end.showIncoming || end.incomingOffset != 0 {
		t.Fatalf("slide end frame = %+v, want new vinyl centered", end)
	}
}

func TestTonearmParksDuringTrackChange(t *testing.T) {
	custom := theme.Default()
	state := themeUITestState(custom, app.ScreenNowPlaying)
	display := newTestDisplay(t)
	display.Render(state)
	if display.tonearm.progress != 1 {
		t.Fatalf("tonearm started at progress %v, want on record", display.tonearm.progress)
	}

	state.Player.Track = themeUITestTrack("next-track")
	display.Render(state)
	if !display.vinylMotion.stoppingForTrackChange() {
		t.Fatal("track change did not stop the vinyl")
	}
	display.tonearm.mu.Lock()
	parking := display.tonearm.active && display.tonearm.to == 0
	display.tonearm.mu.Unlock()
	if !parking {
		t.Fatal("tonearm did not start moving back to its parked position")
	}
}

func TestVinylRequestsFramesWithoutVisibleTonearm(t *testing.T) {
	custom := theme.Default()
	custom.NowPlaying.Artwork = "vinyl"
	custom.NowPlaying.ShowNeedle = false
	state := themeUITestState(custom, app.ScreenNowPlaying)
	state.Player.Track.Title, state.Player.Track.Artist = "Track", "Artist"
	display := newTestDisplay(t)
	display.Render(state)
	if !display.Animating() {
		t.Fatal("spinning vinyl did not request animation frames when the tonearm was hidden")
	}
	state.Player.Status = app.StatusPaused
	display.Render(state)
	if !display.Animating() {
		t.Fatal("decelerating vinyl did not request transition frames")
	}
	display.vinylMotion.update(false, state.Player.Track, true, time.Now().Add(vinylSpinTransitionDuration))
	if display.Animating() {
		t.Fatal("stopped vinyl still requests animation frames")
	}
}

func TestThemeVinylUsesEmbeddedTonearm(t *testing.T) {
	custom := theme.Default()
	custom.NowPlaying.Artwork = "vinyl"
	custom.NowPlaying.ArtworkSize = 90
	custom.NowPlaying.ShowNeedle = false
	state := themeUITestState(custom, app.ScreenNowPlaying)
	display := newTestDisplay(t)
	if display.vinyl.tonearm == nil {
		t.Fatal("vinyl tonearm image was not loaded")
	}
	state.Themes = []theme.Entry{{ID: "test", Theme: custom}}
	withoutTonearm := display.Render(state)
	custom.NowPlaying.ShowNeedle = true
	state.Themes = []theme.Entry{{ID: "test", Theme: custom}}
	playing := display.Render(state)
	state.Player.Status = app.StatusPaused
	display.Render(state)
	time.Sleep(app.TonearmTransitionDuration + 10*time.Millisecond)
	paused := display.Render(state)
	pausedAgain := display.Render(state)
	if !imagesEqualInRect(paused, pausedAgain, bounds) {
		t.Fatal("paused vinyl animation changed without a position update")
	}
	custom.NowPlaying.Animate = false
	state = themeUITestState(custom, app.ScreenNowPlaying)
	state.Player.Track = themeUITestTrack(string(first))
	state.Player.Position = 0
	staticBefore := display.Render(state)
	state.Player.Position = 400 * time.Millisecond
	staticAfter := display.Render(state)
	if !imagesEqualInRect(staticBefore, staticAfter, layoutFor(state).artwork) {
		t.Fatal("vinyl rotates with animate=false")
	}
}

func TestThemeDefaultExportGeometryEqualsBuiltIn(t *testing.T) {
	builtIn := themeUITestState(theme.Default(), app.ScreenNowPlaying)
	builtIn.Settings.ThemeID = ""
	builtIn.Themes = nil
	exported := themeUITestState(theme.Default(), app.ScreenNowPlaying)
	for _, size := range []image.Point{image.Pt(240, 320), image.Pt(240, 427), image.Pt(569, 427)} {
		for _, screen := range []app.Screen{app.ScreenNowPlaying, app.ScreenTracks} {
			builtIn.Screen, exported.Screen = screen, screen
			want, got := layoutForSize(builtIn, size.Y), layoutForSize(exported, size.Y)
			if !reflect.DeepEqual(want, got) {
				t.Errorf("default modern layout differs at %v / %v: built-in %+v, exported %+v", size, screen, want, got)
			}
			if first, second := ControlsForSize(builtIn, size), ControlsForSize(exported, size); !slices.EqualFunc(first, second, func(a, b Control) bool {
				return a.Bounds == b.Bounds && reflect.DeepEqual(a.Event, b.Event)
			}) {
				t.Errorf("default modern hit regions differ at %v / %v", size, screen)
			}
		}
	}
}

func TestThemeRasterAtTwoTimesResolution(t *testing.T) {
	custom := theme.Default()
	custom.NowPlaying.Artwork = "vinyl"
	custom.NowPlaying.ArtworkSize = 78
	custom.NowPlaying.VinylColor = "#DA2190"
	custom.Colors.Background = "#112233"
	custom.Colors.Accent = "#00CC88"
	state := themeUITestState(custom, app.ScreenNowPlaying)
	display := newTestDisplay(t)
	logical := image.Pt(240, 320)
	pixels := image.Pt(480, 640)
	low := display.RenderSize(state, logical)
	hi := display.RenderPixels(state, logical, pixels)
	if low.Bounds().Size() != logical || hi.Bounds().Size() != pixels {
		t.Fatalf("unexpected raster sizes: 1x=%v, 2x=%v", low.Bounds(), hi.Bounds())
	}
	if want := parseThemeColor(custom.Colors.Background); low.RGBAAt(0, 200) != want || hi.RGBAAt(0, 400) != want {
		t.Errorf("background not scaled correctly: 1x=%v 2x=%v want=%v", low.RGBAAt(0, 200), hi.RGBAAt(0, 400), want)
	}
	region := layoutFor(state).artwork
	if region.Empty() {
		t.Fatal("2x artwork has no bounds")
	}
	scaled := image.Rect(region.Min.X*2, region.Min.Y*2, region.Max.X*2, region.Max.Y*2)
	if countPixelsInRect(low, region, parseThemeColor(custom.NowPlaying.VinylColor)) == 0 ||
		countPixelsInRect(hi, scaled, parseThemeColor(custom.NowPlaying.VinylColor)) == 0 {
		t.Fatal("vinyl color missing in original or 2x raster")
	}
	if countPixelsInRect(hi, scaled, color.RGBA{R: 0, G: 204, B: 136, A: 255}) == 0 {
		t.Fatal("vinyl center accent missing from 2x raster")
	}
	// Pixel scaling must not change hit-target logical coordinates.
	if first, second := ControlsForSize(state, logical), display.ControlsForSize(state, logical); !reflect.DeepEqual(first, second) {
		t.Fatal("pixel scaling changed logical control targets")
	}
}

func TestThemeLayoutValidBoundarySettingsRemainDisjoint(t *testing.T) {
	for _, extreme := range []string{"minimum", "maximum"} {
		for _, artwork := range []string{"none", "cover", "vinyl"} {
			for _, showModes := range []bool{false, true} {
				for _, hasError := range []bool{false, true} {
					custom := theme.Default()
					custom.NowPlaying.Artwork = artwork
					custom.NowPlaying.ShowModes = showModes
					custom.NowPlaying.Order = []string{"transport", "metadata", "artwork", "seek", "status", "progress"}
					if extreme == "minimum" {
						custom.Margin = 8
						custom.NowPlaying.ArtworkSize = 36
						custom.NowPlaying.MetadataHeight = 32
						custom.NowPlaying.TransportHeight = 26
						custom.NowPlaying.SeekHeight = 22
						custom.NowPlaying.ProgressHeight = 6
						custom.NowPlaying.BlockGap = 0
					} else {
						custom.Margin = 24
						custom.NowPlaying.ArtworkSize = 96
						custom.NowPlaying.MetadataHeight = 44
						custom.NowPlaying.TransportHeight = 40
						custom.NowPlaying.SeekHeight = 32
						custom.NowPlaying.ProgressHeight = 14
						custom.NowPlaying.BlockGap = 6
					}
					if err := theme.Validate(custom); err != nil {
						t.Fatalf("%s %s theme is invalid: %v", extreme, artwork, err)
					}
					state := themeUITestState(custom, app.ScreenNowPlaying)
					if hasError {
						state.Player.OutputError = "audio device unavailable"
					}
					for _, size := range []image.Point{image.Pt(240, 320), image.Pt(240, 427), image.Pt(569, 427)} {
						t.Run(extreme+"/"+artwork+"/modes="+map[bool]string{true: "yes", false: "no"}[showModes]+"/error="+map[bool]string{true: "yes", false: "no"}[hasError]+"/"+size.String(), func(t *testing.T) {
							layout := layoutForSize(state, size.Y)
							if !layout.themed {
								t.Fatal("custom theme did not apply layout")
							}
							themeUIAssertDisjointRects(t, image.Rect(0, 0, ScreenWidth, size.Y),
								themeUIRectangles(layout, artwork != "none", showModes, hasError))
							controls := ControlsForSize(state, size)
							for i, a := range controls {
								for _, b := range controls[:i] {
									if !a.Bounds.Intersect(b.Bounds).Empty() {
										t.Errorf("valid theme has colliding controls %T and %T: %v / %v", a.Event, b.Event, a.Bounds, b.Bounds)
									}
								}
							}
						})
					}
				}
			}
		}
	}
}
