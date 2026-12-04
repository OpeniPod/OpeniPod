// Package desktop presents the display renderer in an interactive native window.
package desktop

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"sync"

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

	frameReady func()

	// Render runs in App's loop; resize and expose run in its input worker.
	mu          sync.Mutex
	buffer      screen.Buffer
	frame       *image.RGBA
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
	dragged          bool
	lastSeekFraction int
	hasSeeked        bool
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
	w.lastState = state
	w.haveState = true
	w.renderLastState()
	return w.present()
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

func (w *Window) renderLastState() {
	if w.size.X <= 0 || w.size.Y <= 0 {
		w.frame = nil
		return
	}
	w.logicalSize = responsiveCanvas(w.size)
	w.frame = w.display.RenderPixels(w.lastState, w.logicalSize, w.size.Mul(max(1, w.pixelScale)))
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
			input, _ = keyEvent(e)
		case mouse.Event:
			input = w.pointerEvent(e)
		case lifecycle.Event:
			if e.To < lifecycle.StageFocused {
				w.cancelPointer()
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

func (w *Window) addTrackViewportRows(input app.Event) app.Event {
	scroll, ok := input.(app.Scroll)
	if !ok {
		return input
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.haveState || w.lastState.Screen != app.ScreenTracks {
		return input
	}
	for _, control := range w.controls {
		if row, ok := control.Event.(app.ItemActivated); ok && row.Screen == app.ScreenTracks {
			scroll.VisibleRows++
		}
	}
	return scroll
}

// pointerEvent tracks timeline drags and activates controls after clicks. The
// mutex keeps hit regions and window size in the same frame.
func (w *Window) pointerEvent(event mouse.Event) app.Event {
	w.mu.Lock()
	defer w.mu.Unlock()

	switch {
	case event.Button == mouse.ButtonLeft && event.Direction == mouse.DirPress:
		w.press = nil
		point, ok := w.logicalPoint(event)
		if !ok {
			return nil
		}
		control, ok := controlAt(w.controls, point)
		if ok {
			w.press = &pointerPress{control: control, point: point}
		}
	case event.Direction == mouse.DirNone && w.press != nil:
		point, ok := w.logicalPoint(event)
		if !ok {
			w.press = nil
		} else if dragged(w.press.point, point) {
			switch w.press.control.Event.(type) {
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
					return marker
				}
			case app.ItemActivated:
				if event, ok := w.press.control.Event.(app.ItemActivated); ok && event.Screen == app.ScreenTracks &&
					abs(point.Y-w.press.point.Y) > abs(point.X-w.press.point.X) {
					w.press.dragged = true
				} else {
					w.press = nil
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
		if row, ok := press.control.Event.(app.ItemActivated); ok && row.Screen == app.ScreenTracks &&
			(press.dragged || dragged(press.point, point)) {
			deltaY := press.point.Y - point.Y
			deltaX := press.point.X - point.X
			if abs(deltaY) <= abs(deltaX) || abs(deltaY) < dragTolerance {
				return nil
			}
			step := 0
			for _, control := range w.controls {
				other, ok := control.Event.(app.ItemActivated)
				if !ok || other.Screen != app.ScreenTracks || other.Index == row.Index {
					continue
				}
				if difference := abs(control.Bounds.Min.Y - press.control.Bounds.Min.Y); difference > 0 &&
					(step == 0 || difference < step) {
					step = difference
				}
			}
			if step == 0 {
				step = press.control.Bounds.Dy()
			}
			delta := max(1, (abs(deltaY)+step/2)/max(1, step))
			if deltaY < 0 {
				delta = -delta
			}
			return app.Scroll{Delta: delta}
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
			if press.hasSeeked && marker.Fraction == press.lastSeekFraction {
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

func (w *Window) cancelPointer() {
	w.mu.Lock()
	w.press = nil
	w.mu.Unlock()
}

func (w *Window) resize(size image.Point) error {
	return w.resizeWithScale(size, 1)
}

func (w *Window) resizeWithScale(size image.Point, pixelScale int) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if size != w.size || pixelScale != w.pixelScale {
		w.press = nil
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
