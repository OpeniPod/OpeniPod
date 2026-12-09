package ui

import (
	"image"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/music"
	"github.com/OpeniPod/OpeniPod/internal/theme"
)

func TestHomePagesAllItemsWithoutOverlappingRows(t *testing.T) {
	base := layoutFor(app.AppState{Screen: app.ScreenHome})
	if base.homePageRows != 4 || len(base.homeRows) != 4 || base.homeRows[0].Bounds.Min.Y != 39 || base.homeRows[3].Bounds.Max.Y != 190 || base.homePrevious != image.Rect(margin, 194, 82, 219) || base.homeNext != image.Rect(158, 194, contentRight, 219) {
		t.Fatalf("240x320 Home paging geometry = %+v", base)
	}
	for _, wantCount := range []int{app.HomeContinueListening, app.HomeContinueListening + 1} {
		state := app.AppState{Screen: app.ScreenHome}
		if wantCount > app.HomeContinueListening {
			track := music.Track{ID: "paused", Title: "Paused"}
			state.Library.Tracks = []music.Track{track}
			state.Player.HasTrack = true
			state.Player.Status = app.StatusPaused
			state.Settings.LastTrackID = "paused"
			state.Player.Track = track
		}
		for _, selection := range []int{0, 3, 4, 5} {
			state.Navigation.HomeIndex = selection
			layout := layoutFor(state)
			for i, row := range layout.homeRows {
				if i > 0 && row.Bounds.Min.Y < layout.homeRows[i-1].Bounds.Max.Y {
					t.Fatalf("home rows overlap: %v and %v", row.Bounds, layout.homeRows[i-1].Bounds)
				}
				if row.Bounds.Max.Y > layout.homePrevious.Min.Y {
					t.Fatalf("home row %v overlaps pager %v", row.Bounds, layout.homePrevious)
				}
			}
			controls := Controls(state)
			var visible []int
			for _, control := range controls {
				if event, ok := control.Event.(app.ItemActivated); ok && event.Screen == app.ScreenHome {
					visible = append(visible, event.Index)
				}
			}
			start := selection / layout.homePageRows * layout.homePageRows
			end := min(start+layout.homePageRows, wantCount)
			wantVisible := make([]int, end-start)
			for i := range wantVisible {
				wantVisible[i] = start + i
			}
			if !reflect.DeepEqual(visible, wantVisible) {
				t.Fatalf("visible Home indexes at selection %d = %v, want %v", selection, visible, wantVisible)
			}
			if start == 0 && end < wantCount && !hasControlEvent(controls, app.Scroll{Delta: layout.homePageRows}) {
				t.Fatal("home list is missing its next-page control")
			}
			if start > 0 && !hasControlEvent(controls, app.Scroll{Delta: -layout.homePageRows}) {
				t.Fatal("home list is missing its previous-page control")
			}
		}
	}
}

func TestBrowseControlsCarryStableIdentityAndPageByAbsoluteIndex(t *testing.T) {
	state := app.AppState{
		Screen: app.ScreenArtists,
		Browse: app.BrowseState{Artists: make([]app.ArtistGroup, 10)},
	}
	for i := range state.Browse.Artists {
		state.Browse.Artists[i] = app.ArtistGroup{Key: string(rune('a' + i)), Name: "Artist"}
	}
	layout := layoutFor(state)
	controls := Controls(state)
	var got []int
	for _, control := range controls {
		if event, ok := control.Event.(app.BrowseItemActivated); ok {
			got = append(got, event.Index)
			if event.Screen != app.ScreenArtists || event.ArtistKey != state.Browse.Artists[event.Index].Key || control.Bounds != layout.browseRows[len(got)-1].Bounds {
				t.Errorf("artist activation does not match rendered row: %+v", control)
			}
		}
	}
	if !reflect.DeepEqual(got, []int{0, 1, 2, 3}) {
		t.Fatalf("visible artist indexes = %v, want first page 0-3", got)
	}
	if !hasControlEvent(controls, app.Scroll{Delta: 4}) || hasControlEvent(controls, app.Scroll{Delta: -4}) {
		t.Fatal("artist pager does not expose the expected next page")
	}

	state.Browse.ArtistIndex = 5
	state, _ = app.Reduce(state, app.Scroll{Delta: 4})
	if state.Browse.ArtistIndex != 9 {
		t.Fatalf("absolute selection after keyboard page movement = %d, want 9", state.Browse.ArtistIndex)
	}
	state.Browse.ArtistIndex = 5
	controls = Controls(state)
	var last app.BrowseItemActivated
	for _, control := range controls {
		if event, ok := control.Event.(app.BrowseItemActivated); ok {
			last = event
		}
	}
	if last.Index != 7 || last.ArtistKey != state.Browse.Artists[7].Key {
		t.Fatalf("second page starts with wrong stable identity: %+v", last)
	}
}

