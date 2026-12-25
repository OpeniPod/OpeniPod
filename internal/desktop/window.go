// Package desktop presents the display renderer in an interactive native window.
package desktop

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"sync"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/ui"
	"golang.org/x/exp/shiny/driver"
	"golang.org/x/exp/shiny/screen"
	"golang.org/x/mobile/event/key"
	"golang.org/x/mobile/event/lifecycle"
	"golang.org/x/mobile/event/mouse"
	"golang.org/x/mobile/event/paint"
	"golang.org/x/mobile/event/size"
)

// Window implements App's input and renderer interfaces. App owns its state;
// this adapter retains the last immutable render snapshot and actionable regions.
type Window struct {
	screen  screen.Screen
	native  screen.Window
	display *ui.Display

	nativeKeyboard    bool
	searchCanvasWidth int

	frameReady func()

	// Render runs in App's loop; resize and expose run in its input worker.
	mu          sync.Mutex
	buffer      screen.Buffer
	frame       *image.RGBA
	frameSerial uint64
	dirty       image.Rectangle
	size        image.Point
	logicalSize image.Point
	pixelScale  int
	controls    []ui.Control
	lastState   app.AppState
	haveState   bool
	press       *pointerPress
}

type pointerPress struct {
	control          ui.Control
	point            image.Point
	pageSwipeRows    int
	pageSwipeScreen  app.Screen
	trackDrag        bool
	trackMarker      app.TrackListScrolledTo
	trackRail        image.Rectangle
	trackStride      int
	lastSeekFraction int
	hasSeeked        bool
	lastScrollOffset int
	hasScrolled      bool
	homeDrag         bool
	homeMarker       app.HomeListScrolledTo
	homeRail         image.Rectangle
	homeStride       int
	homeLastOffset   int
	homeThumbTop     int
	homeSeekPreview  bool
	previewPending   bool
}

func (p *pointerPress) previewingHome() bool {
	return p.homeThumbTop != 0 || p.homeSeekPreview
}

// One queued frame picks up the latest pointer position, even during a burst of motion events.
func (p *pointerPress) requestPreview() app.Event {
	if p.previewPending {
		return nil
	}
	p.previewPending = true
	return app.FrameRequested{}
}

const (
	dragTolerance = 6
)

var (
	_ app.Input    = (*Window)(nil)
	_ app.Renderer = (*Window)(nil)
)

// Run opens a window and calls run with its input/renderer adapter. Call it from
// main: native drivers can require the main OS thread. The callback must stop
// its input worker before returning (App.Run already does this).
func Run(scale int, run func(*Window) error) (runErr error) {
	if scale < 1 || scale > 4 {
		return fmt.Errorf("window scale must be between 1 and 4")
	}
	driver.Main(func(s screen.Screen) {
		native, err := s.NewWindow(&screen.NewWindowOptions{
			Title:  "OpeniPod",
			Width:  ui.ScreenWidth * scale,
			Height: ui.ScreenHeight * scale,
		})
		if err != nil {
			runErr = fmt.Errorf("open desktop window: %w", err)
			return
		}
		defer native.Release()
		display, err := ui.NewDisplay()
		if err != nil {
			runErr = err
			return
		}
		defer func() { runErr = errors.Join(runErr, display.Close()) }()
		w := &Window{screen: s, native: native, display: display,
			size: image.Pt(ui.ScreenWidth*scale, ui.ScreenHeight*scale)}
		defer func() {
			if w.buffer != nil {
				w.buffer.Release()
			}
		}()
		runErr = run(w)
	})
	return runErr
}

// Render draws and retains the immutable snapshot for layout on resize.
func (w *Window) Render(state app.AppState) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	searchEditing := w.nativeKeyboard && state.Screen == app.ScreenSearch && state.Search.Editing
	if searchEditing {
		if w.searchCanvasWidth == 0 {
			w.searchCanvasWidth = w.logicalSize.X
			if w.searchCanvasWidth <= 0 {
				w.searchCanvasWidth = responsiveCanvas(w.size).X
			}
		}
	} else {
		w.searchCanvasWidth = 0
	}
	w.lastState = state
	w.lastState.Search.NativeKeyboard = w.nativeKeyboard
	w.haveState = true
	w.renderLastState()
	return w.present()
}

