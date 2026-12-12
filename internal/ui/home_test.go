package ui

import (
	"image"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/theme"
)

func TestHomeControlsMatchHeroAndThreeMenuRows(t *testing.T) {
	for _, th := range []theme.Theme{theme.Default(), theme.Cassette()} {
		for _, size := range []image.Point{image.Pt(240, 320), image.Pt(240, 480), image.Pt(569, 320)} {
			for _, message := range []string{"", "Unable to load library"} {
				s := themeUITestState(th, app.ScreenHome)
				s.Error = message
				l := layoutForSize(s, size.Y)
				bottom := size.Y
				if message != "" {
					bottom = l.errorTop - 4
				}
				topPadding := l.homeTitleY - th.TitleSize
				bottomPadding := bottom - l.homeRows[2].Bounds.Max.Y
				if topPadding-bottomPadding > 1 || bottomPadding-topPadding > 1 {
					t.Fatalf("Home vertical padding differs at %v: top %d, bottom %d", size, topPadding, bottomPadding)
				}
				controls := ControlsForSize(s, size)
				rows, transport, seek := 0, 0, 0
				for i, c := range controls {
					if !c.Bounds.In(image.Rectangle{Max: size}) || c.Bounds.Empty() {
						t.Fatalf("control outside Home: %+v on %v", c, size)
					}
					for _, other := range controls[i+1:] {
						if !c.Bounds.Intersect(other.Bounds).Empty() {
							t.Fatalf("overlapping Home controls: %+v and %+v", c, other)
						}
					}
					switch e := c.Event.(type) {
					case app.ItemActivated:
						rows++
						if e.Screen != app.ScreenHome || e.Index < app.HomeLibrary || e.Index > app.HomeSettings {
							t.Fatalf("unexpected Home menu row: %+v", e)
						}
					case app.PreviousPressed, app.PlayPausePressed, app.NextPressed:
						transport++
						if c.Bounds.Min.Y >= l.homeRows[0].Bounds.Min.Y {
							t.Fatalf("duplicate transport below Home hero: %+v", c)
						}
					case app.SeekTo:
						seek++
						if e.TrackID != s.Player.Track.ID {
							t.Fatal("Home seek is not tagged with current track")
						}
					}
				}
				if rows != 3 || transport != 3 || seek != 1 {
					t.Fatalf("Home actions: rows=%d transport=%d seek=%d", rows, transport, seek)
				}
				if message != "" && l.homeRows[2].Bounds.Max.Y >= l.errorTop {
					t.Fatal("Home menu overlaps error message")
				}
			}
		}
	}
}

func TestHomeShowsActualTrackAndPlaybackState(t *testing.T) {
	d := newTestDisplay(t)
	for _, th := range []theme.Theme{theme.Default(), theme.Cassette()} {
		s := themeUITestState(th, app.ScreenHome)
		l := layoutFor(s)
		playing := d.Render(s)
		s.Player.Status = app.StatusPaused
		paused := d.Render(s)
		if imagesEqualInRect(playing, paused, l.homePlayPause) {
			t.Fatal("Home play/pause icon does not reflect playback")
		}
		s.Player.Track.Title, s.Player.Track.Artist = "A different song", "Another artist"
		if imagesEqualInRect(paused, d.Render(s), l.homeDetails) {
			t.Fatal("Home metadata does not reflect current track")
		}
		s.Player.Position = time.Minute
		if imagesEqualInRect(paused, d.Render(s), l.homeProgressHit) {
			t.Fatal("Home progress does not reflect player position")
		}
		s.Player = app.PlayerState{}
		controls := Controls(s)
		if hasControlEvent(controls, app.OpenNowPlaying{}) {
			t.Fatal("empty Home opens a nonexistent current track")
		}
		for _, c := range controls {
			if _, ok := c.Event.(app.SeekTo); ok {
				t.Fatal("empty Home exposes seek")
			}
		}
		if img := d.Render(s); imagesEqualInRect(playing, img, l.homeDetails) {
			t.Fatal("empty Home retains a fake song")
		}
	}
}

func TestHomePausedNeedleStaysBesideRecord(t *testing.T) {
	display := newTestDisplay(t)
	visual := theme.Default()
	visual.NowPlaying.Animate = false
	state := themeUITestState(visual, app.ScreenHome)
	state.Player.Status = app.StatusPaused
	state.Player.Position = 0
	layout := layoutFor(state)
	withNeedle := display.Render(state)

	state.Themes[0].Theme.NowPlaying.ShowNeedle = false
	withoutNeedle := display.Render(state)
	middle := (layout.homeArtwork.Min.Y + layout.homeArtwork.Max.Y) / 2
	parkedTip := image.Rect(layout.homeArtwork.Max.X-8, middle, layout.homeDetails.Min.X, middle+34)
	if imagesEqualInRect(withNeedle, withoutNeedle, parkedTip) {
		t.Fatal("paused needle tip is missing beside the record")
	}
	if !imagesEqualInRect(withNeedle, withoutNeedle, layout.homeDetails) {
		t.Fatal("needle overlaps the adjacent playback details")
	}
	// Verify the parked needle fits before the Home artwork clip is applied.
	state.Themes[0].Theme.NowPlaying.ShowNeedle = true
	display.scaleX, display.scaleY = 1, 1
	artwork := image.NewRGBA(withNeedle.Bounds())
	display.renderThemeArtwork(artwork, state, layout.homeArtwork, state.Themes[0].Theme)
	adjacent := image.Rect(layout.homeDetails.Min.X, 0, artwork.Bounds().Max.X, artwork.Bounds().Max.Y)
	if !imagesEqualInRect(artwork, image.NewRGBA(artwork.Bounds()), adjacent) {
		t.Fatal("Home artwork clip cuts off the parked needle")
	}
}
