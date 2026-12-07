package ui

import (
	"image"
	"testing"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/theme"
)

func TestTracksAndSettingsShareCompactMiniPlayer(t *testing.T) {
	d := newTestDisplay(t)
	for _, th := range []theme.Theme{theme.Default(), theme.Cassette()} {
		for _, height := range []int{320, 480} {
			var reference *image.RGBA
			for _, screen := range []app.Screen{app.ScreenTracks, app.ScreenSettings, app.ScreenFavorites} {
				state := themeUITestState(th, screen)
				layout := layoutForSize(state, height)
				img := d.RenderSize(state, image.Pt(240, height))
				if reference != nil && !imagesEqualInRect(reference, img, layout.miniPlayer) {
					t.Fatalf("screen %v has a different footer instead of the shared mini-player", screen)
				}
				reference = img
				controls := ControlsForSize(state, image.Pt(240, height))
				for _, event := range []app.Event{app.OpenNowPlaying{}, app.PreviousPressed{}, app.PlayPausePressed{}, app.NextPressed{}} {
					found := false
					for _, control := range controls {
						if control.Event == event {
							found = true
							if !control.Bounds.In(layout.miniPlayer.Inset(-1)) {
								t.Fatalf("old footer hit target survives: %T %v", event, control.Bounds)
							}
						}
					}
					if !found {
						t.Fatalf("screen %v has no mini-player action %T", screen, event)
					}
				}
				for _, control := range controls {
					if _, ok := control.Event.(app.VolumeChanged); ok {
						if screen != app.ScreenSettings || !control.Bounds.In(layout.settingsRows[app.SettingsVolume].Bounds) {
							t.Fatal("volume control remains in the bottom strip")
						}
					}
				}
			}
		}
	}
}

func TestSettingsVolumeButtonsAdjustBothWaysWithoutChangingPlayback(t *testing.T) {
	state := modernTestState()
	state.Screen = app.ScreenSettings
	state.Settings.Volume = 50
	player := state.Player
	for _, delta := range []int{-10, 10} {
		found := false
		for _, control := range Controls(state) {
			if control.Event == (app.VolumeChanged{Delta: delta}) {
				found = true
				state, _ = app.Reduce(state, control.Event)
				break
			}
		}
		if !found {
			t.Fatalf("no touch volume button for delta %d", delta)
		}
		want := 40
		if delta > 0 {
			want = 50
		}
		if state.Settings.Volume != want || state.Player != player {
			t.Fatal("volume buttons did not change volume alone")
		}
	}
}
