//go:build linux && (amd64 || arm64)

package desktop

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"math/bits"
	"runtime"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/ui"
	"golang.org/x/mobile/event/key"
	"golang.org/x/mobile/event/mouse"
)

// RunWayland opens a native Wayland window and supplies its app adapters.
func RunWayland(ctx context.Context, scale int, nativePanel bool, run func(context.Context, app.Input, app.Renderer) error) (runErr error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	display, err := ui.NewDisplay()
	if err != nil {
		return err
	}
	defer func() { runErr = errors.Join(runErr, display.Close()) }()
	if nativePanel {
		display.UseNativePanel()
	}

	size := image.Pt(ui.ScreenWidth*scale, ui.ScreenHeight*scale)
	window := &Window{display: display, size: size, pixelScale: 1, nativeKeyboard: nativePanel}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	input := make(waylandInput, 64)
	send := func(event app.Event) bool {
		if _, quit := event.(app.QuitRequested); quit {
			cancel()
			return true
		}
		if event == nil {
			return false
		}
		return input.enqueue(runCtx, event)
	}

	var gtk *gtkWindow
	var lastPaintedSerial uint64
	var pixels []byte
	gtk, err = openGTK(size.X, size.Y, nativePanel, gtkCallbacks{
		Size: func(width, height, scale int) {
			_ = window.resizeWithScale(image.Pt(width, height), scale)
		},
		Commit:    func(text string) { send(app.TextEntered{Text: text}) },
		Backspace: func(count int) { send(app.SearchBackspace{Count: count}) },
		Key: func(keyval, state uint32) bool {
			event := window.keyAction(waylandKeyEventFromGDK(keyval, state, gtk.api.keyvalToUnicode))
			return send(event)
		},
		Pointer: func(x, y float64, kind int) bool {
			event := mouse.Event{X: float32(x), Y: float32(y)}
			switch kind {
			case 1:
				event.Button, event.Direction = mouse.ButtonLeft, mouse.DirPress
			case 2:
				event.Button, event.Direction = mouse.ButtonLeft, mouse.DirRelease
			}
			send(window.pointerEvent(event))
			return true
		},
		Scroll: func(delta int) bool { return send(window.scrollEvent(delta)) },
		Leave:  func() { send(window.pointerLeft()) },
		Blur:   func() { send(window.cancelPointer()) },
		Close:  cancel,
		Draw: func(cr uintptr) {
			window.mu.Lock()
			frame, scale := window.frame, window.pixelScale
			if frame == nil || gtk == nil {
				window.mu.Unlock()
				return
			}
			width, height, stride := frame.Bounds().Dx(), frame.Bounds().Dy(), frame.Stride
			if window.frameSerial != lastPaintedSerial {
				pixels = updateCairoPixels(pixels, frame, window.dirty)
				window.dirty = image.Rectangle{}
				lastPaintedSerial = window.frameSerial
			}
			window.mu.Unlock()
			gtk.paint(cr, pixels, width, height, stride, scale)
		},
	})
	if err != nil {
		return fmt.Errorf("%w: %v", ErrWaylandUnavailable, err)
	}
	defer gtk.close()

	redraw := make(chan struct{}, 1)
	window.frameReady = func() {
		select {
		case redraw <- struct{}{}:
			gtk.wake()
		default:
		}
	}
	result := make(chan error, 1)
	wakeDone := make(chan struct{})
	go func() {
		defer close(wakeDone)
		result <- run(runCtx, input, window)
		gtk.wake()
	}()
	for {
		select {
		case err := <-result:
			<-wakeDone
			return err
		default:
		}
		select {
		case <-redraw:
			if nativePanel {
				window.mu.Lock()
				s := window.lastState.Search
				editing := window.lastState.Screen == app.ScreenSearch && s.Editing
				window.mu.Unlock()
				gtk.syncSearch(editing, s.Query)
			}
			gtk.queueDraw()
		default:
		}
		gtk.iterate()
	}
}

type waylandInput chan app.Event

// enqueue preserves input order and waits for room without blocking after the
// Wayland run has been cancelled.
func (input waylandInput) enqueue(ctx context.Context, event app.Event) bool {
	select {
	case <-ctx.Done():
		return false
	case input <- event:
		return true
	}
}

