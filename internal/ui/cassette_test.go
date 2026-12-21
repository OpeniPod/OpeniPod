package ui

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/theme"
)

func TestCassetteKeepsSharedControlsAndHasDistinctBackground(t *testing.T) {
	d := newTestDisplay(t)
	for _, size := range []image.Point{image.Pt(240, 320), image.Pt(240, 480), image.Pt(569, 480)} {
		vinyl := themeUITestState(theme.Default(), app.ScreenNowPlaying)
		cassette := themeUITestState(theme.Cassette(), app.ScreenNowPlaying)
		if !reflect.DeepEqual(layoutForSize(vinyl, size.Y), layoutForSize(cassette, size.Y)) ||
			!reflect.DeepEqual(ControlsForSize(vinyl, size), ControlsForSize(cassette, size)) {
			t.Fatal("cassette changed the layout or control hit regions")
		}
		a, b := d.RenderSize(vinyl, size), d.RenderSize(cassette, size)
		art := layoutForSize(cassette, size.Y).artwork.Add(image.Pt((size.X-ScreenWidth)/2, 0))
		if imagesEqualInRect(a, b, art) {
			t.Fatal("cassette artwork missing")
		}
		if a.RGBAAt(0, 40) == b.RGBAAt(0, 40) {
			t.Fatal("cassette background has no distinct palette")
		}
	}
}

func TestPhotographicCassetteLoadingRotationAndPause(t *testing.T) {
	d := newTestDisplay(t)
	s := themeUITestState(theme.Cassette(), app.ScreenNowPlaying)
	for _, size := range []image.Point{image.Pt(240, 320), image.Pt(240, 480)} {
		s.Player.Position = 0
		d.cassette.motion = cassetteMotion{}
		a := d.RenderSize(s, size)
		d.cassette.motion.started = d.cassette.motion.started.Add(-cassetteInsertDuration)
		s.Player.Position = time.Second
		b := d.RenderSize(s, size)
		art := layoutForSize(s, size.Y).artwork
		if imagesEqualInRect(a, b, art) {
			t.Fatal("cassette loading animation missing")
		}
		frameTop := image.Rect(art.Min.X, art.Min.Y+art.Dy()/6, art.Max.X, art.Min.Y+art.Dy()/4)
		if !imagesEqualInRect(a, b, frameTop) {
			t.Fatal("player frame moved during cassette insertion")
		}
		s.Player.Position = 1250 * time.Millisecond
		c := d.RenderSize(s, size)
		if imagesEqualInRect(b, c, art) {
			t.Fatal("photographic cassette hubs did not rotate")
		}
		s.Player.Status = app.StatusPaused
		paused := d.RenderSize(s, size)
		reels := image.Rect(art.Min.X, art.Min.Y+art.Dy()/3, art.Max.X, art.Min.Y+art.Dy()*2/3)
		if !imagesEqualInRect(paused, d.RenderSize(s, size), reels) {
			t.Fatal("cassette reels continued to move after pause")
		}
		s.Player.Status = app.StatusPlaying
	}
	static := theme.Cassette()
	static.NowPlaying.Animate = false
	s = themeUITestState(static, app.ScreenNowPlaying)
	s.Player.Position = 0
	before := d.Render(s)
	s.Player.Position = 1250 * time.Millisecond
	if !imagesEqualInRect(before, d.Render(s), layoutFor(s).artwork) {
		t.Fatal("animation disable ignored")
	}
}

func TestTrackChangeExposesCassetteMechanism(t *testing.T) {
	d := newTestDisplay(t)
	s := themeUITestState(theme.Cassette(), app.ScreenNowPlaying)
	s.Player.Status = app.StatusPaused
	before := d.Render(s)
	s.Player.Track.ID = "replacement"
	s.Player.Status, s.Player.Position = app.StatusStarting, 0
	d.Render(s)
	d.cassette.motion.started = time.Now().Add(-cassetteEjectDuration - 70*time.Millisecond)
	empty := d.Render(s)
	art := layoutFor(s).artwork
	inside := image.Rect(art.Min.X, art.Min.Y+art.Dy()/3, art.Max.X, art.Min.Y+art.Dy()*2/3)
	if imagesEqualInRect(before, empty, inside) {
		t.Fatal("track change did not expose the empty cassette mechanism")
	}
}

func TestCassetteBayRegistersBothSpindlesWithTapeHoles(t *testing.T) {
	photo := image.NewRGBA(image.Rect(0, 0, 1536, 1024))
	draw.Draw(photo, photo.Bounds(), image.White, image.Point{}, draw.Src)
	for _, x := range []int{660, 1125} {
		draw.Draw(photo, image.Rect(x-8, 552, x+8, 568), image.Black, image.Point{}, draw.Src)
	}
	for _, size := range []image.Point{image.Pt(95, 43), image.Pt(187, 85), image.Pt(410, 186)} {
		const tapeWidth = 1577
		bay := prepareCassetteBay(photo, size, tapeWidth)
		scale := cassetteTapeScale(size.X, tapeWidth)
		left := (float64(size.X) - tapeWidth*scale) / 2
		for _, reel := range []float64{cassetteLeftReel, cassetteRightReel} {
			x := int(math.Round(left + reel*scale))
			y := (size.Y + 1) / 2
			if got := bay.RGBAAt(x, y); got != (color.RGBA{A: 255}) {
				t.Errorf("size %v: spindle missed tape hole at (%d,%d): %v", size, x, y, got)
			}
		}
	}
}

func TestCassettePhysicalButtonsRemainStationary(t *testing.T) {
	d := newTestDisplay(t)
	s := themeUITestState(theme.Cassette(), app.ScreenNowPlaying)
	s.Player.Status = app.StatusPaused
	before := d.Render(s)
	art := layoutFor(s).artwork
	buttonArea := image.Rect(art.Min.X, art.Min.Y, art.Max.X, art.Min.Y+art.Dy()/7)

	checkButtons := func(action string) {
		t.Helper()
		if !imagesEqualInRect(before, d.Render(s), buttonArea) {
			t.Errorf("physical buttons moved during %s", action)
		}
	}

	s.Player.Track.ID = "replacement"
	s.Player.Status, s.Player.Position = app.StatusStarting, 0
	checkButtons("track change")
	// Settle the cassette so only playback and input feedback are active.
	d.cassette.motion.started = time.Now().Add(-cassetteInsertDuration)
	s.Player.Status = app.StatusPlaying
	d.cassette.motion.update(s.Player, true, time.Now().Add(-100*time.Millisecond))
	checkButtons("playback start")
	s.Player.Status = app.StatusPaused
	d.cassette.motion.update(s.Player, true, time.Now().Add(-100*time.Millisecond))
	checkButtons("pause")

	for _, event := range []app.Event{app.PreviousPressed{}, app.NextPressed{}, app.PlayPausePressed{}} {
		*d.transport = transportFeedback{button: event, until: time.Now().Add(transportPulseDuration / 2)}
		checkButtons("transport input")
		if d.cassette.motion.animating {
			t.Errorf("%T triggered deck animation while paused", event)
		}
	}
}
