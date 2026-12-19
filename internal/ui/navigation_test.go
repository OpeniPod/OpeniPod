package ui

import (
	"image"
	"testing"

	"github.com/OpeniPod/OpeniPod/internal/app"
)

func TestVisibleHeaderBackIsReachableOnEveryInnerScreen(t *testing.T) {
	d := newTestDisplay(t)
	for _, screen := range []app.Screen{app.ScreenTracks, app.ScreenSettings, app.ScreenNowPlaying} {
		for _, size := range []image.Point{image.Pt(240, 320), image.Pt(240, 480), image.Pt(569, 480)} {
			s := modernTestState()
			s.Screen = screen
			if screen == app.ScreenNowPlaying {
				s.Screen = app.ScreenTracks
				s, _ = app.Reduce(s, app.OpenNowPlaying{})
			}
			d.RenderSize(s, size)
			found := false
			for _, c := range ControlsForSize(s, size) {
				if _, ok := c.Event.(app.BackPressed); ok {
					found = true
					if c.Bounds.Min.Y != 0 || c.Bounds.Dy() < 27 {
						t.Fatalf("Back has no header touch target: %v", c.Bounds)
					}
					back, _ := app.Reduce(s, c.Event)
					want := app.ScreenHome
					if screen == app.ScreenNowPlaying {
						want = app.ScreenTracks
					}
					if back.Screen != want {
						t.Fatalf("Back returned %v, want %v", back.Screen, want)
					}
				}
			}
			if !found {
				t.Fatalf("screen %v has no Back", screen)
			}
		}
	}
}

func TestRepeatAndShuffleTouchControlsUseCurrentAppState(t *testing.T) {
	s := modernTestState()
	initialPlayer := s.Player
	tap := func(want app.Event) {
		t.Helper()
		for _, c := range Controls(s) {
			if c.Event == want {
				if c.Bounds.Dy() < 32 {
					t.Fatal("mode touch target too short")
				}
				s, _ = app.Reduce(s, c.Event)
				return
			}
		}
		t.Fatalf("missing mode control: %T", want)
	}
	for _, want := range []app.RepeatMode{app.RepeatAll, app.RepeatOne, app.RepeatOff} {
		tap(app.RepeatPressed{})
		if s.Settings.Repeat != want {
			t.Fatalf("repeat=%s, want %s", s.Settings.Repeat, want)
		}
	}
	tap(app.ShufflePressed{})
	if !s.Settings.Shuffle || s.Player != initialPlayer {
		t.Fatal("shuffle did not toggle or interrupted playback")
	}
	s, _ = app.Reduce(s, app.BackPressed{})
	stale, _ := app.Reduce(s, app.ShufflePressed{})
	if !stale.Settings.Equal(s.Settings) {
		t.Fatal("stale mode tap changed settings after navigation")
	}
}
