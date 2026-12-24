package desktop

import (
	"image"
	"reflect"
	"testing"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/music"
	"github.com/OpeniPod/OpeniPod/internal/ui"
	"golang.org/x/mobile/event/mouse"
)

func TestSearchResultsSwipePagesLocalAndOnlineResults(t *testing.T) {
	tracks := make([]music.Track, 14)
	for i := range tracks {
		tracks[i] = music.Track{ID: music.TrackID(string(rune('a' + i))), Title: "Result"}
	}

	local := app.AppState{
		Screen:  app.ScreenSearch,
		Library: app.LibraryState{Tracks: tracks},
		Search:  app.SearchState{Query: "Result", Results: tracks},
	}
	w, _ := newTestWindow(t)
	if err := w.Render(local); err != nil {
		t.Fatal(err)
	}
	area, rows := ui.PageSwipe(local, w.logicalSize)
	if area.Empty() || rows <= 0 {
		t.Fatalf("local search page swipe = %v, %d; want a visible paged result area", area, rows)
	}
	start := image.Pt(area.Min.X+20, area.Min.Y+10)
	got := swipePage(t, w, start, start.Add(image.Pt(0, -20)))
	want := app.Scroll{Delta: rows, VisibleRows: rows}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("local search swipe = %#v, want %#v", got, want)
	}
	local, _ = app.Reduce(local, got)
	if local.Search.Index != rows {
		t.Fatalf("local search index after swipe = %d, want %d", local.Search.Index, rows)
	}

	online := app.AppState{
		Screen: app.ScreenSearch,
		Search: app.SearchState{Online: true, Results: tracks},
	}
	if err := w.Render(online); err != nil {
		t.Fatal(err)
	}
	area, rows = ui.PageSwipe(online, w.logicalSize)
	if area.Empty() || rows <= 0 {
		t.Fatalf("online search page swipe = %v, %d; want a visible paged result area", area, rows)
	}
	var downloadBounds image.Rectangle
	for _, control := range w.controls {
		if action, ok := control.Event.(app.DownloadRequested); ok && action.TrackID == tracks[0].ID {
			downloadBounds = control.Bounds
			break
		}
	}
	if downloadBounds.Empty() {
		t.Fatal("first online result has no download button")
	}
	start = downloadBounds.Min.Add(downloadBounds.Size().Div(2))
	got = swipePage(t, w, start, start.Add(image.Pt(0, -20)))
	want = app.Scroll{Delta: rows, VisibleRows: rows}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("online search swipe from Download = %#v, want %#v", got, want)
	}
	if _, ok := got.(app.DownloadRequested); ok {
		t.Fatal("vertical swipe activated an online download")
	}
}

func TestSearchSwipeKeepsNativeKeyboardEditing(t *testing.T) {
	tracks := make([]music.Track, 14)
	for i := range tracks {
		tracks[i] = music.Track{ID: music.TrackID(string(rune('a' + i))), Title: "Result"}
	}
	state := app.AppState{
		Screen:  app.ScreenSearch,
		Library: app.LibraryState{Tracks: tracks},
		Search:  app.SearchState{Editing: true, Results: tracks},
	}
	w, _ := newTestWindow(t)
	w.nativeKeyboard = true
	if err := w.Render(state); err != nil {
		t.Fatal(err)
	}
	area, rows := ui.PageSwipe(w.lastState, w.logicalSize)
	if area.Empty() || rows <= 0 {
		t.Fatalf("editing search page swipe = %v, %d; want visible rows with native keyboard", area, rows)
	}
	start := image.Pt(area.Min.X+20, area.Min.Y+10)
	got := swipePage(t, w, start, start.Add(image.Pt(0, -20)))
	want := app.Scroll{Delta: rows, VisibleRows: rows}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("editing search swipe = %#v, want %#v", got, want)
	}
	next, _ := app.Reduce(state, got)
	if !next.Search.Editing || next.Search.Index != rows {
		t.Fatalf("editing search after swipe = editing %t, index %d; want editing and index %d", next.Search.Editing, next.Search.Index, rows)
	}
}

func TestFavoritesSwipePagesWithoutChangingOtherScreens(t *testing.T) {
	tracks := make([]music.Track, 14)
	ids := make([]music.TrackID, len(tracks))
	for i := range tracks {
		tracks[i] = music.Track{ID: music.TrackID(string(rune('a' + i))), Title: "Favorite"}
		ids[i] = tracks[i].ID
	}
	state := app.AppState{
		Screen:   app.ScreenFavorites,
		Library:  app.LibraryState{Tracks: tracks},
		Settings: app.SettingsState{LikedTrackIDs: ids},
	}
	w, _ := newTestWindow(t)
	if err := w.Render(state); err != nil {
		t.Fatal(err)
	}
	area, rows := ui.PageSwipe(state, w.logicalSize)
	if area.Empty() || rows <= 0 {
		t.Fatalf("favorites page swipe = %v, %d; want a visible paged result area", area, rows)
	}
	start := image.Pt(area.Min.X+20, area.Min.Y+10)
	got := swipePage(t, w, start, start.Add(image.Pt(0, -20)))
	want := app.Scroll{Delta: rows, VisibleRows: rows}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("favorites swipe = %#v, want %#v", got, want)
	}
	next, _ := app.Reduce(state, got)
	if next.Navigation.FavoriteIndex != rows {
		t.Fatalf("favorite index after swipe = %d, want %d", next.Navigation.FavoriteIndex, rows)
	}

	other, _ := newTestWindow(t)
	tracksState := app.AppState{Screen: app.ScreenTracks, Library: app.LibraryState{Tracks: tracks}}
	if err := other.Render(tracksState); err != nil {
		t.Fatal(err)
	}
	press := image.Pt(30, 120)
	got = swipePage(t, other, press, press.Add(image.Pt(0, -30)))
	if scroll, ok := got.(app.TrackListScrolledTo); !ok || scroll.Offset != 1 {
		t.Fatalf("swipe on Tracks screen = %#v, want existing content scroll to offset 1", got)
	}
}

func swipePage(t *testing.T, w *Window, start, end image.Point) app.Event {
	t.Helper()
	if got := w.pointerEvent(logicalMouseEvent(start, mouse.DirPress)); got != nil {
		t.Fatalf("swipe press emitted %#v", got)
	}
	got := w.pointerEvent(logicalMouseEvent(end, mouse.DirNone))
	if release := w.pointerEvent(logicalMouseEvent(end, mouse.DirRelease)); release != nil {
		if got != nil {
			t.Fatalf("swipe emitted on both move and release: move=%#v release=%#v", got, release)
		}
		got = release
	}
	return got
}