func TestBrowseControlsIncludeAlbumAndTrackIdentity(t *testing.T) {
	key := app.AlbumKey{Artist: "artist-key", Title: "album-key"}
	state := app.AppState{Screen: app.ScreenAlbums, Browse: app.BrowseState{
		Albums: []app.AlbumGroup{{Key: key, Title: "Album", Artist: "Artist", TrackCount: 2}},
	}}
	controls := Controls(state)
	if !hasBrowseActivation(controls, app.BrowseItemActivated{Screen: app.ScreenAlbums, Index: 0, AlbumKey: key}) {
		t.Fatal("album row is missing its AlbumKey activation identity")
	}

	state.Screen = app.ScreenAlbumTracks
	state.Browse.AlbumKey = key
	state.Browse.Tracks = []music.Track{{ID: "track-id", Title: "Track", TrackNum: 2}}
	controls = Controls(state)
	if !hasBrowseActivation(controls, app.BrowseItemActivated{
		Screen: app.ScreenAlbumTracks, Index: 0, AlbumKey: key, TrackID: "track-id",
	}) {
		t.Fatal("album track row is missing its album and track identity")
	}
}

func TestBrowseRendersEmptyAndResponsiveLayouts(t *testing.T) {
	display := newTestDisplay(t)
	for _, screen := range []app.Screen{app.ScreenArtists, app.ScreenAlbums, app.ScreenAlbumTracks} {
		state := app.AppState{Screen: screen}
		img := display.Render(state)
		if countPixels(img, parseThemeColor(theme.Default().Colors.Background)) == ScreenWidth*ScreenHeight {
			t.Errorf("empty browse screen %v rendered no pixels", screen)
		}
		for _, control := range Controls(state) {
			if _, ok := control.Event.(app.BrowseItemActivated); ok {
				t.Errorf("empty screen %v exposes a browse activation", screen)
			}
		}
	}

	custom := theme.Default()
	custom.TrackRowHeight, custom.TrackGap = 48, 8
	custom.BodySize, custom.SmallSize = 16, 11
	if err := theme.Validate(custom); err != nil {
		t.Fatal(err)
	}
	state := app.AppState{
		Screen:        app.ScreenAlbums,
		ThemesEnabled: true,
		Themes:        []theme.Entry{{ID: "browse", Theme: custom}},
		Settings:      app.SettingsState{ThemeID: "browse"},
		Browse: app.BrowseState{FromArtist: true, ArtistIndex: 0,
			Artists: []app.ArtistGroup{{Name: "Длинное имя исполнителя"}},
			Albums:  make([]app.AlbumGroup, 12)},
	}
	for i := range state.Browse.Albums {
		state.Browse.Albums[i] = app.AlbumGroup{Key: app.AlbumKey{Artist: "artist", Title: "album"}, Title: "Альбом с длинным названием", Artist: "Исполнитель"}
	}
	for _, size := range []image.Point{image.Pt(240, 320), image.Pt(240, 480), image.Pt(569, 480)} {
		layout := layoutForSize(state, size.Y)
		controls := ControlsForSize(state, size)
		for i, row := range layout.browseRows {
			if row.Bounds.Dy() != custom.TrackRowHeight || row.Bounds.Max.Y > layout.browsePrevious.Min.Y {
				t.Errorf("browse row geometry at %v is invalid: %v", size, row.Bounds)
			}
			if i > 0 && !row.Bounds.Intersect(layout.browseRows[i-1].Bounds).Empty() {
				t.Errorf("browse rows overlap at %v", size)
			}
		}
		for _, control := range controls {
			if control.Bounds.Empty() || !control.Bounds.In(image.Rectangle{Max: size}) {
				t.Errorf("browse control outside %v: %+v", size, control)
			}
		}
		if display.RenderSize(state, size).Bounds().Size() != size {
			t.Errorf("render size mismatch at %v", size)
		}
	}
}

