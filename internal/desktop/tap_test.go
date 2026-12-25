package desktop

import (
	"context"
	"fmt"
	"image"
	"testing"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/music"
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
	want := app.ItemActivated{Screen: app.ScreenHome, Index: app.HomeLibrary}
	var top int
	for _, control := range window.controls {
		if control.Event == want {
			top = control.Bounds.Min.Y / 2
			break
		}
	}
	if top == 0 {
		t.Fatal("missing Home library control")
	}
	if frame.RGBAAt(16, top) == frame.RGBAAt(16, top-1) || frame.RGBAAt(16, top) != frame.RGBAAt(16, top+1) {
		t.Fatalf("expected the first visible row to start at y=%d", top)
	}

	press := mouse.Event{X: 16, Y: float32(top), Button: mouse.ButtonLeft, Direction: mouse.DirPress}
	if got := window.pointerEvent(press); got != nil {
		t.Fatalf("press emitted %#v before release", got)
	}
	press.Direction = mouse.DirRelease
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

func TestBackButtonClicksAndHoversAcrossItsFullBounds(t *testing.T) {
	window, _ := newTestWindow(t)
	want := app.BackPressed{}
	for _, screen := range []app.Screen{app.ScreenTracks, app.ScreenNowPlaying, app.ScreenSettings} {
		if err := window.Render(app.AppState{Screen: screen}); err != nil {
			t.Fatal(err)
		}
		var bounds image.Rectangle
		for _, control := range window.controls {
			if control.Event == want {
				bounds = control.Bounds
			}
		}
		if bounds.Size() != image.Pt(40, 40) {
			t.Fatalf("screen %v back target = %v, want 40 × 40", screen, bounds)
		}
		corner := bounds.Max.Sub(image.Pt(1, 1))
		if got := window.pointerEvent(logicalMouseEvent(corner, mouse.DirNone)); got != (app.FrameRequested{}) {
			t.Fatalf("entering back target did not request a redraw: %v", got)
		}
		if got := window.pointerEvent(logicalMouseEvent(bounds.Min, mouse.DirNone)); got != nil {
			t.Fatalf("moving within target requested another redraw: %v", got)
		}
		window.pointerEvent(logicalMouseEvent(corner, mouse.DirPress))
		if got := window.pointerEvent(logicalMouseEvent(corner, mouse.DirRelease)); got != want {
			t.Fatalf("back target corner click = %v, want %v", got, want)
		}
		if got := window.pointerLeft(); got != (app.FrameRequested{}) {
			t.Fatalf("leaving the window did not request a redraw: %v", got)
		}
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
	press.X += 3
	press.Y += 2
	press.Direction = mouse.DirRelease
	if got := window.pointerEvent(press); got != want {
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
	if got := window.pointerEvent(logicalMouseEvent(end, mouse.DirNone)); got != (app.TrackListScrolledTo{Offset: 2, VisibleRows: 6, TrackCount: 20}) {
		t.Fatalf("upward track-list swipe = %#v, want live absolute offset two", got)
	}
	if got := window.pointerEvent(logicalMouseEvent(end, mouse.DirRelease)); got != nil {
		t.Fatalf("swipe release duplicated scroll: %#v", got)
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

func TestSleepEditorBackDoesNotHoverNowPlayingBackButton(t *testing.T) {
	window, _ := newTestWindow(t)
	state := app.AppState{Screen: app.ScreenNowPlaying}
	if err := window.Render(state); err != nil {
		t.Fatal(err)
	}
	back := app.BackPressed{}
	main := clickControl(t, state, back, window.size)
	if got := window.pointerEvent(logicalMouseEvent(image.Pt(int(main.X), int(main.Y)), mouse.DirNone)); got != (app.FrameRequested{}) {
		t.Fatalf("main Back hover = %v", got)
	}
	state.TrackOptions = app.TrackOptionsMenu
	state.SleepEditor.Open = true
	if err := window.Render(state); err != nil {
		t.Fatal(err)
	}
	popup := clickControl(t, state, back, window.size)
	motion := logicalMouseEvent(image.Pt(int(popup.X), int(popup.Y)), mouse.DirNone)
	if got := window.pointerEvent(motion); got != nil {
		t.Fatalf("Sleep Timer Back hover requested a Now Playing redraw: %v", got)
	}
	if deadline := window.NextFrameDeadline(); !deadline.IsZero() {
		t.Fatalf("main Back hover remained active behind Sleep Timer: %v", deadline)
	}
	window.pointerEvent(popup)
	popup.Direction = mouse.DirRelease
	if got := window.pointerEvent(popup); got != back {
		t.Fatalf("Sleep Timer Back click = %v, want %v", got, back)
	}
}
