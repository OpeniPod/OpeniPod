package ui

import (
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

func modernTestState() app.AppState {
	s := themeUITestState(theme.Default(), app.ScreenNowPlaying)
	s.Settings.ThemeID = ""
	s.Themes = nil
	s.Player.Track = music.Track{ID: "actual-track-id", Title: "Midnight Ride", Artist: "OpeniPod Test", Duration: 3 * time.Minute}
	s.Player.Position = 45 * time.Second
	return s
}

func TestModernProgressSeekUsesFullTouchRegionAndStableTrackID(t *testing.T) {
	for _, status := range []app.PlaybackStatus{app.StatusPlaying, app.StatusPaused} {
		for _, size := range []image.Point{image.Pt(240, 320), image.Pt(240, 480), image.Pt(569, 480)} {
			s := modernTestState()
			s.Player.Status = status
			layout := layoutForSize(s, size.Y)
			if !layout.modern || !layout.seekBackward.Empty() || !layout.seekForward.Empty() {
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
			for _, button := range []image.Rectangle{layout.back, layout.previous, layout.playPause, layout.next, layout.volumeDown, layout.volumeUp} {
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
					layout := layoutForSizeWithPanel(s, size.Y, native)
					if !layout.modern {
						t.Fatal("theme did not activate modern layout")
					}
					// Seek is an old JSON block, not a row; transport was ordered first.
					if !layout.seekBackward.Empty() || !layout.seekForward.Empty() || layout.playPause.Min.Y >= layout.metadata.Min.Y {
						t.Errorf("legacy seek or ignored order: %v %v %v", layout.seekBackward, layout.playPause, layout.metadata)
					}
					regions := []image.Rectangle{layout.back, layout.previous, layout.playPause, layout.next, layout.volumeDown, layout.volumeUp, layout.metadata, layout.playbackInfo, layout.progressHit}
					if !layout.playbackModes.Empty() {
						regions = append(regions, layout.playbackModes)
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

func TestModernNativePanelReclaimsTopSpaceWithoutChangingDefaultShade(t *testing.T) {
	s := modernTestState()
	for _, h := range []int{320, 480} {
		legacy := layoutForSize(s, h)
		d := newTestDisplay(t)
		d.UseNativePanel()
		native := layoutForSizeWithPanel(s, h, true)
		if native.back.Min.Y != legacy.back.Min.Y-statusBarHeight {
			t.Fatalf("native Phosh headroom not reclaimed at %d: normal %v native %v", h, legacy.back, native.back)
		}
		if native.artwork.Empty() || (legacy.artwork.Dy() != 0 && native.artwork.Dy() < legacy.artwork.Dy()) {
			t.Errorf("native artwork unexpectedly smaller at %d: default %v, native %v", h, legacy.artwork, native.artwork)
		}
		ctrl := d.ControlsForSize(s, image.Pt(240, h))
		for _, c := range ctrl {
			switch c.Event.(type) {
			case app.OpenStatusShade, app.CloseStatusShade, app.SetBrightness:
				t.Errorf("native Phosh mode exposes app-owned shade control: %T", c.Event)
			}
		}
		img := d.RenderSize(s, image.Pt(240, h))
		if img.RGBAAt(0, 0) != parseThemeColor(theme.Default().Colors.Background) {
			t.Errorf("native Phosh panel left an app-owned status strip at top")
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
	explicit := modernTestState()
	explicit.Themes = []theme.Entry{{ID: "old-json", Theme: theme.Default()}}
	explicit.Settings.ThemeID = "old-json"
	if got, want := layoutFor(defaultState), layoutFor(explicit); !reflect.DeepEqual(got, want) {
		t.Fatalf("selected old-format default should have same modern geometry as builtin: got %+v want %+v", got, want)
	}
	for _, s := range []app.AppState{defaultState, explicit} {
		l := layoutFor(s)
		if !l.modern || !l.seekBackward.Empty() || !l.seekForward.Empty() {
			t.Fatalf("old seek block was not ignored in modern mode: %+v", l)
		}
		for _, c := range Controls(s) {
			if _, ok := c.Event.(app.SeekBy); ok {
				t.Fatalf("old JSON exposed legacy seek control")
			}
		}
	}
	legacy := defaultState
	legacy.ThemesEnabled = false
	if l := layoutFor(legacy); l.modern {
		t.Fatal("test-only legacy app configuration no longer supports old geometry")
	}
	if controls := Controls(legacy); !slices.ContainsFunc(controls, func(c Control) bool { _, ok := c.Event.(app.SeekBy); return ok }) {
		t.Fatal("legacy fixture lost historical seek controls")
	}
}
