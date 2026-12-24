package ui

import (
	"image"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/music"
	"github.com/OpeniPod/OpeniPod/internal/theme"
)

func favoriteTestTracks(count int) []music.Track {
	tracks := make([]music.Track, count)
	for i := range tracks {
		tracks[i] = music.Track{
			ID:       music.TrackID(string(rune('a' + i))),
			Title:    "Favorite track",
			Artist:   "Favorite artist",
			Duration: 3 * time.Minute,
		}
	}
	return tracks
}

func TestFavoritesShortAndTallRenderWithoutOverlap(t *testing.T) {
	display := newTestDisplay(t)
	tracks := favoriteTestTracks(6)
	ids := make([]music.TrackID, len(tracks))
	for i, track := range tracks {
		ids[i] = track.ID
	}
	state := app.AppState{
		Screen:   app.ScreenFavorites,
		Library:  app.LibraryState{Tracks: tracks},
		Settings: app.SettingsState{LikedTrackIDs: ids},
		Player:   app.PlayerState{Track: tracks[0], HasTrack: true, Status: app.StatusPlaying},
	}

	for _, size := range []image.Point{image.Pt(ScreenWidth, ScreenHeight), image.Pt(ScreenWidth, 480)} {
		t.Run(size.String(), func(t *testing.T) {
			layout := layoutForSize(state, size.Y)
			img := display.RenderSize(state, size)
			if countPixels(img, parseThemeColor(theme.Default().Colors.Background)) == img.Bounds().Dx()*img.Bounds().Dy() {
				t.Fatal("Favorites rendered a blank screen")
			}
			if len(layout.favoriteRows) == 0 || len(layout.favoriteRows) > len(tracks) {
				t.Fatalf("visible favorites = %d, want 1..%d", len(layout.favoriteRows), len(tracks))
			}
			if size.Y == ScreenHeight && len(layout.favoriteRows) >= len(tracks) {
				t.Fatalf("short screen shows all %d favorites; want pagination", len(tracks))
			}
			if size.Y > ScreenHeight && len(layout.favoriteRows) != len(tracks) {
				t.Fatalf("tall screen shows %d favorites, want %d", len(layout.favoriteRows), len(tracks))
			}
			firstRow := layout.favoriteRows[0].Bounds
			accent := parseThemeColor(theme.Default().Colors.Accent)
			if got := img.RGBAAt(firstRow.Min.X+1, firstRow.Min.Y+firstRow.Dy()/2); got != accent {
				t.Fatalf("selected favorite marker = %v, want %v", got, accent)
			}
			if countPixelsInRect(img, favoriteHeartBounds(firstRow), accent) == 0 {
				t.Fatal("favorite row is missing its filled heart")
			}
			controls := ControlsForSize(state, size)
			for i, control := range controls {
				if control.Bounds.Empty() || !control.Bounds.In(image.Rectangle{Max: size}) {
					t.Errorf("control %T is empty or outside %v: %v", control.Event, size, control.Bounds)
				}
				_, isRow := control.Event.(app.ItemActivated)
				_, isLike := control.Event.(app.TrackLikeChanged)
				if (isRow || isLike) && !control.Bounds.Intersect(layout.miniPlayer).Empty() {
					t.Errorf("control %T overlaps mini player: %v and %v", control.Event, control.Bounds, layout.miniPlayer)
				}
				for j := 0; j < i; j++ {
					if !control.Bounds.Intersect(controls[j].Bounds).Empty() {
						t.Errorf("controls %T %v and %T %v overlap", control.Event, control.Bounds,
							controls[j].Event, controls[j].Bounds)
					}
				}
			}
			area, rows := PageSwipe(state, size)
			if size.Y > ScreenHeight {
				if !area.Empty() || rows != 0 {
					t.Fatal("single-page favorites should not capture swipes")
				}
			} else if area.Empty() || rows != layout.favoritePageRows {
				t.Fatalf("short screen page swipe = %v, %d rows; want a viewport with %d rows", area, rows, layout.favoritePageRows)
			}
		})
	}
}

func TestFavoritesEmptyStateAndControls(t *testing.T) {
	display := newTestDisplay(t)
	state := app.AppState{Screen: app.ScreenFavorites}
	if img := display.Render(state); countPixels(img, parseThemeColor(theme.Default().Colors.Background)) == ScreenWidth*ScreenHeight {
		t.Fatal("empty Favorites rendered a blank screen")
	}
	controls := Controls(state)
	for _, control := range controls {
		if _, ok := control.Event.(app.ItemActivated); ok {
			t.Fatalf("empty Favorites exposes track activation: %+v", control)
		}
	}
	if !hasControlEvent(controls, app.BackPressed{}) {
		t.Fatal("empty Favorites is missing Back")
	}
}

func TestFavoriteHeartsHaveSeparateTrackControls(t *testing.T) {
	track := favoriteTestTracks(1)[0]
	state := app.AppState{Screen: app.ScreenTracks, Library: app.LibraryState{Tracks: []music.Track{track}}}
	layout := layoutFor(state)
	controls := Controls(state)
	var rowControl, heartControl *Control
	for i := range controls {
		switch event := controls[i].Event.(type) {
		case app.ItemActivated:
			if event.Screen == app.ScreenTracks {
				rowControl = &controls[i]
			}
		case app.TrackLikeChanged:
			if event.TrackID == track.ID {
				heartControl = &controls[i]
				if !event.Liked {
					t.Fatalf("unliked row heart action = %+v, want Like", event)
				}
			}
		}
	}
	if rowControl == nil || heartControl == nil {
		t.Fatalf("track row controls missing: row=%v heart=%v", rowControl, heartControl)
	}
	if rowControl.Bounds.Intersect(heartControl.Bounds).Empty() == false {
		t.Fatalf("track activation overlaps heart: %v and %v", rowControl.Bounds, heartControl.Bounds)
	}
	if got, want := heartControl.Bounds.Dx(), favoriteHeartSize; got != want {
		t.Fatalf("heart hit width = %d, want %d", got, want)
	}
	if heartControl.Bounds != trackFavoriteBounds(layout.trackRows[0].Bounds) {
		t.Fatalf("heart hit area = %v, want %v", heartControl.Bounds, trackFavoriteBounds(layout.trackRows[0].Bounds))
	}

	state.Screen = app.ScreenFavorites
	state.Settings.LikedTrackIDs = []music.TrackID{track.ID}
	controls = Controls(state)
	if !hasControlEvent(controls, app.ItemActivated{Screen: app.ScreenFavorites, Index: 0, TrackID: track.ID}) {
		t.Fatal("favorite row is missing its play activation")
	}
	if !hasControlEvent(controls, app.TrackLikeChanged{TrackID: track.ID, Liked: false}) {
		t.Fatal("favorite row is missing its remove-heart control")
	}
}

func TestTrackOptionsMenuCanToggleFavorite(t *testing.T) {
	track := favoriteTestTracks(1)[0]
	state := app.AppState{
		Screen:       app.ScreenNowPlaying,
		TrackOptions: app.TrackOptionsMenu,
		Player:       app.PlayerState{Track: track, HasTrack: true},
	}
	if !hasControlEvent(Controls(state), app.TrackLikeChanged{TrackID: track.ID, Liked: true}) {
		t.Fatal("Now Playing menu is missing Add to Favorites")
	}
	state.Settings.LikedTrackIDs = []music.TrackID{track.ID}
	if !hasControlEvent(Controls(state), app.TrackLikeChanged{TrackID: track.ID, Liked: false}) {
		t.Fatal("Now Playing menu is missing Remove from Favorites")
	}
}