func (input waylandInput) Run(ctx context.Context, events chan<- app.Event) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case event := <-input:
			select {
			case <-ctx.Done():
				return nil
			case events <- event:
			}
		}
	}
}

func cairoPixels(dst []byte, frame *image.RGBA) []byte {
	return updateCairoPixels(dst, frame, frame.Bounds())
}

func updateCairoPixels(dst []byte, frame *image.RGBA, dirty image.Rectangle) []byte {
	if len(dst) != len(frame.Pix) {
		dirty = frame.Bounds()
	}
	if cap(dst) < len(frame.Pix) {
		dst = make([]byte, len(frame.Pix))
	}
	dst = dst[:len(frame.Pix)]
	dirty = dirty.Intersect(frame.Bounds())
	for y := dirty.Min.Y; y < dirty.Max.Y; y++ {
		start := frame.PixOffset(dirty.Min.X, y)
		end := start + 4*dirty.Dx()
		// Swap red and blue in two adjacent pixels per load. Keep the
		// exchange within each pixel, even for an unaligned dirty region.
		i := start
		for ; i+8 <= end; i += 8 {
			pair := binary.LittleEndian.Uint64(frame.Pix[i:])
			swap := (pair ^ (pair >> 16)) & 0x000000ff000000ff
			binary.LittleEndian.PutUint64(dst[i:], pair^swap^(swap<<16))
		}
		if i < end {
			rgba := binary.LittleEndian.Uint32(frame.Pix[i:])
			bgra := rgba&0xff00ff00 | bits.RotateLeft32(rgba&0x00ff00ff, 16)
			binary.LittleEndian.PutUint32(dst[i:], bgra)
		}
	}
	return dst
}

// GDK uses XKB key symbols on Wayland and passes the modifier bits separately.
func waylandKeyEvent(keyval, state uint32) key.Event {
	var modifiers key.Modifiers
	if state&1 != 0 {
		modifiers |= key.ModShift
	}
	if state&(1<<2) != 0 {
		modifiers |= key.ModControl
	}
	if state&(1<<3) != 0 {
		modifiers |= key.ModAlt
	}
	if state&((1<<6)|(1<<26)|(1<<28)) != 0 {
		modifiers |= key.ModMeta
	}
	var code key.Code
	switch {
	case keyval >= 'a' && keyval <= 'z':
		code = key.CodeA + key.Code(keyval-'a')
	case keyval >= 'A' && keyval <= 'Z':
		code = key.CodeA + key.Code(keyval-'A')
	default:
		code = waylandKeyCodes[keyval]
	}
	return key.Event{Code: code, Modifiers: modifiers, Direction: key.DirPress}
}

// waylandKeyEventFromGDK uses GDK's keysym conversion so printable characters
// follow the active keyboard layout, including Cyrillic and Unicode keysyms.
func waylandKeyEventFromGDK(keyval, state uint32, keyvalToUnicode func(uint32) uint32) key.Event {
	event := waylandKeyEvent(keyval, state)
	if keyvalToUnicode == nil {
		return event
	}
	r := rune(keyvalToUnicode(keyval))
	if r > 0 && r <= 0x10ffff && !(r >= 0xd800 && r <= 0xdfff) {
		event.Rune = r
	}
	return event
}

var waylandKeyCodes = map[uint32]key.Code{
	' ':        key.CodeSpacebar,
	'/':        key.CodeSlash,
	'=':        key.CodeEqualSign,
	'+':        key.CodeEqualSign,
	'-':        key.CodeHyphenMinus,
	0xff0d:     key.CodeReturnEnter,
	0xff08:     key.CodeDeleteBackspace,
	0xff1b:     key.CodeEscape,
	0xff51:     key.CodeLeftArrow,
	0xff52:     key.CodeUpArrow,
	0xff53:     key.CodeRightArrow,
	0xff54:     key.CodeDownArrow,
	0xff8d:     key.CodeKeypadEnter,
	0xffab:     key.CodeKeypadPlusSign,
	0xffad:     key.CodeKeypadHyphenMinus,
	0x1008ff11: key.CodeVolumeDown,
	0x1008ff13: key.CodeVolumeUp,
}
