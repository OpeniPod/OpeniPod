package desktop

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/music"
	"github.com/OpeniPod/OpeniPod/internal/ui"
	"golang.org/x/exp/shiny/screen"
	"golang.org/x/mobile/event/key"
	"golang.org/x/mobile/event/lifecycle"
	"golang.org/x/mobile/event/mouse"
	"golang.org/x/mobile/event/paint"
	"golang.org/x/mobile/event/size"
)

// Only the driver boundary is replaced: tests exercise actual display rendering
// and window input without requiring an X server or an audio device in CI.
type testNative struct {
	screen.Window
	events  chan interface{}
	frames  chan *image.RGBA
	pending *image.RGBA
	waiting chan struct{}
}

func (n *testNative) Send(event interface{}) { n.events <- event }
func (n *testNative) NextEvent() interface{} {
	select {
	case n.waiting <- struct{}{}:
	default:
	}
	return <-n.events
}
func (n *testNative) Upload(_ image.Point, buffer screen.Buffer, _ image.Rectangle) {
	n.pending = image.NewRGBA(buffer.Bounds())
	draw.Draw(n.pending, n.pending.Bounds(), buffer.RGBA(), image.Point{}, draw.Src)
}
func (n *testNative) Publish() screen.PublishResult {
	n.frames <- n.pending
	return screen.PublishResult{}
}

type testScreen struct {
	screen.Screen
	err error
}

func (s *testScreen) NewBuffer(size image.Point) (screen.Buffer, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &testBuffer{image: image.NewRGBA(image.Rectangle{Max: size})}, nil
}

type testBuffer struct{ image *image.RGBA }

func (b *testBuffer) Release()                {}
func (b *testBuffer) Size() image.Point       { return b.image.Bounds().Size() }
func (b *testBuffer) Bounds() image.Rectangle { return b.image.Bounds() }
func (b *testBuffer) RGBA() *image.RGBA       { return b.image }

func newTestWindow(t *testing.T) (*Window, *testNative) {
	t.Helper()
	display, err := ui.NewDisplay()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := display.Close(); err != nil {
			t.Error(err)
		}
	})
	native := &testNative{events: make(chan interface{}, 64), frames: make(chan *image.RGBA, 128)}
	return &Window{screen: &testScreen{}, native: native, display: display,
		size: image.Pt(ui.ScreenWidth, ui.ScreenHeight)}, native
}

func receive[T any](t *testing.T, values <-chan T) T {
	t.Helper()
	select {
	case value := <-values:
		return value
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for window")
		var zero T
		return zero
	}
}

func TestWindowPresentsAndRepaintsLatestState(t *testing.T) {
	window, native := newTestWindow(t)
	state := app.AppState{Screen: app.ScreenHome, Settings: app.DefaultSettings()}
	if err := window.Render(state); err != nil {
		t.Fatal(err)
	}
	first := receive(t, native.frames)
	if !bytes.Equal(first.Pix, window.display.Render(state).Pix) {
		t.Fatal("window did not show the existing display renderer's image")
	}
	state.Screen = app.ScreenSettings
	if err := window.Render(state); err != nil {
		t.Fatal(err)
	}
	latest := receive(t, native.frames)
	if bytes.Equal(first.Pix, latest.Pix) {
		t.Fatal("screen change did not update the window")
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- window.Run(ctx, make(chan app.Event)) }()
	native.Send(paint.Event{})
	repainted := receive(t, native.frames)
	cancel()
	if err := receive(t, done); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(latest.Pix, repainted.Pix) {
		t.Fatal("expose did not restore the last frame")
	}
}

