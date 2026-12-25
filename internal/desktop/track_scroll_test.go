package desktop

import (
	"fmt"
	"image"
	"testing"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/music"
	"github.com/OpeniPod/OpeniPod/internal/ui"
	"golang.org/x/mobile/event/mouse"
)

func TestTrackScrollbarAndWheelReachLastTrackWithoutPlaying(t *testing.T) {
	w, _ := newTestWindow(t)
	tracks := make([]music.Track, 53)
	for i := range tracks {
		tracks[i] = music.Track{ID: music.TrackID(fmt.Sprint(i)), Title: fmt.Sprintf("Track %d", i)}
	}
	s := app.AppState{Screen: app.ScreenTracks, Settings: app.DefaultSettings(), Library: app.LibraryState{Tracks: tracks},
		Player: app.PlayerState{Track: tracks[0], HasTrack: true, Status: app.StatusPaused}}
	initialPlayer := s.Player
	render := func() {
		t.Helper()
		if err := w.Render(s); err != nil {
			t.Fatal(err)
		}
	}
	apply := func(event app.Event) {
		t.Helper()
		if event == nil {
			t.Fatal("scroll produced no event")
		}
		next, effects := app.Reduce(s, event)
		if len(effects) != 0 || next.Player != initialPlayer {
			t.Fatal("scrolling started or interrupted playback")
		}
		s = next
		render()
	}
	render()
	wheel := mouse.Event{X: 100, Y: 80, Button: mouse.ButtonWheelDown, Direction: mouse.DirStep}
	apply(w.pointerEvent(wheel))
	if s.Navigation.TrackScrollOffset != 1 {
		t.Fatalf("wheel did not move viewport immediately: %+v", s.Navigation)
	}
	var rail ui.Control
	for _, c := range w.controls {
		if _, ok := c.Event.(app.TrackListScrolledTo); ok {
			rail = c
			break
		}
	}
	if rail.Bounds.Empty() {
		t.Fatal("53-track library has no scrollbar")
	}
	marker := rail.Event.(app.TrackListScrolledTo)
	thumb := ui.TrackScrollbarThumb(rail.Bounds, marker.Offset, marker.VisibleRows, marker.TrackCount)
	start := thumb.Min.Add(image.Pt(thumb.Dx()/2, thumb.Dy()/2))
	if got := w.pointerEvent(logicalMouseEvent(start, mouse.DirPress)); got != nil {
		t.Fatalf("grabbing thumb jumped: %v", got)
	}
	middle := image.Pt(start.X, (rail.Bounds.Min.Y+rail.Bounds.Max.Y)/2)
	apply(w.pointerEvent(logicalMouseEvent(middle, mouse.DirNone)))
	if s.Navigation.TrackScrollOffset < 10 || s.Navigation.TrackScrollOffset > 40 {
		t.Fatal("thumb drag did not update live")
	}
	end := image.Pt(start.X, rail.Bounds.Max.Y-1)
	apply(w.pointerEvent(logicalMouseEvent(end, mouse.DirNone)))
	if got := w.pointerEvent(logicalMouseEvent(end, mouse.DirRelease)); got != nil {
		t.Fatalf("release duplicated scroll: %v", got)
	}
	if s.Navigation.TrackScrollOffset != len(tracks)-marker.VisibleRows {
		t.Fatalf("bottom offset = %d", s.Navigation.TrackScrollOffset)
	}
	var last ui.Control
	for _, c := range w.controls {
		if row, ok := c.Event.(app.ItemActivated); ok && row.TrackID == tracks[52].ID {
			last = c
		}
	}
	if last.Bounds.Empty() {
		t.Fatal("last track is unreachable")
	}
	pt := last.Bounds.Min.Add(image.Pt(20, 10))
	w.pointerEvent(logicalMouseEvent(pt, mouse.DirPress))
	clicked := w.pointerEvent(logicalMouseEvent(pt, mouse.DirRelease))
	next, effects := app.Reduce(s, clicked)
	if next.Player.Track.ID != tracks[52].ID || next.Player.Status != app.StatusStarting || len(effects) != 1 {
		t.Fatal("last track could not be activated after scrolling")
	}
	if got := w.pointerEvent(mouse.Event{X: 100, Y: 10, Button: mouse.ButtonWheelDown, Direction: mouse.DirStep}); got != nil {
		t.Fatal("wheel over header scrolled the list")
	}
}