func TestBrowsePreviewPNGs(t *testing.T) {
	dir := os.Getenv("OPENIPOD_BROWSE_PREVIEW_DIR")
	if dir == "" {
		t.Skip("set OPENIPOD_BROWSE_PREVIEW_DIR to generate review images")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	display := newTestDisplay(t)
	for page, filename := range []string{"home-page-1.png", "home-page-2.png"} {
		state := app.AppState{Screen: app.ScreenHome}
		if page == 1 {
			track := music.Track{ID: "paused", Title: "A paused track to continue"}
			state.Library.Tracks = []music.Track{track}
			state.Player = app.PlayerState{Track: track, HasTrack: true, Status: app.StatusPaused}
			state.Settings.LastTrackID = track.ID
			state.Navigation.HomeIndex = app.HomeContinueListening
		}
		writePreviewPNG(t, filepath.Join(dir, filename), display.Render(state))
	}
	state := app.AppState{Screen: app.ScreenArtists, Browse: app.BrowseState{
		Artists: []app.ArtistGroup{{Key: "artist", Name: "Очень длинное имя исполнителя для проверки обрезания", AlbumCount: 3, TrackCount: 28}},
	}}
	writePreviewPNG(t, filepath.Join(dir, "artists.png"), display.Render(state))
	state.Screen = app.ScreenAlbums
	state.Browse.FromArtist = true
	state.Browse.ArtistIndex = 0
	state.Browse.Albums = []app.AlbumGroup{{Key: app.AlbumKey{Artist: "artist", Title: "album"}, Title: "Очень длинное название альбома", Artist: "Исполнитель с длинным именем", TrackCount: 2}}
	writePreviewPNG(t, filepath.Join(dir, "albums.png"), display.Render(state))
	state.Screen = app.ScreenAlbumTracks
	state.Browse.AlbumIndex = 0
	state.Browse.AlbumKey = state.Browse.Albums[0].Key
	state.Browse.Tracks = []music.Track{{ID: "track", Title: "Длинное название композиции для проверки обрезания", TrackNum: 2}}
	writePreviewPNG(t, filepath.Join(dir, "album-tracks.png"), display.Render(state))
	state = app.AppState{Screen: app.ScreenArtists}
	writePreviewPNG(t, filepath.Join(dir, "empty.png"), display.Render(state))
	custom := theme.Default()
	custom.TrackRowHeight, custom.TrackGap, custom.BodySize, custom.SmallSize = 48, 8, 16, 11
	state = app.AppState{Screen: app.ScreenAlbums, ThemesEnabled: true,
		Themes: []theme.Entry{{ID: "tall", Theme: custom}}, Settings: app.SettingsState{ThemeID: "tall"},
		Browse: app.BrowseState{Albums: make([]app.AlbumGroup, 12)}}
	for i := range state.Browse.Albums {
		state.Browse.Albums[i] = app.AlbumGroup{Title: "Альбом с длинным названием", Artist: "Исполнитель"}
	}
	writePreviewPNG(t, filepath.Join(dir, "albums-tall-custom.png"), display.RenderSize(state, image.Pt(ScreenWidth, 480)))
}

func hasBrowseActivation(controls []Control, want app.BrowseItemActivated) bool {
	for _, control := range controls {
		if got, ok := control.Event.(app.BrowseItemActivated); ok && got == want {
			return true
		}
	}
	return false
}
