package ui

import (
	"image"
	"testing"

	"github.com/OpeniPod/OpeniPod/internal/app"
)

func TestModeIconsDistinguishRepeatOneAndPlaybackState(t *testing.T) {
	d := newTestDisplay(t)
	s := modernTestState()
	l := layoutForSize(s, 480)
	playing := d.RenderSize(s, image.Pt(240, 480))
	s.Player.Status = app.StatusPaused
	paused := d.RenderSize(s, image.Pt(240, 480))
	if !imagesEqualInRect(playing, paused, l.repeatButton) ||
		!imagesEqualInRect(playing, paused, l.shuffleButton) {
		t.Fatal("repeat or shuffle icon duplicated playback status")
	}
	s.Settings.Repeat = app.RepeatAll
	all := d.RenderSize(s, image.Pt(240, 480))
	s.Settings.Repeat = app.RepeatOne
	one := d.RenderSize(s, image.Pt(240, 480))
	if imagesEqualInRect(all, one, l.repeatButton) {
		t.Fatal("repeat one has no distinct numeral")
	}
	if imagesEqualInRect(paused, all, l.repeatButton) {
		t.Fatal("enabled repeat is not highlighted")
	}
}

func TestActiveModeIconsLeaveBottomMarginClear(t *testing.T) {
	display := newTestDisplay(t)
	display.scaleX, display.scaleY = 1, 1
	bounds := image.Rect(0, 0, 40, 40)
	for _, drawIcon := range []func(*image.RGBA){
		func(img *image.RGBA) { display.renderRepeatIcon(img, bounds, app.RepeatAll) },
		func(img *image.RGBA) { display.renderRepeatIcon(img, bounds, app.RepeatOne) },
		func(img *image.RGBA) { display.renderShuffleIcon(img, bounds, true) },
	} {
		img := image.NewRGBA(bounds)
		drawIcon(img)
		margin := image.Rect(0, bounds.Max.Y-4, bounds.Max.X, bounds.Max.Y)
		if !imagesEqualInRect(img, image.NewRGBA(bounds), margin) {
			t.Fatal("an active playback mode painted below its icon")
		}
	}
}

func TestRepeatOneNumeralFitsInsideArrows(t *testing.T) {
	logical := image.Rect(0, 0, 28, 28)
	for _, scale := range []float64{1, 1.5, 3} {
		display := &Display{scaleX: scale, scaleY: scale}
		bounds := scaleRect(logical, scale, scale)
		center := scaleRect(image.Rect(10, 10, 18, 18), scale, scale)
		all, one := image.NewRGBA(bounds), image.NewRGBA(bounds)
		display.renderRepeatIcon(all, logical, app.RepeatAll)
		display.renderRepeatIcon(one, logical, app.RepeatOne)
		if imagesEqualInRect(all, one, center) {
			t.Fatalf("numeral is missing at scale %v", scale)
		}
		for y := 0; y < bounds.Max.Y; y++ {
			for x := 0; x < bounds.Max.X; x++ {
				if !image.Pt(x, y).In(center) && absInt(int(all.RGBAAt(x, y).A)-int(one.RGBAAt(x, y).A)) > 1 {
					t.Fatalf("numeral extends outside the center at scale %v: (%d,%d)", scale, x, y)
				}
			}
		}
	}
}
