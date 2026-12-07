package ui

import (
	"image"
	"testing"

	"github.com/OpeniPod/OpeniPod/internal/app"
)

func TestModeIconsDistinguishRepeatOneWithoutDuplicatingPlaybackStatus(t *testing.T) {
	d := newTestDisplay(t)
	s := modernTestState()
	l := layoutForSize(s, 480)
	playing := d.RenderSize(s, image.Pt(240, 480))
	s.Player.Status = app.StatusPaused
	paused := d.RenderSize(s, image.Pt(240, 480))
	if !imagesEqualInRect(playing, paused, l.playbackModes) {
		t.Fatal("mode row still duplicates playback status")
	}
	s.Settings.Repeat = app.RepeatAll
	all := d.RenderSize(s, image.Pt(240, 480))
	s.Settings.Repeat = app.RepeatOne
	one := d.RenderSize(s, image.Pt(240, 480))
	center := image.Rect(l.repeatButton.Min.X+17, l.repeatButton.Min.Y+14, l.repeatButton.Max.X-17, l.repeatButton.Max.Y-12)
	if imagesEqualInRect(all, one, center) {
		t.Fatal("repeat one has no distinct numeral")
	}
	if imagesEqualInRect(paused, all, l.repeatButton) {
		t.Fatal("enabled repeat is not highlighted")
	}
}