func TestTrackScrollbarCancelsAfterLibraryRefresh(t *testing.T) {
	w, _ := newTestWindow(t)
	s := app.AppState{Screen: app.ScreenTracks, Library: app.LibraryState{Tracks: make([]music.Track, 53)}}
	if err := w.Render(s); err != nil {
		t.Fatal(err)
	}
	var rail ui.Control
	for _, c := range w.controls {
		if _, ok := c.Event.(app.TrackListScrolledTo); ok {
			rail = c
			break
		}
	}
	start := rail.Bounds.Min.Add(image.Pt(5, 5))
	w.pointerEvent(logicalMouseEvent(start, mouse.DirPress))
	s.Library.Tracks = s.Library.Tracks[:2]
	if err := w.Render(s); err != nil {
		t.Fatal(err)
	}
	if got := w.pointerEvent(logicalMouseEvent(start.Add(image.Pt(0, 100)), mouse.DirNone)); got != nil {
		t.Fatalf("stale scrollbar drag survived refresh: %v", got)
	}
}

func TestGrabbingScrollbarPreservesPositionInLargeLibrary(t *testing.T) {
	marker := app.TrackListScrolledTo{Offset: 1234, VisibleRows: 6, TrackCount: 10000}
	rail := image.Rect(214, 35, 232, 262)
	w := &Window{size: image.Pt(240, 320), logicalSize: image.Pt(240, 320),
		frame: image.NewRGBA(image.Rect(0, 0, 240, 320)), controls: []ui.Control{{Bounds: rail, Event: marker}}}
	thumb := ui.TrackScrollbarThumb(rail, marker.Offset, marker.VisibleRows, marker.TrackCount)
	point := thumb.Min.Add(image.Pt(thumb.Dx()/2, thumb.Dy()/2))
	if got := w.pointerEvent(logicalMouseEvent(point, mouse.DirPress)); got != nil {
		t.Fatalf("grabbing a quantized thumb changed its position: %v", got)
	}
	if got := w.pointerEvent(logicalMouseEvent(point, mouse.DirRelease)); got != nil {
		t.Fatalf("releasing an unmoved thumb changed its position: %v", got)
	}
}

func TestTrackContentDragScrollsLiveAndCanReverse(t *testing.T) {
	w, _ := newTestWindow(t)
	tracks := make([]music.Track, 53)
	for i := range tracks {
		tracks[i] = music.Track{ID: music.TrackID(fmt.Sprint(i)), Title: fmt.Sprintf("Track %d", i)}
	}
	s := app.AppState{Screen: app.ScreenTracks, Settings: app.DefaultSettings(), Library: app.LibraryState{Tracks: tracks}}
	if err := w.Render(s); err != nil {
		t.Fatal(err)
	}
	var row ui.Control
	for _, control := range w.controls {
		if item, ok := control.Event.(app.ItemActivated); ok && item.Screen == app.ScreenTracks && item.Index == 3 {
			row = control
			break
		}
	}
	if row.Bounds.Empty() {
		t.Fatal("first track row missing")
	}
	start := row.Bounds.Min.Add(image.Pt(20, row.Bounds.Dy()/2))
	w.pointerEvent(logicalMouseEvent(start, mouse.DirPress))
	stride := 0
	for _, control := range w.controls {
		if item, ok := control.Event.(app.ItemActivated); ok && item.Screen == app.ScreenTracks && item.Index != 3 {
			if difference := abs(control.Bounds.Min.Y - row.Bounds.Min.Y); difference > 0 &&
				(stride == 0 || difference < stride) {
				stride = difference
			}
		}
	}
	if stride == 0 {
		stride = row.Bounds.Dy()
	}
	move := func(y int) app.Event {
		t.Helper()
		event := w.pointerEvent(logicalMouseEvent(start.Add(image.Pt(0, y)), mouse.DirNone))
		if event != nil {
			next, effects := app.Reduce(s, event)
			if len(effects) != 0 || next.Player != s.Player {
				t.Fatal("drag changed playback")
			}
			s = next
			if err := w.Render(s); err != nil {
				t.Fatal(err)
			}
		}
		return event
	}
	first := move(-stride * 3)
	if scrolled, ok := first.(app.TrackListScrolledTo); !ok || scrolled.Offset != 3 {
		t.Fatalf("first drag update = %#v, want absolute offset 3; press=%+v", first, w.press)
	}
	back := move(-dragTolerance - 1)
	if scrolled, ok := back.(app.TrackListScrolledTo); !ok || scrolled.Offset != 1 {
		t.Fatalf("reverse drag update = %#v, want absolute offset 1", back)
	}
	origin := move(0)
	if scrolled, ok := origin.(app.TrackListScrolledTo); !ok || scrolled.Offset != 0 {
		t.Fatalf("return to origin = %#v, want absolute offset 0", origin)
	}
	if got := w.pointerEvent(logicalMouseEvent(start, mouse.DirRelease)); got != nil {
		t.Fatalf("release duplicated final scroll: %#v", got)
	}
}