// RenderAnimation reuses the last snapshot and its hit regions. GTK may
// coalesce draw requests, for example when the screen is locked. Avoid
// rendering another animation frame before the last one has been painted.
func (w *Window) RenderAnimation() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.frame == nil || !w.haveState || w.frameReady != nil && !w.dirty.Empty() {
		return nil
	}
	dirty := w.display.RedrawAnimation(w.frame, w.frameState(), w.logicalSize)
	w.dirty = dirty
	w.frameSerial++
	return w.present()
}

// Animating reports whether the current frame has a short-lived transition.
func (w *Window) Animating() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.haveState &&
		(w.lastState.Screen == app.ScreenNowPlaying || w.lastState.Screen == app.ScreenHome) && w.display.Animating()
}

func (w *Window) NextFrameDeadline() time.Time {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.frame == nil {
		return time.Time{}
	}
	return w.display.NextFrameDeadline()
}

// UseNativePanel is retained for compatibility; the system owns its panel.
func (w *Window) UseNativePanel() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.display.UseNativePanel()
	if w.haveState {
		w.renderLastState()
	}
}

// Preview Home scrubbing on a copy. The decoder seeks once on release.
func (w *Window) frameState() app.AppState {
	state := w.lastState
	if p := w.press; p != nil && p.homeSeekPreview && state.Screen == app.ScreenHome {
		if marker, ok := p.control.Event.(app.SeekTo); ok && marker.TrackID == state.Player.Track.ID {
			state.Player.Position = time.Duration(float64(state.Player.Track.Duration) * float64(p.lastSeekFraction) / app.SeekFractionMax)
		}
	}
	return state
}

func (w *Window) renderLastState() {
	if w.size.X <= 0 || w.size.Y <= 0 {
		w.frame = nil
		return
	}
	w.logicalSize = responsiveCanvas(w.size)
	if w.searchCanvasWidth > 0 && w.lastState.Screen == app.ScreenSearch && w.lastState.Search.Editing {
		w.logicalSize = canvasAtStableWidth(w.size, w.searchCanvasWidth)
	}
	var scrollbarHeld bool
	if w.press != nil {
		_, scrollbarHeld = w.press.control.Event.(app.TrackListScrolledTo)
		scrollbarHeld = scrollbarHeld || w.press.trackDrag
	}
	w.display.SetTrackScrollbarHeld(scrollbarHeld)
	thumbTop := 0
	if w.press != nil {
		w.press.previewPending = false
		thumbTop = w.press.homeThumbTop
	}
	w.display.SetHomeThumbTop(thumbTop)
	w.frame = w.display.RenderPixelsInto(w.frame, w.frameState(), w.logicalSize, w.size.Mul(max(1, w.pixelScale)))
	w.dirty = w.frame.Bounds()
	w.frameSerial++
	w.controls = w.display.ControlsForSize(w.lastState, w.logicalSize)
}

type wakeup struct{}

// Run translates window events to typed application events.
func (w *Window) Run(ctx context.Context, events chan<- app.Event) error {
	// NextEvent blocks without a context. Wake it on cancellation, and wait for
	// that wakeup to finish before the owner can release the native window.
	wakeDone := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(wakeDone)
		w.native.Send(wakeup{})
	})
	defer func() {
		if !stop() {
			<-wakeDone
		}
	}()

	for ctx.Err() == nil {
		event := w.native.NextEvent()
		if ctx.Err() != nil {
			return nil
		}
		var input app.Event
		switch e := event.(type) {
		case key.Event:
			input = w.keyAction(e)
		case mouse.Event:
			input = w.pointerEvent(e)
		case lifecycle.Event:
			if e.To < lifecycle.StageFocused {
				input = w.cancelPointer()
			}
			if e.To == lifecycle.StageDead {
				input = app.QuitRequested{}
			}
		case size.Event:
			if err := w.resize(image.Pt(e.WidthPx, e.HeightPx)); err != nil {
				return err
			}
		case paint.Event:
			if err := w.repaint(); err != nil {
				return err
			}
		case error:
			return fmt.Errorf("window: %w", e)
		}
		input = w.addTrackViewportRows(input)
		if input != nil {
			select {
			case <-ctx.Done():
				return nil
			case events <- input:
			}
			if _, quit := input.(app.QuitRequested); quit {
				return nil
			}
		}
	}
	return nil
}