func TestNativeSearchKeyboardKeepsScaleAndShrinksResultViewport(t *testing.T) {
	window, _ := newTestWindow(t)
	window.nativeKeyboard = true
	window.size = image.Pt(720, 1280)
	tracks := make([]music.Track, 8)
	for i := range tracks {
		tracks[i] = music.Track{ID: music.TrackID(fmt.Sprintf("track-%d", i)), Title: "Song"}
	}
	state := app.AppState{
		Screen:  app.ScreenSearch,
		Search:  app.SearchState{Results: tracks},
		Library: app.LibraryState{Tracks: tracks},
	}
	if err := window.Render(state); err != nil {
		t.Fatal(err)
	}
	fullCanvas := window.logicalSize
	fullControls := window.controls
	state.Search.Editing = true
	if err := window.Render(state); err != nil {
		t.Fatal(err)
	}
	if err := window.resizeWithScale(image.Pt(720, 640), 1); err != nil {
		t.Fatal(err)
	}
	shortCanvas := window.logicalSize
	if shortCanvas.X != fullCanvas.X {
		t.Fatalf("logical width changed while opening keyboard: %d -> %d", fullCanvas.X, shortCanvas.X)
	}
	if shortCanvas.Y >= fullCanvas.Y {
		t.Fatalf("keyboard did not shorten logical canvas: %v -> %v", fullCanvas, shortCanvas)
	}
	if shortCanvas != image.Pt(240, 213) {
		t.Fatalf("short keyboard canvas = %v, want (240,213)", shortCanvas)
	}
	findSearchField := func(controls []ui.Control) image.Rectangle {
		for _, control := range controls {
			if _, ok := control.Event.(app.SearchFocused); ok {
				return control.Bounds
			}
		}
		t.Fatal("search field has no hit target")
		return image.Rectangle{}
	}
	if got, want := findSearchField(window.controls), findSearchField(fullControls); got != want {
		t.Fatalf("search field hit target changed after resize: %v -> %v", want, got)
	}
	firstResultBounds := func(controls []ui.Control) image.Rectangle {
		for _, control := range controls {
			if activated, ok := control.Event.(app.ItemActivated); ok && activated.Screen == app.ScreenSearch && activated.Index == 0 {
				return control.Bounds
			}
		}
		t.Fatal("first result has no hit target")
		return image.Rectangle{}
	}
	if got, want := firstResultBounds(window.controls), firstResultBounds(fullControls); got != want {
		t.Fatalf("first result hit target changed after resize: %v -> %v", want, got)
	}
	visibleRows := 0
	for _, control := range window.controls {
		if activated, ok := control.Event.(app.ItemActivated); ok && activated.Screen == app.ScreenSearch {
			visibleRows++
			if control.Bounds.Max.Y > shortCanvas.Y {
				t.Errorf("search result hit target extends below viewport: %v, canvas %v", control.Bounds, shortCanvas)
			}
		}
	}
	fullRows := 0
	for _, control := range fullControls {
		if activated, ok := control.Event.(app.ItemActivated); ok && activated.Screen == app.ScreenSearch {
			fullRows++
		}
	}
	if visibleRows >= fullRows {
		t.Fatalf("short viewport kept %d result targets, full viewport had %d", visibleRows, fullRows)
	}
}

func TestWindowResizeFillsSurfaceAndCentersWideContent(t *testing.T) {
	window, native := newTestWindow(t)
	if err := window.Render(app.AppState{}); err != nil {
		t.Fatal(err)
	}
	original := receive(t, native.frames)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- window.Run(ctx, make(chan app.Event)) }()
	native.Send(size.Event{WidthPx: 640, HeightPx: 320})
	resized := receive(t, native.frames)
	cancel()
	if err := receive(t, done); err != nil {
		t.Fatal(err)
	}
	if resized.Bounds() != image.Rect(0, 0, 640, 320) {
		t.Fatalf("resized bounds = %v", resized.Bounds())
	}
	background := resized.RGBAAt(0, 0)
	if resized.RGBAAt(0, 200) != background || resized.RGBAAt(639, 319) != background {
		t.Fatal("resize did not fill the full surface background")
	}
	for y := 0; y < ui.ScreenHeight; y++ {
		for x := 0; x < ui.ScreenWidth; x++ {
			if resized.RGBAAt(x+200, y) != original.RGBAAt(x, y) {
				t.Fatal("wide resize changed the reference-width content")
			}
		}
	}
}

func TestWindowResizeUsesTallCanvasAndPinsBottomControls(t *testing.T) {
	window, native := newTestWindow(t)
	state := app.AppState{Screen: app.ScreenSettings, Player: app.PlayerState{HasTrack: true}}
	if err := window.Render(state); err != nil {
		t.Fatal(err)
	}
	receive(t, native.frames)
	if err := window.resize(image.Pt(720, 1280)); err != nil {
		t.Fatal(err)
	}
	frame := receive(t, native.frames)
	if got, want := window.logicalSize, image.Pt(240, 427); got != want {
		t.Fatalf("tall logical canvas = %v, want %v", got, want)
	}
	if got := frame.Bounds().Size(); got != image.Pt(720, 1280) {
		t.Fatalf("presented surface = %v, want 720x1280", got)
	}
	for _, control := range window.controls {
		if control.Event == (app.NextPressed{}) && control.Bounds.Min.Y != 379 {
			t.Fatalf("transport control top = %d, want 379", control.Bounds.Min.Y)
		}
		if control.Event == (app.VolumeChanged{Delta: 10}) && control.Bounds.Max.Y >= 367 {
			t.Fatalf("volume control overlaps footer: bottom = %d", control.Bounds.Max.Y)
		}
	}
}

