package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"strings"
	"testing"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/theme"
)

func TestRedrawAnimationRestoresArtworkAndPreservesControls(t *testing.T) {
	d := newTestDisplay(t)
	for _, visual := range []theme.Theme{theme.Default(), theme.Cassette()} {
		// Freeze motion to allow an exact comparison with a complete frame.
		visual.NowPlaying.Animate = false
		for _, screen := range []app.Screen{app.ScreenNowPlaying, app.ScreenHome} {
			state := themeUITestState(visual, screen)
			state.Player.Track.Title = "Song"
			state.Player.Status = app.StatusPaused
			state.TonearmTarget = app.TonearmOnRecord
			for _, pixels := range []image.Point{image.Pt(240, 320), image.Pt(517, 873)} {
				canvas := image.Pt(240, pixels.Y*240/pixels.X)
				frame := d.RenderPixels(state, canvas, pixels)
				want := bytes.Clone(frame.Pix)
				dirty := d.RedrawAnimation(frame, state, canvas)
				if dirty.Empty() || dirty == frame.Bounds() {
					t.Fatalf("%s screen %v: expected partial redraw, got %v", visual.NowPlaying.Artwork, screen, dirty)
				}
				draw.Draw(frame, dirty, image.White, image.Point{}, draw.Src)
				if d.RedrawAnimation(frame, state, canvas) != dirty || !bytes.Equal(frame.Pix, want) {
					t.Fatalf("%s screen %v at %v: animation left stale pixels", visual.NowPlaying.Artwork, screen, pixels)
				}
			}
		}
	}
}

func TestHomeStopsOldRotationAfterChangingTheme(t *testing.T) {
	d := newTestDisplay(t)
	canvas := image.Pt(240, 400)
	for _, artwork := range []string{"cover", "none", "cassette"} {
		state := themeUITestState(theme.Default(), app.ScreenHome)
		d.RenderSize(state, canvas)
		if !d.vinylMotion.animating() {
			t.Fatal("expected a spinning record")
		}
		state.Themes[0].Theme.NowPlaying.Artwork = artwork
		state.Themes[0].Theme.NowPlaying.Animate = false
		d.RenderSize(state, canvas)
		if d.vinylMotion.animating() {
			t.Fatalf("switching to %s left record animation running", artwork)
		}
	}
}

func TestAnimationFallsBackWhenOtherContentChanges(t *testing.T) {
	d := newTestDisplay(t)
	s := themeUITestState(theme.Default(), app.ScreenNowPlaying)
	canvas := image.Pt(240, 400)
	for _, change := range []func(){
		func() { s.Player.Track.Title = strings.Repeat("Long ", 10) },
		func() { s.Player.Track.Title = "Short"; d.PulseTransport(app.NextPressed{}) },
		func() { *d.transport = transportFeedback{}; s.TrackOptions = app.TrackOptionsMenu },
		func() {
			s.TrackOptions = app.TrackOptionsClosed
			s.Themes[0].Theme.NowPlaying.Positions = []theme.Position{{ID: "play_pause", X: 5000, Y: 2000}}
		},
	} {
		change()
		frame := d.RenderSize(s, canvas)
		if r := d.RedrawAnimation(frame, s, canvas); r != frame.Bounds() {
			t.Fatalf("animated text, overlay or custom layout received partial redraw %v", r)
		}
	}
}

func TestArtworkCompositionClipsNonzeroOrigins(t *testing.T) {
	layer := image.NewRGBA(image.Rect(31, -15, 409, 461))
	for y := layer.Rect.Min.Y; y < layer.Rect.Max.Y; y++ {
		for x := layer.Rect.Min.X; x < layer.Rect.Max.X; x++ {
			if x%3 != 0 {
				layer.Set(x, y, color.NRGBA{R: 220, G: 75, B: 40, A: uint8(x + y)})
			}
		}
	}
	full := image.NewRGBA(image.Rect(-50, 0, 372, 431))
	initial := color.RGBA{R: 81, G: 42, B: 175, A: 255}
	draw.Draw(full, full.Bounds(), image.NewUniform(initial), image.Point{}, draw.Src)
	clip := image.Rect(-129, 31, 348, 450).Intersect(full.Bounds())
	overArtwork(full.SubImage(clip).(*image.RGBA), layer, image.Pt(-24, 17))
	for y := full.Rect.Min.Y; y < full.Rect.Max.Y; y++ {
		for x := full.Rect.Min.X; x < full.Rect.Max.X; x++ {
			want := initial
			if image.Pt(x, y).In(clip) {
				p := layer.RGBAAt(x+55, y-32)
				over := func(src, dst uint8) uint8 { return src + uint8((int(dst)*(255-int(p.A))+127)/255) }
				want = color.RGBA{R: over(p.R, initial.R), G: over(p.G, initial.G), B: over(p.B, initial.B), A: 255}
			}
			if got := full.RGBAAt(x, y); got != want {
				t.Fatalf("art at %d,%d = %v, want %v", x, y, got, want)
			}
		}
	}
}