func TestTrackContentDragReleaseAndClickSemantics(t *testing.T) {
	newList := func(count int) (*Window, app.AppState, ui.Control) {
		t.Helper()
		w, _ := newTestWindow(t)
		tracks := make([]music.Track, count)
		for i := range tracks {
			tracks[i] = music.Track{ID: music.TrackID(fmt.Sprint(i)), Title: fmt.Sprintf("Track %d", i)}
		}
		s := app.AppState{Screen: app.ScreenTracks, Settings: app.DefaultSettings(), Library: app.LibraryState{Tracks: tracks}}
		if err := w.Render(s); err != nil {
			t.Fatal(err)
		}
		for _, control := range w.controls {
			if row, ok := control.Event.(app.ItemActivated); ok && row.Screen == app.ScreenTracks && row.Index == 0 {
				return w, s, control
			}
		}
		t.Fatal("first track row missing")
		return nil, app.AppState{}, ui.Control{}
	}
	w, _, row := newList(53)
	start := row.Bounds.Min.Add(image.Pt(20, row.Bounds.Dy()/2))
	w.pointerEvent(logicalMouseEvent(start, mouse.DirPress))
	got := w.pointerEvent(logicalMouseEvent(start.Add(image.Pt(0, -25)), mouse.DirRelease))
	if scrolled, ok := got.(app.TrackListScrolledTo); !ok || scrolled.Offset != 1 {
		t.Fatalf("release-only movement = %#v, want offset 1", got)
	}
	w, _, row = newList(53)
	start = row.Bounds.Min.Add(image.Pt(20, row.Bounds.Dy()/2))
	w.pointerEvent(logicalMouseEvent(start, mouse.DirPress))
	if got := w.pointerEvent(logicalMouseEvent(start, mouse.DirRelease)); got != row.Event {
		t.Fatalf("stationary click = %#v, want row activation %#v", got, row.Event)
	}
	w, _, row = newList(2)
	start = row.Bounds.Min.Add(image.Pt(20, row.Bounds.Dy()/2))
	w.pointerEvent(logicalMouseEvent(start, mouse.DirPress))
	if got := w.pointerEvent(logicalMouseEvent(start.Add(image.Pt(0, -40)), mouse.DirNone)); got != nil {
		t.Fatalf("non-scrollable list moved: %#v", got)
	}
	if got := w.pointerEvent(logicalMouseEvent(start.Add(image.Pt(0, -40)), mouse.DirRelease)); got != nil {
		t.Fatalf("non-scrollable drag activated row: %#v", got)
	}
}

func TestTrackContentDragCancelsOnRefreshOrHorizontalMove(t *testing.T) {
	makeWindow := func() (*Window, ui.Control) {
		t.Helper()
		w, _ := newTestWindow(t)
		tracks := make([]music.Track, 53)
		for i := range tracks {
			tracks[i] = music.Track{ID: music.TrackID(fmt.Sprint(i)), Title: fmt.Sprintf("Track %d", i)}
		}
		if err := w.Render(app.AppState{Screen: app.ScreenTracks, Library: app.LibraryState{Tracks: tracks}}); err != nil {
			t.Fatal(err)
		}
		for _, control := range w.controls {
			if row, ok := control.Event.(app.ItemActivated); ok && row.Screen == app.ScreenTracks && row.Index == 0 {
				return w, control
			}
		}
		t.Fatal("first track row missing")
		return nil, ui.Control{}
	}
	w, row := makeWindow()
	start := row.Bounds.Min.Add(image.Pt(20, row.Bounds.Dy()/2))
	w.pointerEvent(logicalMouseEvent(start, mouse.DirPress))
	tracks := make([]music.Track, 53)
	for i := range tracks {
		tracks[i] = music.Track{ID: music.TrackID(fmt.Sprintf("new-%d", i))}
	}
	if err := w.Render(app.AppState{Screen: app.ScreenTracks, Library: app.LibraryState{Tracks: tracks}}); err != nil {
		t.Fatal(err)
	}
	if got := w.pointerEvent(logicalMouseEvent(start.Add(image.Pt(0, -25)), mouse.DirNone)); got != nil {
		t.Fatalf("stale drag emitted event: %#v", got)
	}
	if got := w.pointerEvent(logicalMouseEvent(start.Add(image.Pt(0, -25)), mouse.DirRelease)); got != nil {
		t.Fatalf("stale drag release emitted event: %#v", got)
	}

	w, row = makeWindow()
	start = row.Bounds.Min.Add(image.Pt(20, row.Bounds.Dy()/2))
	w.pointerEvent(logicalMouseEvent(start, mouse.DirPress))
	if got := w.pointerEvent(logicalMouseEvent(start.Add(image.Pt(20, 2)), mouse.DirNone)); got != nil {
		t.Fatalf("horizontal movement scrolled: %#v", got)
	}
	if w.press != nil {
		t.Fatal("horizontal movement retained the row press")
	}
	if got := w.pointerEvent(logicalMouseEvent(start, mouse.DirRelease)); got != nil {
		t.Fatalf("horizontal movement activated row after returning: %#v", got)
	}
}

