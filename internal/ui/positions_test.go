package ui

import (
	"image"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/theme"
)

func TestEditorReportsShiftedDefaultControl(t *testing.T) {
	const height = 480
	visual := theme.Default()
	s := themeUITestState(visual, app.ScreenNowPlaying)
	original := layoutForSize(s, height)
	visual.Version = theme.PositionedVersion
	visual.NowPlaying.Positions = []theme.Position{{
		ID: "title", X: theme.PositionScale / 2,
		Y: original.playPause.Min.Y * theme.PositionScale / (height - original.titleText.Dy()),
	}}
	s = themeUITestState(visual, app.ScreenNowPlaying)
	seen := map[string]bool{}
	for _, p := range NowPlayingElements(s, height) {
		seen[p.ID] = true
		switch p.ID {
		case "play_pause":
			if !p.Adjusted || image.Pt(p.X, p.Y) == original.playPause.Min {
				t.Fatalf("unreported displacement from %v: %+v", original.playPause, p)
			}
		case "title", "back":
			if p.Adjusted {
				t.Fatalf("unchanged requested or default position marked adjusted: %+v", p)
			}
		}
	}
	if !seen["play_pause"] || !seen["title"] || !seen["back"] {
		t.Fatalf("missing controls: %v", seen)
	}
}

func TestPositionedControlsFollowPlayerAndPreview(t *testing.T) {
	visual := theme.Default()
	visual.Version = theme.PositionedVersion
	visual.NowPlaying.Animate = false
	visual.NowPlaying.Positions = []theme.Position{
		{ID: "play_pause", X: 10000, Y: 0}, {ID: "options", X: 0, Y: 3000},
		{ID: "progress", X: 5000, Y: 10000}, {ID: "back", X: 0, Y: 0},
		{ID: "title", X: 6000, Y: 4900}, {ID: "artist", X: 2000, Y: 5800},
	}
	s := themeUITestState(visual, app.ScreenNowPlaying)
	d, err := NewDisplay()
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	for _, h := range []int{320, 406, 480, 720} {
		layout := layoutForSize(s, h)
		if !layout.positioned || layout.playPause.Max.X != ScreenWidth || layout.playPause.Min.Y != 0 ||
			layout.progressHit.Max.Y != h || !layout.progress.In(layout.progressHit) ||
			layout.positionText != h || layout.durationText != h || layout.trackOptions.Min.X != 0 {
			t.Fatalf("height %d: unexpected control placement %+v", h, layout)
		}
		size := image.Pt(ScreenWidth+24, h)
		frame := d.RenderPixels(s, size, size.Mul(2))
		found := map[string]bool{}
		for _, c := range ControlsForSize(s, size) {
			id := ""
			switch c.Event.(type) {
			case app.PlayPausePressed:
				id = "play_pause"
			case app.TrackOptionsChanged:
				id = "options"
			case app.SeekTo:
				id = "progress"
			case app.BackPressed:
				id = "back"
			}
			if id == "" {
				continue
			}
			for _, p := range NowPlayingElements(s, h) {
				if p.ID != id {
					continue
				}
				want := image.Rect(p.X+12, p.Y, p.X+12+p.Width, p.Y+p.Height)
				if want != c.Bounds || p.Adjusted {
					t.Fatalf("%s, height %d: control %v vs preview %+v", id, h, c.Bounds, p)
				}
				found[id] = true
			}
		}
		if len(found) != 4 || frame.Bounds().Size() != size.Mul(2) {
			t.Fatalf("missing controls: %v", found)
		}
		menu := trackPopupBounds(s, layout.trackOptions, h)
		if !menu.In(image.Rect(0, 0, ScreenWidth, h)) {
			t.Fatalf("offscreen popup %v", menu)
		}
	}
}

func TestPositionedControlsNeverObscureOneAnother(t *testing.T) {
	for _, h := range []int{320, 321, 388, 480, 720} {
		for _, visual := range []theme.Theme{theme.Default(), theme.Cassette()} {
			visual.Version = theme.PositionedVersion
			for _, id := range []string{"back", "artwork", "title", "artist", "options", "progress", "repeat", "previous", "play_pause", "next", "shuffle"} {
				visual.NowPlaying.Positions = append(visual.NowPlaying.Positions, theme.Position{ID: id, X: 10000, Y: 10000})
			}
			s := themeUITestState(visual, app.ScreenNowPlaying)
			s.SleepTimer.Duration = time.Minute
			s.Error = "Output unavailable"
			seen := []image.Rectangle{}
			adjusted := false
			for _, p := range NowPlayingElements(s, h) {
				r := image.Rect(p.X, p.Y, p.X+p.Width, p.Y+p.Height)
				if !r.In(image.Rect(0, 0, ScreenWidth, h)) {
					t.Fatalf("%s outside canvas at %d: %v", p.ID, h, r)
				}
				adjusted = adjusted || p.Adjusted
				if p.ID == "artwork" {
					continue
				}
				for _, other := range seen {
					if r.Overlaps(other) {
						t.Fatalf("%s overlaps at %d: %v %v", p.ID, h, r, other)
					}
				}
				seen = append(seen, r)
			}
			if len(seen) != 10 || !adjusted {
				t.Fatalf("positioned controls at %d: %v", h, seen)
			}
		}
	}
}