func TestWindowInputAndClose(t *testing.T) {
	window, native := newTestWindow(t)
	native.Send(key.Event{Code: key.CodeDownArrow, Direction: key.DirPress})
	native.Send(key.Event{Code: key.CodeReturnEnter, Direction: key.DirPress})
	native.Send(lifecycle.Event{To: lifecycle.StageDead})
	events := make(chan app.Event, 3)
	if err := window.Run(context.Background(), events); err != nil {
		t.Fatal(err)
	}
	for _, want := range []app.Event{app.Scroll{Delta: 1}, app.SelectPressed{}, app.QuitRequested{}} {
		if got := receive(t, events); !reflect.DeepEqual(got, want) {
			t.Fatalf("event = %#v, want %#v", got, want)
		}
	}
}

func TestWindowAttachesVisibleTrackRowsToKeyboardScroll(t *testing.T) {
	window, native := newTestWindow(t)
	tracks := make([]music.Track, 20)
	for i := range tracks {
		tracks[i].ID = music.TrackID(fmt.Sprintf("track-%d", i))
	}
	if err := window.Render(app.AppState{
		Screen:  app.ScreenTracks,
		Library: app.LibraryState{Tracks: tracks},
	}); err != nil {
		t.Fatal(err)
	}
	receive(t, native.frames)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	events := make(chan app.Event, 1)
	go func() { done <- window.Run(ctx, events) }()
	native.Send(key.Event{Code: key.CodeDownArrow, Direction: key.DirPress})
	if got, want := receive(t, events), (app.Scroll{Delta: 1, VisibleRows: 6}); !reflect.DeepEqual(got, want) {
		t.Fatalf("scroll event = %#v, want %#v", got, want)
	}
	cancel()
	if err := receive(t, done); err != nil {
		t.Fatal(err)
	}
}

func TestWindowCancellation(t *testing.T) {
	for _, blockedSend := range []bool{false, true} {
		t.Run(map[bool]string{false: "waiting for native event", true: "waiting for app"}[blockedSend], func(t *testing.T) {
			window, native := newTestWindow(t)
			native.waiting = make(chan struct{}, 1)
			if blockedSend {
				native.Send(key.Event{Code: key.CodeJ, Direction: key.DirPress})
			}
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan error, 1)
			go func() { done <- window.Run(ctx, make(chan app.Event)) }()
			receive(t, native.waiting)
			cancel()
			if err := receive(t, done); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestWindowReportsDriverErrors(t *testing.T) {
	for _, source := range []string{"input", "render", "resize"} {
		t.Run(source, func(t *testing.T) {
			window, native := newTestWindow(t)
			failure := errors.New("driver failure")
			var err error
			switch source {
			case "input":
				native.Send(failure)
				err = window.Run(context.Background(), make(chan app.Event))
			case "render":
				window.screen = &testScreen{err: failure}
				err = window.Render(app.AppState{})
			case "resize":
				if err := window.Render(app.AppState{}); err != nil {
					t.Fatal(err)
				}
				window.screen = &testScreen{err: failure}
				native.Send(size.Event{WidthPx: 480, HeightPx: 640})
				err = window.Run(context.Background(), make(chan app.Event))
			}
			if !errors.Is(err, failure) {
				t.Fatalf("got %v, want driver failure", err)
			}
		})
	}
}

func TestWindowConcurrentRenderingAndResize(t *testing.T) {
	window, native := newTestWindow(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- window.Run(ctx, make(chan app.Event, 64)) }()
	var worker sync.WaitGroup
	worker.Add(1)
	go func() {
		defer worker.Done()
		for i := 0; i < 10; i++ {
			native.Send(size.Event{WidthPx: 240 + i, HeightPx: 320 + i})
			native.Send(paint.Event{})
			native.Send(mouse.Event{X: 30, Y: 70, Button: mouse.ButtonLeft, Direction: mouse.DirPress})
		}
	}()
	for i := 0; i < 10; i++ {
		if err := window.Render(app.AppState{Screen: app.Screen(i % 4)}); err != nil {
			t.Error(err)
		}
	}
	worker.Wait()
	cancel()
	if err := receive(t, done); err != nil {
		t.Fatal(err)
	}
}