func TestSettingsIgnoreWheelScrolling(t *testing.T) {
	w, _ := newTestWindow(t)
	if err := w.Render(app.AppState{Screen: app.ScreenSettings, ThemesEnabled: true}); err != nil {
		t.Fatal(err)
	}
	if event := w.pointerEvent(mouse.Event{X: 120, Y: 80, Button: mouse.ButtonWheelDown, Direction: mouse.DirStep}); event != nil {
		t.Fatalf("mouse wheel generated a Settings event: %v", event)
	}
	if event := w.scrollEvent(1); event != nil {
		t.Fatalf("Wayland scroll generated a Settings event: %v", event)
	}
}

func homeRail(t *testing.T, w *Window) ui.Control {
	t.Helper()
	var rail ui.Control
	for _, control := range w.controls {
		if _, ok := control.Event.(app.HomeListScrolledTo); ok {
			rail = control
			break
		}
	}
	if rail.Bounds.Empty() || rail.Bounds.Dx() < 12 {
		t.Fatalf("Home thumb hit area is too small: %v", rail.Bounds)
	}
	return rail
}

func TestHomeThumbMovesBetweenRows(t *testing.T) {
	w, native := newTestWindow(t)
	s := app.AppState{Screen: app.ScreenHome, Settings: app.DefaultSettings()}
	if err := w.Render(s); err != nil {
		t.Fatal(err)
	}
	rail := homeRail(t, w)
	marker := rail.Event.(app.HomeListScrolledTo)
	thumb := ui.TrackScrollbarThumb(rail.Bounds, marker.Offset, marker.VisibleRows, marker.ItemCount)
	start := image.Pt(rail.Bounds.Min.X+rail.Bounds.Dx()/2, thumb.Min.Y+thumb.Dy()/2)
	if got := w.pointerEvent(logicalMouseEvent(start, mouse.DirPress)); got != nil {
		t.Fatalf("grabbing Home thumb jumped: %v", got)
	}
	before := receive(t, native.frames)
	if got := w.pointerEvent(logicalMouseEvent(start.Add(image.Pt(0, 2)), mouse.DirNone)); got != (app.FrameRequested{}) {
		t.Fatalf("partial row drag = %#v", got)
	}
	if got := w.pointerEvent(logicalMouseEvent(start.Add(image.Pt(0, 5)), mouse.DirNone)); got != nil {
		t.Fatalf("queued an extra frame for the same row: %#v", got)
	}
	if err := w.Render(s); err != nil {
		t.Fatal(err)
	}
	after := receive(t, native.frames)
	x, y := ui.ScreenWidth-5, rail.Bounds.Min.Y+2
	if before.RGBAAt(x, y) == after.RGBAAt(x, y) || before.RGBAAt(x, y) != after.RGBAAt(x, y+5) {
		t.Fatal("thumb did not follow the latest pointer position")
	}
	if got := w.pointerEvent(logicalMouseEvent(start.Add(image.Pt(0, 5)), mouse.DirRelease)); got != (app.FrameRequested{}) {
		t.Fatalf("expected a redraw to snap back, got %#v", got)
	}
	if err := w.Render(s); err != nil {
		t.Fatal(err)
	}
	if afterRelease := receive(t, native.frames); afterRelease.RGBAAt(x, y) != before.RGBAAt(x, y) {
		t.Fatal("thumb stayed between rows after release")
	}
}

