package desktop

import (
	"context"
	"image"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/library"
	"github.com/OpeniPod/OpeniPod/internal/music"
	"github.com/OpeniPod/OpeniPod/internal/player"
	"github.com/OpeniPod/OpeniPod/internal/storage"
	"github.com/OpeniPod/OpeniPod/internal/ui"
	"golang.org/x/mobile/event/lifecycle"
	"golang.org/x/mobile/event/mouse"
)

func TestTouchArtistAndAlbumBrowsingPlaysOnlyAlbum(t *testing.T) {
	for _, fromArtist := range []bool{true, false} {
		name := "Albums"
		if fromArtist {
			name = "Artists"
		}
		t.Run(name, func(t *testing.T) {
			window, native := newTestWindow(t)
			tracks := []music.Track{
				{ID: "outside", Title: "Outside", Artist: "Other", Album: "Other"},
				{ID: "second", Title: "Вторая", Artist: "Кино", Album: "Ночь", TrackNum: 2},
				{ID: "first", Title: "Первая", Artist: "Кино", Album: "Ночь", TrackNum: 1},
			}
			key := app.AlbumKey{Artist: "кино", Title: "ночь"}
			fake := player.NewFake()
			states := make(chan app.AppState, 64)
			application := app.New(fake, &library.Fake{Tracks: tracks}, storage.NewMemory(50), window, observingWindow{Window: window, states: states})
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			done := make(chan error, 1)
			go func() { done <- application.Run(ctx) }()
			finished := false
			t.Cleanup(func() {
				cancel()
				if !finished {
					if err := receive(t, done); err != nil {
						t.Errorf("application: %v", err)
					}
				}
			})
			var state app.AppState
			waitFor := func(match func(app.AppState) bool) {
				t.Helper()
				for {
					state = receive(t, states)
					if match(state) {
						return
					}
				}
			}
			click := func(event app.Event) {
				t.Helper()
				sendClick(native, clickControl(t, state, event, window.size))
			}
			waitFor(func(s app.AppState) bool { return len(s.Library.Tracks) == len(tracks) })
			if fromArtist {
				click(app.ItemActivated{Screen: app.ScreenHome, Index: app.HomeArtists})
				waitFor(func(s app.AppState) bool { return s.Screen == app.ScreenArtists })
				click(app.BrowseItemActivated{Screen: app.ScreenArtists, Index: 1, ArtistKey: "кино"})
			} else {
				var rail app.HomeListScrolledTo
				var bounds image.Rectangle
				for _, control := range ui.Controls(state) {
					if marker, ok := control.Event.(app.HomeListScrolledTo); ok {
						rail, bounds = marker, control.Bounds
						break
					}
				}
				if bounds.Empty() {
					t.Fatal("Home has no scroll thumb")
				}
				thumb := ui.TrackScrollbarThumb(bounds, rail.Offset, rail.VisibleRows, rail.ItemCount)
				start := image.Pt(bounds.Min.X+1, thumb.Min.Y+thumb.Dy()/2)
				travel := bounds.Dy() - thumb.Dy()
				maxOffset := rail.ItemCount - rail.VisibleRows
				wantOffset := min(app.HomeAlbums, maxOffset)
				targetY := thumb.Dy()/2 + (travel*wantOffset+maxOffset/2)/maxOffset
				end := image.Pt(start.X, bounds.Min.Y+targetY)
				native.Send(logicalMouseEvent(start, mouse.DirPress))
				native.Send(logicalMouseEvent(end, mouse.DirNone))
				native.Send(logicalMouseEvent(end, mouse.DirRelease))
				waitFor(func(s app.AppState) bool { return s.Navigation.HomeScrollOffset > 0 })
				click(app.ItemActivated{Screen: app.ScreenHome, Index: app.HomeAlbums})
			}
			waitFor(func(s app.AppState) bool { return s.Screen == app.ScreenAlbums })
			albumIndex := 0
			if !fromArtist {
				albumIndex = 1
			}
			click(app.BrowseItemActivated{Screen: app.ScreenAlbums, Index: albumIndex, AlbumKey: key})
			waitFor(func(s app.AppState) bool { return s.Screen == app.ScreenAlbumTracks })
			if len(state.Browse.Tracks) != 2 || state.Browse.Tracks[0].ID != "first" {
				t.Fatalf("album rows are not in track order: %+v", state.Browse.Tracks)
			}
			click(app.BrowseItemActivated{Screen: app.ScreenAlbumTracks, Index: 0, AlbumKey: key, TrackID: "first"})
			waitFor(func(s app.AppState) bool {
				return s.Screen == app.ScreenNowPlaying && s.Player.Status == app.StatusPlaying
			})
			for _, id := range []music.TrackID{"second", "first"} {
				click(app.NextPressed{})
				waitFor(func(s app.AppState) bool { return s.Player.Track.ID == id && s.Player.Status == app.StatusPlaying })
			}
			for _, screen := range []app.Screen{app.ScreenAlbumTracks, app.ScreenAlbums} {
				click(app.BackPressed{})
				waitFor(func(s app.AppState) bool { return s.Screen == screen })
			}
			click(app.BackPressed{})
			parent := app.ScreenHome
			if fromArtist {
				parent = app.ScreenArtists
			}
			waitFor(func(s app.AppState) bool { return s.Screen == parent })
			if len(state.Library.Tracks) != len(tracks) {
				t.Fatal("browsing replaced the source library")
			}
			native.Send(lifecycle.Event{To: lifecycle.StageDead})
			if err := receive(t, done); err != nil {
				t.Fatal(err)
			}
			finished = true
			if fake.Track.ID != "first" || !fake.Playing {
				t.Fatalf("album navigation did not reach player: %+v", fake)
			}
		})
	}
}
