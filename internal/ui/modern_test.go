package ui

import (
	"image"
	"image/color"
	"reflect"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/music"
	"github.com/OpeniPod/OpeniPod/internal/theme"
)

func modernTestState() app.AppState {
	s := themeUITestState(theme.Default(), app.ScreenNowPlaying)
	s.Settings.ThemeID = ""
	s.Themes = nil
	s.Player.Track = music.Track{ID: "actual-track-id", Title: "Midnight Ride", Artist: "OpeniPod Test", Duration: 3 * time.Minute}
	s.Player.Position = 45 * time.Second
	return s
}

func TestDefaultNowPlayingUsesLargeVinyl(t *testing.T) {
	s := modernTestState()
	if got := activeTheme(s).NowPlaying.Artwork; got != "vinyl" {
		t.Fatalf("default artwork = %q, want vinyl", got)
	}
	layout := layoutForSize(s, ScreenHeight)
	if layout.artwork.Dx() < ScreenWidth/2 || layout.artwork.Dx() != layout.artwork.Dy() {
		t.Fatalf("default vinyl is not prominent and square: %v", layout.artwork)
	}
	display := newTestDisplay(t)
	sourceBounds := display.vinyl.source.Bounds()
	if sourceBounds.Dx() != sourceBounds.Dy() || display.vinyl.source.NRGBAAt(sourceBounds.Min.X, sourceBounds.Min.Y).A != 0 {
		t.Fatalf("embedded vinyl should be a square transparent PNG: %v", sourceBounds)
	}
	for _, control := range Controls(s) {
		if _, ok := control.Event.(app.VolumeChanged); ok {
			t.Fatalf("Now Playing exposed hidden volume control: %+v", control)
		}
	}
}

func TestTitleMarqueeMovesRightPausesThenReturns(t *testing.T) {
	start := time.Unix(100, 0)
	marquee := titleMarquee{}
	const viewport, textWidth = 100, 200
	overflow := float64(textWidth - viewport)
	scrollDuration := time.Duration(overflow / 24 * float64(time.Second))
	const leftPause = 3 * time.Second
	const rightPause = 3 * time.Second

	if got := marquee.offset("track", "long title", viewport, textWidth, start); got != 0 {
		t.Fatalf("marquee start = %v, want left-aligned 0", got)
	}
	if !marquee.animating() {
		t.Fatal("overflowing title did not request animation frames")
	}
	if got := marquee.offset("track", "long title", viewport, textWidth, start.Add(leftPause)); got != 0 {
		t.Fatalf("title moved before the initial pause ended: %v", got)
	}
	if got := marquee.offset("track", "long title", viewport, textWidth,
		start.Add(leftPause+scrollDuration)); got != -100 {
		t.Fatalf("right endpoint = %v, want -100", got)
	}
	if got := marquee.offset("track", "long title", viewport, textWidth,
		start.Add(leftPause+scrollDuration+rightPause/2)); got != -100 {
		t.Fatalf("marquee did not pause at the right endpoint: %v", got)
	}
	if got := marquee.offset("track", "long title", viewport, textWidth,
		start.Add(leftPause+scrollDuration+rightPause+scrollDuration/2)); got < -50.1 || got > -49.9 {
		t.Fatalf("returning marquee position = %v, want about -50", got)
	}
	if got := marquee.offset("track", "long title", viewport, textWidth,
		start.Add(leftPause+2*scrollDuration+rightPause)); got != 0 {
		t.Fatalf("marquee did not loop smoothly: %v", got)
	}
	if got := marquee.offset("track", "short", viewport, 50, start.Add(10*time.Second)); got != 0 ||
		marquee.animating() {
		t.Fatalf("short title kept marquee active: offset=%v active=%t", got, marquee.animating())
	}
}