func (w *Window) keyAction(event key.Event) app.Event {
	input, _ := textKeyEvent(event)
	shortcut := input
	if text, ok := input.(app.TextEntered); ok {
		shortcut = text.Shortcut
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.display.PulseTransport(shortcut)
	return input
}

func (w *Window) sleepSliderEvent(point image.Point, press *pointerPress) app.Event {
	control, ok := controlAt(w.controls, press.point)
	if !ok || control != press.control {
		return nil
	}
	change := control.Event.(app.SleepEditorAdjusted)
	change.Fraction = seekFraction(control.Bounds, point.X)
	if press.hasSeeked && press.lastSeekFraction == change.Fraction {
		return nil
	}
	press.hasSeeked, press.lastSeekFraction = true, change.Fraction
	return change
}

// pointerEvent keeps hover and hit testing in the same frame as the pointer action.
func (w *Window) pointerEvent(event mouse.Event) app.Event {
	w.mu.Lock()
	defer w.mu.Unlock()
	pressed := w.press != nil || event.Button == mouse.ButtonLeft
	previous := w.press
	input := w.pointerAction(event)
	if previous != nil && previous != w.press && previous.previewingHome() && input == nil {
		return app.FrameRequested{}
	}
	if w.display != nil {
		w.display.PulseTransport(input)
	}
	if event.Direction != mouse.DirNone || pressed || w.display == nil {
		return input
	}
	if w.lastState.Screen == app.ScreenNowPlaying && w.lastState.TrackOptions != app.TrackOptionsClosed {
		return input
	}
	point, inside := w.logicalPoint(event)
	control, hit := controlAt(w.controls, point)
	_, back := control.Event.(app.BackPressed)
	if w.display.SetBackHovered(inside && hit && back) && input == nil {
		return app.FrameRequested{}
	}
	return input
}

func (w *Window) addTrackViewportRows(input app.Event) app.Event {
	scroll, ok := input.(app.Scroll)
	if !ok || scroll.VisibleRows > 0 {
		return input
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.haveState || (w.lastState.Screen != app.ScreenTracks && w.lastState.Screen != app.ScreenHome) {
		return input
	}
	screen := w.lastState.Screen
	for _, control := range w.controls {
		if row, ok := control.Event.(app.ItemActivated); ok && row.Screen == screen {
			scroll.VisibleRows++
		}
	}
	return scroll
}

// pointerAction tracks timeline drags and activates controls after clicks.
// The caller holds w.mu.
func (w *Window) pointerAction(event mouse.Event) app.Event {
	switch {
	case (event.Button == mouse.ButtonWheelUp || event.Button == mouse.ButtonWheelDown) &&
		(event.Direction == mouse.DirStep || event.Direction == mouse.DirPress):
		point, ok := w.logicalPoint(event)
		if !ok || !point.In(w.trackViewportBounds()) {
			return nil
		}
		delta := 1
		if event.Button == mouse.ButtonWheelUp {
			delta = -1
		}
		if w.lastState.Screen == app.ScreenHome {
			return app.Scroll{Delta: delta, VisibleRows: w.visibleHomeRows()}
		}
		return app.TrackListScrolled{Delta: delta, VisibleRows: w.visibleTrackRows()}
	case event.Button == mouse.ButtonLeft && event.Direction == mouse.DirPress:
		w.press = nil
		point, ok := w.logicalPoint(event)
		if !ok {
			return nil
		}
		control, ok := controlAt(w.controls, point)
		pageArea, pageRows := ui.PageSwipe(w.lastState, w.logicalSize)
		if pageRows <= 0 || !point.In(pageArea) {
			pageRows = 0
		}
		if ok || pageRows > 0 {
			w.press = &pointerPress{control: control, point: point,
				pageSwipeRows: pageRows, pageSwipeScreen: w.lastState.Screen}
			if _, ok := control.Event.(app.SleepEditorAdjusted); ok {
				return w.sleepSliderEvent(point, w.press)
			}
			if _, ok := control.Event.(app.TrackListScrolledTo); ok {
				return w.scrollbarEvent(point, w.press)
			}
			if _, ok := control.Event.(app.HomeListScrolledTo); ok {
				return w.homeScrollbarEvent(point, w.press)
			}
			if row, ok := control.Event.(app.ItemActivated); ok && row.Screen == app.ScreenTracks {
				w.beginTrackDrag(w.press, row)
			} else if row, ok := control.Event.(app.ItemActivated); ok && row.Screen == app.ScreenHome {
				w.beginHomeDrag(w.press, row)
			}
		}
	case event.Direction == mouse.DirNone && w.press != nil:
		point, ok := w.logicalPoint(event)
		if !ok {
			w.press = nil
			return nil
		}
		if w.press.pageSwipeRows > 0 {
			if input := w.pageSwipeEvent(point, w.press); input != nil {
				w.press = nil
				return input
			}
		}
		if _, ok := w.press.control.Event.(app.SleepEditorAdjusted); ok {
			return w.sleepSliderEvent(point, w.press)
		}
		if _, ok := w.press.control.Event.(app.TrackListScrolledTo); ok {
			return w.scrollbarEvent(point, w.press)
		}
		if _, ok := w.press.control.Event.(app.HomeListScrolledTo); ok {
			return w.homeScrollbarEvent(point, w.press)
		}
		if dragged(w.press.point, point) || w.press.trackDrag {
			switch w.press.control.Event.(type) {
			case app.ItemActivated:
				if row, ok := w.press.control.Event.(app.ItemActivated); ok && row.Screen == app.ScreenHome {
					return w.homeContentDrag(point, w.press)
				}
				return w.trackContentDrag(point, w.press)
			case app.SeekTo:
				delta := point.Sub(w.press.point)
				if abs(delta.Y) > max(abs(delta.X), dragTolerance) {
					w.press = nil
					return nil
				}
				control, ok := controlAt(w.controls, w.press.point)
				if !ok || control != w.press.control || control.Bounds.Dx() < 2 {
					w.press = nil
					return nil
				}
				marker := w.press.control.Event.(app.SeekTo)
				marker.Fraction = seekFraction(control.Bounds, point.X)
				if !w.press.hasSeeked || marker.Fraction != w.press.lastSeekFraction {
					w.press.lastSeekFraction = marker.Fraction
					w.press.hasSeeked = true
					if w.lastState.Screen == app.ScreenHome && w.haveState {
						w.press.homeSeekPreview = true
						return w.press.requestPreview()
					}
					return marker
				}
			default:
				w.press = nil
			}
		}
	case event.Button == mouse.ButtonLeft && event.Direction == mouse.DirRelease:
		press := w.press
		w.press = nil
		if press == nil {
			return nil
		}
		point, ok := w.logicalPoint(event)
		if !ok {
			return nil
		}
		if press.pageSwipeRows > 0 {
			if input := w.pageSwipeEvent(point, press); input != nil {
				return input
			}
			if dragged(press.point, point) {
				return nil
			}
		}
		if _, ok := press.control.Event.(app.SleepEditorAdjusted); ok {
			return w.sleepSliderEvent(point, press)
		}
		if _, ok := press.control.Event.(app.TrackListScrolledTo); ok {
			return w.scrollbarEvent(point, press)
		}
		if _, ok := press.control.Event.(app.HomeListScrolledTo); ok {
			return w.homeScrollbarEvent(point, press)
		}
		if row, ok := press.control.Event.(app.ItemActivated); ok && row.Screen == app.ScreenTracks {
			if press.trackDrag || dragged(press.point, point) {
				return w.trackContentDrag(point, press)
			}
			if !w.validTrackPress(press) {
				return nil
			}
		} else if row, ok := press.control.Event.(app.ItemActivated); ok && row.Screen == app.ScreenHome {
			if press.homeDrag || dragged(press.point, point) {
				return w.homeContentDrag(point, press)
			}
		}
		if marker, seek := press.control.Event.(app.SeekTo); seek {
			delta := point.Sub(press.point)
			if abs(delta.Y) > max(abs(delta.X), dragTolerance) {
				return nil
			}
			control, ok := controlAt(w.controls, press.point)
			if !ok || control != press.control || control.Bounds.Dx() < 2 {
				return nil
			}
			marker.Fraction = seekFraction(control.Bounds, point.X)
			if press.hasSeeked && !press.homeSeekPreview && marker.Fraction == press.lastSeekFraction {
				return nil
			}
			return marker
		}
		if dragged(press.point, point) {
			return nil
		}
		control, ok := controlAt(w.controls, point)
		// UI controls contain comparable input events.
		if ok && control == press.control {
			return control.Event
		}
	}
	return nil
}

// logicalPoint maps the center of the pixel under the pointer to the layout
// coordinate system used for hit testing.
func (w *Window) logicalPoint(event mouse.Event) (image.Point, bool) {
	viewport := fit(w.size)
	if viewport.Empty() || event.X < float32(viewport.Min.X) || event.X >= float32(viewport.Max.X) ||
		event.Y < float32(viewport.Min.Y) || event.Y >= float32(viewport.Max.Y) {
		return image.Point{}, false
	}
	if w.frame == nil {
		return image.Point{}, false
	}
	destX := int(event.X) - viewport.Min.X
	destY := int(event.Y) - viewport.Min.Y
	logicalSize := w.logicalSize
	return image.Pt(
		(2*destX+1)*logicalSize.X/(2*viewport.Dx()),
		(2*destY+1)*logicalSize.Y/(2*viewport.Dy()),
	), true
}

func controlAt(controls []ui.Control, point image.Point) (ui.Control, bool) {
	for _, control := range controls {
		if point.In(control.Bounds) {
			return control, true
		}
	}
	return ui.Control{}, false
}

func seekFraction(bounds image.Rectangle, x int) int {
	x = min(max(x, bounds.Min.X), bounds.Max.X-1)
	return app.SeekFractionMax * (x - bounds.Min.X) / (bounds.Dx() - 1)
}

func abs(value int) int {
	return max(value, -value)
}

func dragged(start, current image.Point) bool {
	dx, dy := start.X-current.X, start.Y-current.Y
	return dx*dx+dy*dy > dragTolerance*dragTolerance
}

func (w *Window) cancelPointer() app.Event {
	w.mu.Lock()
	defer w.mu.Unlock()
	press := w.press
	w.press = nil
	if event := w.clearBackHover(); event != nil {
		return event
	}
	if press != nil && press.previewingHome() {
		return app.FrameRequested{}
	}
	return nil
}

func (w *Window) pointerLeft() app.Event {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.clearBackHover()
}

func (w *Window) clearBackHover() app.Event {
	if w.display.SetBackHovered(false) {
		return app.FrameRequested{}
	}
	return nil
}

func (w *Window) resize(size image.Point) error {
	return w.resizeWithScale(size, 1)
}

func (w *Window) resizeWithScale(size image.Point, pixelScale int) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if size != w.size || pixelScale != w.pixelScale {
		w.press = nil
		w.display.ResetBackHover()
		w.size = size
		w.pixelScale = pixelScale
		if w.haveState {
			w.renderLastState()
		}
	}
	return w.present()
}

func (w *Window) repaint() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.present()
}

