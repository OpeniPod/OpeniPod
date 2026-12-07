package desktop

import (
	"context"
	"image"
	"testing"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"golang.org/x/mobile/event/lifecycle"
	"golang.org/x/mobile/event/mouse"
)

func TestTapUsesRenderedPixelAtSmallSize(t *testing.T) {
	window, native := newTestWindow(t)
	state := app.AppState{Screen: app.ScreenHome}
	if err := window.Render(state); err != nil {
		t.Fatal(err)
	}
	if err := window.resize(image.Pt(120, 160)); err != nil {
		t.Fatal(err)
	}
	receive(t, native.frames)
	frame := receive(t, native.frames)
	if frame.RGBAAt(8, 100) == frame.RGBAAt(8, 99) || frame.RGBAAt(8, 100) != frame.RGBAAt(8, 101) {
		t.Fatal("expected the first visible row to start at y=100")
	}

	// The center of destination pixel (8, 100) maps to logical pixel (17, 201).
	// That is the visible top edge of the first Home control. Mapping the
	// destination edge instead would produce y=200 and miss it.
	press := mouse.Event{X: 8, Y: 100, Button: mouse.ButtonLeft, Direction: mouse.DirPress}
	if got := window.pointerEvent(press); got != nil {
		t.Fatalf("press emitted %#v before release", got)
	}
	press.Direction = mouse.DirRelease
	want := app.ItemActivated{Screen: app.ScreenHome, Index: app.HomeLibrary}
	if got := window.pointerEvent(press); got != want {
		t.Fatalf("tap at visible edge = %#v, want %#v", got, want)
	}
}

func TestTapNeedsMatchingPressAndRelease(t *testing.T) {
	window, _ := newTestWindow(t)
	if err := window.Render(app.AppState{Screen: app.ScreenSettings}); err != nil {
		t.Fatal(err)
	}
	first := logicalMouseEvent(image.Pt(50, 55), mouse.DirRelease)
	if got := window.pointerEvent(first); got != nil {
		t.Fatalf("unpaired release activated %#v", got)
	}

	press := logicalMouseEvent(image.Pt(50, 55), mouse.DirPress)
	window.pointerEvent(press)
	if got := window.pointerEvent(logicalMouseEvent(image.Pt(50, 110), mouse.DirRelease)); got != nil {
		t.Fatalf("release on another control activated %#v", got)
	}
}

func TestTapCancelsAfterDragEvenWhenPointerReturns(t *testing.T) {
	window, _ := newTestWindow(t)
	if err := window.Render(app.AppState{Screen: app.ScreenSettings}); err != nil {
		t.Fatal(err)
	}
	window.pointerEvent(logicalMouseEvent(image.Pt(50, 55), mouse.DirPress))
	window.pointerEvent(logicalMouseEvent(image.Pt(70, 55), mouse.DirNone))
	window.pointerEvent(logicalMouseEvent(image.Pt(50, 55), mouse.DirNone))
	if got := window.pointerEvent(logicalMouseEvent(image.Pt(50, 55), mouse.DirRelease)); got != nil {
		t.Fatalf("drag back to the pressed control activated %#v", got)
	}
}

func TestTapSurvivesRepaintAndAllowsSmallPointerJitter(t *testing.T) {
	window, _ := newTestWindow(t)
	state := app.AppState{Screen: app.ScreenHome}
	if err := window.Render(state); err != nil {
		t.Fatal(err)
	}
	want := app.ItemActivated{Screen: app.ScreenHome, Index: app.HomeLibrary}
	press := clickControl(t, state, want, window.size)
	window.pointerEvent(press)
	if err := window.Render(state); err != nil {
		t.Fatal(err)
	}
	want := app.ItemActivated{Screen: app.ScreenHome, Index: 0}
	if got := window.pointerEvent(logicalMouseEvent(image.Pt(53, 57), mouse.DirRelease)); got != want {
		t.Fatalf("tap after repaint and small jitter = %#v, want %#v", got, want)
	}
}

func TestResizeCancelsPendingTap(t *testing.T) {
	window, _ := newTestWindow(t)
	if err := window.Render(app.AppState{Screen: app.ScreenSettings}); err != nil {
		t.Fatal(err)
	}
	window.pointerEvent(logicalMouseEvent(image.Pt(50, 55), mouse.DirPress))
	if err := window.resize(image.Pt(480, 640)); err != nil {
		t.Fatal(err)
	}
	if got := window.pointerEvent(logicalMouseEvent(image.Pt(100, 110), mouse.DirRelease)); got != nil {
		t.Fatalf("tap after resize activated %#v", got)
	}
}

func TestFocusLossCancelsPendingTap(t *testing.T) {
	window, native := newTestWindow(t)
	if err := window.Render(app.AppState{Screen: app.ScreenSettings}); err != nil {
		t.Fatal(err)
	}
	press := logicalMouseEvent(image.Pt(50, 55), mouse.DirPress)
	release := press
	release.Direction = mouse.DirRelease
	native.Send(press)
	native.Send(lifecycle.Event{From: lifecycle.StageFocused, To: lifecycle.StageVisible})
	native.Send(release)
	native.Send(lifecycle.Event{From: lifecycle.StageVisible, To: lifecycle.StageDead})
	events := make(chan app.Event, 2)
	if err := window.Run(context.Background(), events); err != nil {
		t.Fatal(err)
	}
	if got := receive(t, events); got != (app.QuitRequested{}) {
		t.Fatalf("event after focus loss = %#v, want quit only", got)
	}
	select {
	case got := <-events:
		t.Fatalf("unexpected event after focus loss: %#v", got)
	default:
	}
}

func TestTrackListSwipeScrollsRows(t *testing.T) {
	window, _ := newTestWindow(t)
	tracks := make([]music.Track, 20)
	for i := range tracks {
		tracks[i] = music.Track{ID: music.TrackID(fmt.Sprintf("track-%d", i))}
	}
	state := app.AppState{Screen: app.ScreenTracks, Library: app.LibraryState{Tracks: tracks}}
	if err := window.Render(state); err != nil {
		t.Fatal(err)
	}
	start := image.Pt(50, 121)
	end := image.Pt(50, 50)
	window.pointerEvent(logicalMouseEvent(start, mouse.DirPress))
	window.pointerEvent(logicalMouseEvent(end, mouse.DirNone))
	press := *window.press
	if got := window.pointerEvent(logicalMouseEvent(end, mouse.DirRelease)); got != (app.TrackListScrolled{Delta: 2, VisibleRows: 6}) {
		t.Fatalf("upward track-list swipe = %#v, want two rows down; press=%+v rows=%+v", got, press, window.controls)
	}
}

func logicalMouseEvent(point image.Point, direction mouse.Direction) mouse.Event {
	button := mouse.ButtonLeft
	if direction == mouse.DirNone {
		button = mouse.ButtonNone
	}
	return mouse.Event{X: float32(point.X), Y: float32(point.Y),
		Button: button, Direction: direction}
}