func TestLongTrackTitleAndArtistScrollWithinMetadata(t *testing.T) {
	display := newTestDisplay(t)
	state := modernTestState()
	state.Player.Status = app.StatusPaused
	state.Player.Track.Title = "Break on through to the other side and keep going"
	state.Player.Track.Artist = "A very long artist name that cannot fit in one line"
	metadata := layoutFor(state).metadata
	withoutText := state
	withoutText.Player.Track.Title = " "
	withoutText.Player.Track.Artist = " "
	baseline := display.Render(withoutText)

	rendered := display.Render(state)
	if !display.titleMarquee.animating() || !display.artistMarquee.animating() {
		t.Fatal("long title and artist did not both start scrolling")
	}
	changed := image.Rectangle{}
	for y := 0; y < ScreenHeight; y++ {
		for x := 0; x < ScreenWidth; x++ {
			if baseline.RGBAAt(x, y) != rendered.RGBAAt(x, y) {
				changed = changed.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	if changed.Empty() || !changed.In(metadata) {
		t.Fatalf("overflowing metadata escaped its clip bounds %v: changed bounds %v", metadata, changed)
	}
}

func TestNowPlayingUsesPlaybackControlsAndFlipsNextIcon(t *testing.T) {
	display := newTestDisplay(t)
	display.scaleX, display.scaleY = 1, 1
	bounds := image.Rect(0, 0, 40, 40)
	previous := image.NewRGBA(bounds)
	next := image.NewRGBA(bounds)
	display.drawSkipIcon(previous, bounds, false)
	display.drawSkipIcon(next, bounds, true)
	centerX := func(img *image.RGBA) float64 {
		var alphaSum uint64
		var weightedX float64
		for y := 0; y < bounds.Dy(); y++ {
			for x := 0; x < bounds.Dx(); x++ {
				alpha := uint64(img.RGBAAt(x, y).A)
				alphaSum += alpha
				weightedX += float64(x) * float64(alpha)
			}
		}
		return weightedX / float64(alphaSum)
	}
	midpoint := float64(bounds.Dx()-1) / 2
	if previousCenter, nextCenter := centerX(previous), centerX(next); previousCenter <= midpoint || nextCenter >= midpoint {
		t.Fatalf("skip icon centers = %.1f / %.1f, want previous right of and next left of midpoint %.1f",
			previousCenter, nextCenter, midpoint)
	}

	playingState := modernTestState()
	playingState.Player.Status = app.StatusPlaying
	playing := display.Render(playingState)
	pausedState := playingState
	pausedState.Player.Status = app.StatusPaused
	paused := display.Render(pausedState)
	if imagesEqualInRect(playing, paused, layoutFor(playingState).playPause) {
		t.Fatal("play and pause states rendered the same playback button")
	}
}

func TestSkipIconHasGapBetweenTriangleAndBar(t *testing.T) {
	display := newTestDisplay(t)
	display.scaleX, display.scaleY = 1, 1
	bounds := image.Rect(0, 0, 100, 100)
	img := image.NewRGBA(bounds)
	display.drawSkipIcon(img, bounds, false)
	if got := img.RGBAAt(58, 50); got.A == 0 {
		t.Fatal("skip triangle is missing")
	}
	if got := img.RGBAAt(60, 50); got.A != 0 {
		t.Fatalf("gap between triangle and bar is filled: %v", got)
	}
	if got := img.RGBAAt(67, 50); got.A == 0 {
		t.Fatal("skip bar is missing")
	}
}

func TestGoPauseIconHasTwoRoundedBars(t *testing.T) {
	display := newTestDisplay(t)
	display.scaleX, display.scaleY = 1, 1
	bounds := image.Rect(0, 0, 40, 40)
	img := image.NewRGBA(bounds)
	display.drawPauseIcon(img, bounds)
	for _, point := range []image.Point{image.Pt(14, 20), image.Pt(25, 20)} {
		if got := img.RGBAAt(point.X, point.Y); got.A == 0 {
			t.Errorf("pause bar is missing at %v", point)
		}
	}
	if got := img.RGBAAt(20, 20); got.A != 0 {
		t.Errorf("pause icon gap is filled: %v", got)
	}
	if got := img.RGBAAt(8, 8); got.A != 0 {
		t.Errorf("pause icon has a square corner: %v", got)
	}
}

func TestGoPlayIconIsRoundedAndPointsRight(t *testing.T) {
	display := newTestDisplay(t)
	display.scaleX, display.scaleY = 1, 1
	bounds := image.Rect(0, 0, 40, 40)
	img := image.NewRGBA(bounds)
	display.drawPlayIcon(img, bounds)
	if got := img.RGBAAt(28, 20); got.A == 0 {
		t.Fatal("play icon has no filled right-pointing tip")
	}
	if got := img.RGBAAt(8, 8); got.A != 0 {
		t.Fatalf("play icon has a square corner at %v", got)
	}
}

func TestBackHeaderRendersChevronAndFadesHoverBackground(t *testing.T) {
	display := newTestDisplay(t)
	display.scaleX, display.scaleY = 1, 1
	bounds := image.Rect(0, 0, 40, 40)
	start := time.Unix(100, 0)
	render := func(now time.Time) *image.RGBA {
		img := image.NewRGBA(bounds)
		display.renderBackHeader(img, bounds, now)
		return img
	}
	idle := render(start)
	for _, visual := range []theme.Theme{theme.Default(), theme.Cassette()} {
		display.palette = &visual.Colors
		if got, want := render(start).RGBAAt(19, 17), parseThemeColor(visual.Colors.Text); got != want {
			t.Errorf("%s chevron stroke color = %v, want %v", visual.Name, got, want)
		}
	}
	ink := image.Rectangle{}
	for y := 0; y < bounds.Dy(); y++ {
		for x := 0; x < bounds.Dx(); x++ {
			if idle.RGBAAt(x, y).A != 0 {
				ink = ink.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	if ink.Dy() < 14 || ink.Dy() > 16 || ink.Dx() > 9 || idle.RGBAAt(23, 20).A != 0 {
		t.Errorf("unexpected chevron geometry: %v", ink)
	}

	finish := start.Add(backHoverDuration)
	*display.backHover = backHoverAnimation{hovered: true, start: start}
	if got := render(start.Add(backHoverDuration/2)).RGBAAt(8, 20).A; got != backHoverAlpha/2 ||
		display.NextFrameDeadline().IsZero() {
		t.Fatalf("hover fade did not pass through half opacity: %d", got)
	}
	if got := render(finish).RGBAAt(8, 20).A; got != backHoverAlpha || !display.NextFrameDeadline().IsZero() {
		t.Fatalf("hover fade did not settle: %d", got)
	}
	*display.backHover = backHoverAnimation{from: 1, start: finish}
	if got := render(finish.Add(backHoverDuration/2)).RGBAAt(8, 20).A; got != backHoverAlpha/2 {
		t.Fatalf("hover exit did not fade out: %d", got)
	}
	if got := render(finish.Add(backHoverDuration)).RGBAAt(8, 20).A; got != 0 || !display.NextFrameDeadline().IsZero() {
		t.Fatalf("hover background did not disappear: %d", got)
	}
}

func TestNowPlayingTransportButtonsHaveNoCircleBackground(t *testing.T) {
	display := newTestDisplay(t)
	state := modernTestState()
	img := display.Render(state)
	layout := layoutFor(state)
	for _, control := range []struct {
		bounds image.Rectangle
		fill   string
	}{
		{layout.previous, activeTheme(state).Colors.Panel},
		{layout.playPause, activeTheme(state).Colors.Accent},
		{layout.next, activeTheme(state).Colors.Panel},
	} {
		bounds := control.bounds
		point := image.Pt((bounds.Min.X+bounds.Max.X)/2, bounds.Min.Y+1)
		if got, fill := img.RGBAAt(point.X, point.Y), parseThemeColor(control.fill); got == fill {
			t.Errorf("transport button at %v still has its circle background at %v: %v",
				bounds, point, got)
		}
	}
}

func TestNowPlayingBackgroundGlowsAroundVinylAndDarkensAtEdges(t *testing.T) {
	s := modernTestState()
	display := newTestDisplay(t)
	img := display.Render(s)
	layout := layoutFor(s)
	nearVinyl := img.RGBAAt(layout.artwork.Max.X+3, (layout.artwork.Min.Y+layout.artwork.Max.Y)/2)
	edge := img.RGBAAt(0, ScreenHeight-1)
	if nearVinyl.R+nearVinyl.G+nearVinyl.B <= edge.R+edge.G+edge.B {
		t.Fatalf("background is not brighter beside the vinyl: near=%v edge=%v", nearVinyl, edge)
	}
	if nearVinyl.R+nearVinyl.G+nearVinyl.B < edge.R+edge.G+edge.B+45 {
		t.Fatalf("center glow is too faint: near=%v edge=%v", nearVinyl, edge)
	}
	if edge != parseThemeColor(activeTheme(s).Colors.Background) {
		t.Fatalf("outer edge = %v, want theme background %v", edge, activeTheme(s).Colors.Background)
	}
}

func TestModernProgressSeekUsesFullTouchRegionAndStableTrackID(t *testing.T) {
	for _, status := range []app.PlaybackStatus{app.StatusPlaying, app.StatusPaused} {
		for _, size := range []image.Point{image.Pt(240, 320), image.Pt(240, 480), image.Pt(569, 480)} {
			s := modernTestState()
			s.Player.Status = status
			layout := layoutForSize(s, size.Y)
			if !layout.modern {
				t.Fatalf("modern layout contains legacy seek controls: %+v", layout)
			}
			if layout.progress.Dy() != 3 || layout.progressHit.Dy() < 24 || layout.progressHit.Dx() != layout.progress.Dx() ||
				!layout.progress.In(layout.progressHit) {
				t.Fatalf("seek touch area does not surround thin rail: %v / %v", layout.progressHit, layout.progress)
			}
			offset := image.Pt((size.X-ScreenWidth)/2, 0)
			wanted := layout.progressHit.Add(offset)
			controls := ControlsForSize(s, size)
			if !themeUIHasControl(controls, app.SeekTo{TrackID: s.Player.Track.ID}, wanted) {
				t.Errorf("seek control not wired for status %d, size %v to %v", status, size, wanted)
			}
			for _, control := range controls {
				if _, ok := control.Event.(app.SeekBy); ok {
					t.Fatalf("legacy +/-5s action exposed in modern mode: %+v", control)
				}
				if !control.Bounds.In(image.Rectangle{Max: size}) {
					t.Errorf("hit area outside screen: %v on %v", control.Bounds, size)
				}
			}
			for _, button := range []image.Rectangle{layout.back, layout.previous, layout.playPause, layout.next} {
				if button.Overlaps(layout.progressHit) {
					t.Errorf("progress touch region overlaps a control: %v / %v", layout.progressHit, button)
				}
			}
		}
	}
	for _, tc := range []struct {
		name   string
		modify func(*app.AppState)
	}{
		{"no track", func(s *app.AppState) { s.Player.HasTrack = false }},
		{"zero duration", func(s *app.AppState) { s.Player.Track.Duration = 0 }},
		{"starting", func(s *app.AppState) { s.Player.Status = app.StatusStarting }},
		{"stopped", func(s *app.AppState) { s.Player.Status = app.StatusStopped }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := modernTestState()
			tc.modify(&s)
			for _, c := range Controls(s) {
				if _, ok := c.Event.(app.SeekTo); ok {
					t.Fatal("inactive playback exposed active scrub region")
				}
			}
		})
	}
}

func TestModernNowPlayingOrderedBlocksAndControlsDisjoint(t *testing.T) {
	for _, artwork := range []string{"cover", "vinyl", "none"} {
		for _, size := range []image.Point{image.Pt(240, 320), image.Pt(240, 427), image.Pt(240, 480), image.Pt(569, 480)} {
			for _, withError := range []bool{false, true} {
				for _, native := range []bool{false, true} {
					s := modernTestState()
					custom := theme.Default()
					custom.NowPlaying.Artwork = artwork
					custom.NowPlaying.ArtworkSize = 184
					custom.NowPlaying.Order = []string{"transport", "metadata", "seek", "progress", "status", "artwork"}
					custom.NowPlaying.ShowModes = true
					s.Themes = []theme.Entry{{ID: "custom", Theme: custom}}
					s.Settings.ThemeID = "custom"
					if withError {
						s.Player.OutputError = "audio device unavailable"
					}
					display := newTestDisplay(t)
					if native {
						display.UseNativePanel()
					}
					layout := layoutForSize(s, size.Y)
					if !layout.modern {
						t.Fatal("theme did not activate modern layout")
					}
					row := []image.Rectangle{layout.repeatButton, layout.previous, layout.playPause, layout.next, layout.shuffleButton}
					for i, button := range row {
						center := button.Min.Add(button.Max).Div(2)
						want := image.Pt((2*i+1)*ScreenWidth/10, (layout.transportTop+layout.transportBottom)/2)
						if center != want {
							t.Errorf("transport button %d centered at %v, want %v", i, center, want)
						}
					}
					// Seek is an old JSON block, not a row; transport was ordered first.
					if layout.playPause.Min.Y >= layout.metadata.Min.Y {
						t.Errorf("modern theme block order not applied: %v %v", layout.playPause, layout.metadata)
					}
					regions := []image.Rectangle{
						layout.back, layout.repeatButton, layout.previous, layout.playPause,
						layout.next, layout.shuffleButton, layout.metadata, layout.progressHit,
					}
					if !layout.artwork.Empty() {
						regions = append(regions, layout.artwork)
					}
					if withError {
						regions = append(regions, image.Rect(margin, layout.errorTop, contentRight, layout.errorBottom))
					}
					for i, a := range regions {
						if !a.In(image.Rect(0, 0, 240, size.Y)) || a.Empty() {
							t.Errorf("invalid modern block %v at %v", a, size)
						}
						for _, b := range regions[:i] {
							if a.Overlaps(b) {
								t.Errorf("modern blocks overlap %v and %v (art=%s, error=%v, native=%v)", a, b, artwork, withError, native)
							}
						}
					}
					controls := display.ControlsForSize(s, size)
					for i, a := range controls {
						for _, b := range controls[:i] {
							if a.Bounds.Overlaps(b.Bounds) {
								t.Errorf("modern controls overlap: %T %v and %T %v", a.Event, a.Bounds, b.Event, b.Bounds)
							}
						}
					}
					if !themeUIHasControl(controls, app.PlayPausePressed{}, layout.playPause.Add(image.Pt((size.X-240)/2, 0))) {
						t.Errorf("play control no longer follows modern layout at %v", size)
					}
					img := display.RenderSize(s, size)
					if img.Bounds().Size() != size {
						t.Fatalf("wrong rendered dimensions: %v", img.Bounds())
					}
				}
			}
		}
	}
}

func TestModernNativePanelCompatibilityLeavesSameLayout(t *testing.T) {
	s := modernTestState()
	for _, h := range []int{320, 480} {
		layout := layoutForSize(s, h)
		d := newTestDisplay(t)
		compat := newTestDisplay(t)
		compat.UseNativePanel()
		if layout.back.Min.Y != 0 {
			t.Fatalf("modern content did not reclaim former 18px top bar at %d: %v", h, layout.back)
		}
		normal := d.RenderSize(s, image.Pt(240, h))
		withCompat := compat.RenderSize(s, image.Pt(240, h))
		if !imagesEqualInRect(normal, withCompat, normal.Bounds()) {
			t.Fatalf("UseNativePanel changed player appearance at %d", h)
		}
		if !reflect.DeepEqual(d.ControlsForSize(s, image.Pt(240, h)), compat.ControlsForSize(s, image.Pt(240, h))) {
			t.Fatalf("UseNativePanel changed control regions at %d", h)
		}
	}
}

func TestModernBigCoverAnd2xRasterAreRealSquareArtwork(t *testing.T) {
	s := modernTestState()
	custom := theme.Default()
	custom.NowPlaying.Artwork = "cover"
	custom.NowPlaying.ArtworkSize = 184
	custom.NowPlaying.ArtworkAlign = "center"
	custom.Colors.Background = "#122031"
	s.Themes = []theme.Entry{{ID: "cover", Theme: custom}}
	s.Settings.ThemeID = "cover"
	// Non-square real source makes a center-crop test meaningful.
	cover := image.NewRGBA(image.Rect(0, 0, 80, 40))
	for y := 0; y < 40; y++ {
		for x := 0; x < 80; x++ {
			paint := color.RGBA{R: 220, G: 45, B: 80, A: 255}
			if x < 20 {
				paint = color.RGBA{R: 14, G: 165, B: 80, A: 255}
			}
			if x >= 60 {
				paint = color.RGBA{R: 180, G: 65, B: 205, A: 255}
			}
			cover.SetRGBA(x, y, paint)
		}
	}
	s.Artwork = cover
	d := newTestDisplay(t)
	for _, size := range []image.Point{image.Pt(240, 320), image.Pt(240, 480)} {
		l := layoutForSize(s, size.Y)
		if l.artwork.Empty() || l.artwork.Dx() != l.artwork.Dy() || l.artwork.Dy() > 208 {
			t.Fatalf("not a bounded square album cover at %v: %v", size, l.artwork)
		}
		if size.Y == 480 && l.artwork.Dy() < 180 {
			t.Fatalf("tall viewport did not use prominent album cover: %v", l.artwork)
		}
		img := d.RenderSize(s, size)
		center := image.Pt((l.artwork.Min.X+l.artwork.Max.X)/2, (l.artwork.Min.Y+l.artwork.Max.Y)/2)
		if got := img.RGBAAt(center.X, center.Y); got != (color.RGBA{R: 220, G: 45, B: 80, A: 255}) {
			t.Errorf("cover center not the source artwork pixel at %v: got %v", center, got)
		}
		if got := img.RGBAAt(l.artwork.Min.X, l.artwork.Min.Y); got != parseThemeColor(custom.Colors.Background) {
			t.Errorf("rounded artwork corner not clipped at %v: %v", l.artwork.Min, got)
		}
	}
	logical := image.Pt(240, 480)
	img := d.RenderPixels(s, logical, image.Pt(480, 960))
	if img.Bounds().Size() != image.Pt(480, 960) {
		t.Fatalf("2x raster size %v", img.Bounds())
	}
	l := layoutForSize(s, 480)
	center := image.Pt((l.artwork.Min.X + l.artwork.Max.X), (l.artwork.Min.Y + l.artwork.Max.Y))
	if img.RGBAAt(center.X, center.Y) != (color.RGBA{R: 220, G: 45, B: 80, A: 255}) {
		t.Errorf("2x rendering did not preserve original cover")
	}
}

func TestModernNoSelectedThemeUsesDefaultAndOldJSONOrder(t *testing.T) {
	defaultState := modernTestState()
	chosen := modernTestState()
	chosen.Themes = []theme.Entry{{ID: "old-json", Theme: theme.Default()}}
	chosen.Settings.ThemeID = "old-json"
	unconfigured := modernTestState()
	unconfigured.ThemesEnabled = false
	for _, state := range []app.AppState{defaultState, chosen, unconfigured} {
		layout := layoutFor(state)
		if !layout.modern || layout.progressHit.Empty() {
			t.Fatalf("Now Playing should use modern layout in every state: %+v", layout)
		}
		for _, control := range Controls(state) {
			if _, old := control.Event.(app.SeekBy); old {
				t.Fatalf("legacy +/-5s controls appeared: %+v", control)
			}
		}
		want := layoutFor(defaultState)
		for _, part := range []struct {
			name      string
			got, want image.Rectangle
		}{
			{"artwork", layout.artwork, want.artwork},
			{"metadata", layout.metadata, want.metadata},
			{"progress", layout.progressHit, want.progressHit},
			{"back", layout.back, want.back},
			{"play-pause", layout.playPause, want.playPause},
		} {
			if part.got != part.want {
				t.Errorf("default/old-theme geometry differs for %s: %v vs %v", part.name, part.got, part.want)
			}
		}
	}
}