func TestHomeThumbAndWheelScrollWithoutLeavingHome(t *testing.T) {
	w, _ := newTestWindow(t)
	s := app.AppState{Screen: app.ScreenHome, Settings: app.DefaultSettings()}
	if err := w.Render(s); err != nil {
		t.Fatal(err)
	}
	rail := homeRail(t, w)
	marker := rail.Event.(app.HomeListScrolledTo)
	thumb := ui.TrackScrollbarThumb(rail.Bounds, marker.Offset, marker.VisibleRows, marker.ItemCount)
	start := image.Pt(rail.Bounds.Min.X+rail.Bounds.Dx()/2, thumb.Min.Y+thumb.Dy()/2)
	end := image.Pt(start.X, rail.Bounds.Max.Y-thumb.Dy()/2)
	if got := w.pointerEvent(logicalMouseEvent(start, mouse.DirPress)); got != nil {
		t.Fatalf("grabbing Home thumb jumped: %v", got)
	}
	got := w.pointerEvent(logicalMouseEvent(end, mouse.DirNone))
	scrolled, ok := got.(app.HomeListScrolledTo)
	wantOffset := marker.ItemCount - marker.VisibleRows
	if !ok || scrolled.Offset != wantOffset {
		t.Fatalf("Home thumb drag = %#v, want offset %d", got, wantOffset)
	}
	s, _ = app.Reduce(s, scrolled)
	if s.Navigation.HomeScrollOffset != wantOffset || s.Navigation.HomeIndex != app.HomeFavorites {
		t.Fatalf("Home thumb did not reveal the last menu rows: %+v", s.Navigation)
	}
	if err := w.Render(s); err != nil {
		t.Fatal(err)
	}
	if got := w.pointerEvent(logicalMouseEvent(end, mouse.DirRelease)); got != nil {
		t.Fatalf("thumb release duplicated scroll: %v", got)
	}
	row := w.controls[0].Bounds
	for _, control := range w.controls {
		if item, ok := control.Event.(app.ItemActivated); ok && item.Screen == app.ScreenHome {
			row = control.Bounds
			break
		}
	}
	wheel := mouse.Event{X: float32(row.Min.X + 20), Y: float32(row.Min.Y + row.Dy()/2), Button: mouse.ButtonWheelDown, Direction: mouse.DirStep}
	event, ok := w.pointerEvent(wheel).(app.Scroll)
	if !ok || event.VisibleRows != marker.VisibleRows {
		t.Fatalf("Home mouse wheel = %#v, want visible row count %d", event, marker.VisibleRows)
	}
}

func TestHomeVerticalSwipeScrollsRowsWithoutActivating(t *testing.T) {
	w, _ := newTestWindow(t)
	s := app.AppState{Screen: app.ScreenHome, Settings: app.DefaultSettings()}
	if err := w.Render(s); err != nil {
		t.Fatal(err)
	}
	var row ui.Control
	for _, control := range w.controls {
		if item, ok := control.Event.(app.ItemActivated); ok && item.Screen == app.ScreenHome && item.Index == app.HomeLibrary {
			row = control
			break
		}
	}
	if row.Bounds.Empty() {
		t.Fatal("Home Library row is missing")
	}
	start := row.Bounds.Min.Add(image.Pt(30, row.Bounds.Dy()/2))
	if got := w.pointerEvent(logicalMouseEvent(start, mouse.DirPress)); got != nil {
		t.Fatalf("Home row press produced an event: %v", got)
	}
	got := w.pointerEvent(logicalMouseEvent(start.Add(image.Pt(0, -80)), mouse.DirNone))
	marker, ok := got.(app.HomeListScrolledTo)
	if !ok || marker.Offset != 2 {
		t.Fatalf("Home vertical swipe = %#v, want offset 2", got)
	}
	s, _ = app.Reduce(s, marker)
	if s.Screen != app.ScreenHome || s.Navigation.HomeScrollOffset != 2 || s.Navigation.HomeIndex != app.HomeAlbums {
		t.Fatalf("Home swipe changed the wrong state: screen=%v navigation=%+v", s.Screen, s.Navigation)
	}
	if got := w.pointerEvent(logicalMouseEvent(start.Add(image.Pt(0, -80)), mouse.DirRelease)); got != nil {
		t.Fatalf("swipe release activated a menu row: %#v", got)
	}
}