// present is called with mu held. Buffer memory is never modified during upload.
func (w *Window) present() error {
	if w.frame == nil || w.size.X <= 0 || w.size.Y <= 0 {
		return nil
	}
	if w.frameReady != nil {
		w.frameReady()
		return nil
	}
	if w.buffer == nil || w.buffer.Size() != w.size {
		buffer, err := w.screen.NewBuffer(w.size)
		if err != nil {
			return fmt.Errorf("allocate window frame: %w", err)
		}
		if w.buffer != nil {
			w.buffer.Release()
		}
		w.buffer = buffer
	}
	dst := w.buffer.RGBA()
	draw.Draw(dst, dst.Bounds(), w.frame, image.Point{}, draw.Src)
	w.native.Upload(image.Point{}, w.buffer, w.buffer.Bounds())
	w.native.Publish()
	return nil
}

// fit returns the destination surface. responsiveCanvas chooses a logical
// canvas with the same aspect ratio, up to integer rounding.
func fit(size image.Point) image.Rectangle {
	return image.Rectangle{Max: size}
}

func responsiveCanvas(size image.Point) image.Point {
	if size.X <= 0 || size.Y <= 0 {
		return image.Pt(ui.ScreenWidth, ui.ScreenHeight)
	}
	if size.X*ui.ScreenHeight <= size.Y*ui.ScreenWidth {
		return image.Pt(ui.ScreenWidth,
			max(ui.ScreenHeight, (size.Y*ui.ScreenWidth+size.X/2)/size.X))
	}
	return image.Pt(max(ui.ScreenWidth, (size.X*ui.ScreenHeight+size.Y/2)/size.Y), ui.ScreenHeight)
}

func canvasAtStableWidth(size image.Point, width int) image.Point {
	if size.X <= 0 || size.Y <= 0 || width <= 0 {
		return responsiveCanvas(size)
	}
	height := (size.Y*width + size.X/2) / size.X
	return image.Pt(width, max(1, height))
}
