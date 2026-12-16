package desktop

import (
	"image"
	"testing"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/music"
	"github.com/OpeniPod/OpeniPod/internal/ui"
	"golang.org/x/mobile/event/key"
	"golang.org/x/mobile/event/mouse"
)

func TestLibraryQueueButtonTapIsSeparateFromFavoriteAndSwipe(t *testing.T) {
	w, _ := newTestWindow(t)
	tracks := make([]music.Track, 40)
	for i := range tracks {
		tracks[i] = music.Track{ID: music.TrackID(string(rune('a' + i))), Title: "Track"}
	}
	state := app.AppState{Screen: app.ScreenTracks, Library: app.LibraryState{Tracks: tracks}}
	if err := w.Render(state); err != nil {
		t.Fatal(err)
	}

	queued := app.TrackQueued{TrackID: tracks[0].ID}
	press := clickControl(t, state, queued, w.size)
	if got := w.pointerEvent(press); got != nil {
		t.Fatalf("queue press emitted %#v before release", got)
	}
	press.Direction = mouse.DirRelease
	if got := w.pointerEvent(press); got != queued {
		t.Fatalf("queue button tap = %#v, want %#v", got, queued)
	}

	var row ui.Control
	for _, control := range w.controls {
		if event, ok := control.Event.(app.ItemActivated); ok && event.Screen == app.ScreenTracks && event.Index == 0 {
			row = control
			break
		}
	}
	if row.Bounds.Empty() {
		t.Fatal("first library row has no activation area")
	}
	start := row.Bounds.Min.Add(image.Pt(row.Bounds.Dx()/2, row.Bounds.Dy()/2))
	press = logicalMouseEvent(start, mouse.DirPress)
	if got := w.pointerEvent(press); got != nil {
		t.Fatalf("row press emitted %#v", got)
	}
	moved := logicalMouseEvent(start.Add(image.Pt(0, -70)), mouse.DirNone)
	if got := w.pointerEvent(moved); got != nil {
		if _, ok := got.(app.TrackListScrolledTo); !ok {
			t.Fatalf("row swipe emitted %#v, want scroll or no immediate event", got)
		}
	}
	moved.Direction = mouse.DirRelease
	if got := w.pointerEvent(moved); got != nil {
		switch got.(type) {
		case app.TrackQueued, app.ItemActivated:
			t.Fatalf("row swipe activated a button: %#v", got)
		}
	}
}

func TestQueueKeyboardAndPagerMoveTheQueueCursor(t *testing.T) {
	w, _ := newTestWindow(t)
	tracks := make([]music.Track, 20)
	ids := make([]music.TrackID, len(tracks))
	for i := range tracks {
		tracks[i] = music.Track{ID: music.TrackID(string(rune('a' + i))), Title: "Track"}
		ids[i] = tracks[i].ID
	}
	state := app.AppState{
		Screen:   app.ScreenQueue,
		Library:  app.LibraryState{Tracks: tracks},
		Queue:    app.QueueState{TrackIDs: ids},
		Settings: app.DefaultSettings(),
	}
	if err := w.Render(state); err != nil {
		t.Fatal(err)
	}
	apply := func(event app.Event) {
		t.Helper()
		if event == nil {
			t.Fatal("queue navigation produced no event")
		}
		next, effects := app.Reduce(state, event)
		if len(effects) != 0 {
			t.Fatalf("queue navigation caused playback effects: %v", effects)
		}
		state = next
		if err := w.Render(state); err != nil {
			t.Fatal(err)
		}
	}

	apply(w.keyAction(key.Event{Code: key.CodeDownArrow, Direction: key.DirPress}))
	if state.Navigation.QueueIndex != 1 {
		t.Fatalf("Down moved queue cursor to %d, want 1", state.Navigation.QueueIndex)
	}
	layout := func() ui.Control {
		for _, control := range w.controls {
			if control.Event == (app.Scroll{Delta: 4}) {
				return control
			}
		}
		return ui.Control{}
	}()
	if layout.Bounds.Empty() {
		t.Fatal("queue is missing a next-page control")
	}
	press := logicalMouseEvent(layout.Bounds.Min.Add(image.Pt(layout.Bounds.Dx()/2, layout.Bounds.Dy()/2)), mouse.DirPress)
	if got := w.pointerEvent(press); got != nil {
		t.Fatalf("pager press emitted %#v before release", got)
	}
	press.Direction = mouse.DirRelease
	apply(w.pointerEvent(press))
	if state.Navigation.QueueIndex != 5 {
		t.Fatalf("next-page click moved queue cursor to %d, want 5", state.Navigation.QueueIndex)
	}
}
