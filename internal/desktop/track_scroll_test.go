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
