//go:build linux && (amd64 || arm64)

package desktop

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	gdkPointerMotionMask = 1 << 2
	gdkButtonPressMask   = 1 << 8
	gdkButtonReleaseMask = 1 << 9
	gdkKeyPressMask      = 1 << 10
	gdkEnterNotifyMask   = 1 << 12
	gdkLeaveNotifyMask   = 1 << 13
	gdkFocusChangeMask   = 1 << 14
	gdkScrollMask        = 1 << 21
	gdkSmoothScrollMask  = 1 << 23

	gtkEventMask = gdkPointerMotionMask | gdkButtonPressMask | gdkButtonReleaseMask |
		gdkKeyPressMask | gdkEnterNotifyMask | gdkLeaveNotifyMask | gdkFocusChangeMask |
		gdkScrollMask | gdkSmoothScrollMask
)

type gtkCallbacks struct {
	Size func(width, height, scale int)
	// Key receives the GDK/XKB key symbol and unmodified GDK modifier masks.
	Key       func(keyval, state uint32) bool
	Commit    func(string)
	Backspace func(int)
	Pointer   func(x, y float64, kind int) bool
	Leave     func()
	Scroll    func(delta int) bool
	Blur      func()
	Close     func()
	Draw      func(cr uintptr)
}

type gtkWindow struct {
	api             *gtkAPI
	window          uintptr
	drawingArea     uintptr
	im              uintptr
	editing         bool
	query           string
	callbacks       gtkCallbacks
	idleCallback    uintptr
	idleQueued      atomic.Bool
	destroyed       atomic.Bool
	scrollRemainder float64
}

type gtkAPI struct {
	widgetGetWindow          func(uintptr) uintptr
	imNew                    func() uintptr
	imSetWindow              func(uintptr, uintptr)
	imUsePreedit             func(uintptr, int32)
	imSurrounding            func(uintptr, string, int32, int32)
	imFocusIn                func(uintptr)
	imFocusOut               func(uintptr)
	unref                    func(uintptr)
	strlen                   func(*byte) uintptr
	setAllowedBackends       func(string)
	initCheck                func(uintptr, uintptr) int32
	windowNew                func(int32) uintptr
	windowSetTitle           func(uintptr, string)
	windowSetDefaultSize     func(uintptr, int32, int32)
	windowMaximize           func(uintptr)
	windowSetDecorated       func(uintptr, int32)
	drawingAreaNew           func() uintptr
	containerAdd             func(uintptr, uintptr)
	widgetAddEvents          func(uintptr, int32)
	widgetSetCanFocus        func(uintptr, int32)
	widgetGrabFocus          func(uintptr)
	widgetShowAll            func(uintptr)
	widgetDestroy            func(uintptr)
	widgetQueueDraw          func(uintptr)
	widgetGetScaleFactor     func(uintptr) int32
	widgetGetAllocatedWidth  func(uintptr) int32
	widgetGetAllocatedHeight func(uintptr) int32
	mainIterationDo          func(int32) int32
	gIdleAdd                 func(uintptr, uintptr) uint32
	signalConnectData        func(uintptr, string, uintptr, uintptr, uintptr, int32) uintptr
	eventGetKeyval           func(uintptr, *uint32) int32
	keyvalToUnicode          func(uint32) uint32
	eventGetState            func(uintptr, *uint32) int32
	eventGetCoords           func(uintptr, *float64, *float64) int32
	eventGetButton           func(uintptr, *uint32) int32
	eventGetScrollDirection  func(uintptr, *int32) int32
	eventGetScrollDeltas     func(uintptr, *float64, *float64) int32
	cairoImageSurfaceCreate  func(unsafe.Pointer, int32, int32, int32, int32) uintptr
	cairoSurfaceStatus       func(uintptr) int32
	cairoSurfaceSetScale     func(uintptr, float64, float64)
	cairoSurfaceDestroy      func(uintptr)
	cairoSave                func(uintptr)
	cairoSetSourceSurface    func(uintptr, uintptr, float64, float64)
	cairoPaint               func(uintptr)
	cairoRestore             func(uintptr)
}

var (
	gtkLoadOnce sync.Once
	gtkLoadErr  error
	gtkLoaded   *gtkAPI
	gtkInitOnce sync.Once
	gtkInitErr  error
)

func openGTK(width, height int, maximized bool, callbacks gtkCallbacks) (*gtkWindow, error) {
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("invalid GTK window size %dx%d", width, height)
	}
	gtkLoadOnce.Do(loadGTK)
	if gtkLoadErr != nil {
		return nil, gtkLoadErr
	}
	gtkInitOnce.Do(func() {
		// GDK reads the backend list while initializing; set it before GTK starts.
		gtkLoaded.setAllowedBackends("wayland\x00")
		if gtkLoaded.initCheck(0, 0) == 0 {
			gtkInitErr = fmt.Errorf("initialize GTK with the Wayland backend")
		}
	})
	if gtkInitErr != nil {
		return nil, gtkInitErr
	}

	w := &gtkWindow{api: gtkLoaded, callbacks: callbacks}
	w.window = w.api.windowNew(0) // GTK_WINDOW_TOPLEVEL
	if w.window == 0 {
		return nil, fmt.Errorf("create GTK window")
	}
	w.api.windowSetTitle(w.window, "OpeniPod\x00")
	w.api.windowSetDefaultSize(w.window, int32(width), int32(height))
	if maximized {
		// Keep the system panel visible while allowing OpeniPod to use the work area.
		w.api.windowSetDecorated(w.window, 0)
		w.api.windowMaximize(w.window)
	}
	w.drawingArea = w.api.drawingAreaNew()
	if w.drawingArea == 0 {
		w.api.widgetDestroy(w.window)
		return nil, fmt.Errorf("create GTK drawing area")
	}
	w.api.widgetSetCanFocus(w.drawingArea, 1)
	w.api.widgetAddEvents(w.drawingArea, gtkEventMask)
	w.api.containerAdd(w.window, w.drawingArea)
	if err := w.connectSignals(); err != nil {
		w.api.widgetDestroy(w.window)
		w.destroyed.Store(true)
		return nil, err
	}
	w.idleCallback = purego.NewCallback(func(_ uintptr) int32 {
		w.idleQueued.Store(false)
		return 0 // G_SOURCE_REMOVE
	})
	w.api.widgetShowAll(w.window)
	w.api.widgetGrabFocus(w.drawingArea)
	if maximized {
		w.im = w.api.imNew()
		w.api.imSetWindow(w.im, w.api.widgetGetWindow(w.drawingArea))
		w.api.imUsePreedit(w.im, 0)
		w.api.signalConnectData(w.im, "commit", purego.NewCallback(func(_ uintptr, text *byte, _ uintptr) {
			if w.editing {
				w.callbacks.Commit(string(unsafe.Slice(text, w.api.strlen(text))))
			}
		}), 0, 0, 0)
		w.api.signalConnectData(w.im, "delete-surrounding", purego.NewCallback(func(_ uintptr, offset, count int32, _ uintptr) int32 {
			// The player keeps its cursor at the end of the search query.
			if !w.editing || count <= 0 || offset != -count {
				return 0
			}
			w.callbacks.Backspace(int(count))
			return 1
		}), 0, 0, 0)
	}
	w.emitSize()
	return w, nil
}

func loadGTK() {
	gtkLib, err := purego.Dlopen("libgtk-3.so.0", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		gtkLoadErr = fmt.Errorf("load libgtk-3.so.0: %w", err)
		return
	}
	a := &gtkAPI{}
	bindings := []struct {
		name string
		fn   any
	}{
		{"gdk_set_allowed_backends", &a.setAllowedBackends},
		{"gtk_widget_get_window", &a.widgetGetWindow},
		{"gtk_im_multicontext_new", &a.imNew},
		{"gtk_im_context_set_client_window", &a.imSetWindow},
		{"gtk_im_context_set_use_preedit", &a.imUsePreedit},
		{"gtk_im_context_set_surrounding", &a.imSurrounding},
		{"gtk_im_context_focus_in", &a.imFocusIn},
		{"gtk_im_context_focus_out", &a.imFocusOut},
		{"g_object_unref", &a.unref},
		{"strlen", &a.strlen},
		{"gtk_init_check", &a.initCheck},
		{"gtk_window_new", &a.windowNew},
		{"gtk_window_set_title", &a.windowSetTitle},
		{"gtk_window_set_default_size", &a.windowSetDefaultSize},
		{"gtk_window_maximize", &a.windowMaximize},
		{"gtk_window_set_decorated", &a.windowSetDecorated},
		{"gtk_drawing_area_new", &a.drawingAreaNew},
		{"gtk_container_add", &a.containerAdd},
		{"gtk_widget_add_events", &a.widgetAddEvents},
		{"gtk_widget_set_can_focus", &a.widgetSetCanFocus},
		{"gtk_widget_grab_focus", &a.widgetGrabFocus},
		{"gtk_widget_show_all", &a.widgetShowAll},
		{"gtk_widget_destroy", &a.widgetDestroy},
		{"gtk_widget_queue_draw", &a.widgetQueueDraw},
		{"gtk_widget_get_scale_factor", &a.widgetGetScaleFactor},
		{"gtk_widget_get_allocated_width", &a.widgetGetAllocatedWidth},
		{"gtk_widget_get_allocated_height", &a.widgetGetAllocatedHeight},
		{"gtk_main_iteration_do", &a.mainIterationDo},
		{"g_idle_add", &a.gIdleAdd},
		{"g_signal_connect_data", &a.signalConnectData},
		{"gdk_event_get_keyval", &a.eventGetKeyval},
		{"gdk_keyval_to_unicode", &a.keyvalToUnicode},
		{"gdk_event_get_state", &a.eventGetState},
		{"gdk_event_get_coords", &a.eventGetCoords},
		{"gdk_event_get_button", &a.eventGetButton},
		{"gdk_event_get_scroll_direction", &a.eventGetScrollDirection},
		{"gdk_event_get_scroll_deltas", &a.eventGetScrollDeltas},
		{"cairo_image_surface_create_for_data", &a.cairoImageSurfaceCreate},
		{"cairo_surface_status", &a.cairoSurfaceStatus},
		{"cairo_surface_set_device_scale", &a.cairoSurfaceSetScale},
		{"cairo_surface_destroy", &a.cairoSurfaceDestroy},
		{"cairo_save", &a.cairoSave},
		{"cairo_set_source_surface", &a.cairoSetSourceSurface},
		{"cairo_paint", &a.cairoPaint},
		{"cairo_restore", &a.cairoRestore},
	}
	for _, binding := range bindings {
		address, lookupErr := purego.Dlsym(gtkLib, binding.name)
		if lookupErr != nil {
			gtkLoadErr = fmt.Errorf("find GTK symbol %s: %w", binding.name, lookupErr)
			return
		}
		purego.RegisterFunc(binding.fn, address)
	}
	gtkLoaded = a
}

func (w *gtkWindow) connectSignals() error {
	connect := func(widget uintptr, signal string, fn any) error {
		callback := purego.NewCallback(fn)
		id := w.api.signalConnectData(widget, signal+"\x00", callback, 0, 0, 0)
		if id == 0 {
			return fmt.Errorf("connect GTK signal %s", signal)
		}
		return nil
	}
	connections := []struct {
		widget uintptr
		signal string
		fn     any
	}{
		{w.drawingArea, "key-press-event", func(_ uintptr, event, _ uintptr) int32 {
			var keyval, state uint32
			if w.api.eventGetKeyval(event, &keyval) == 0 {
				return 0
			}
			w.api.eventGetState(event, &state)
			if w.callbacks.Key != nil && w.callbacks.Key(keyval, state) {
				return 1
			}
			return 0
		}},
		{w.drawingArea, "button-press-event", func(_ uintptr, event, _ uintptr) int32 {
			return w.buttonEvent(event, 1)
		}},
		{w.drawingArea, "button-release-event", func(_ uintptr, event, _ uintptr) int32 {
			return w.buttonEvent(event, 2)
		}},
		{w.drawingArea, "motion-notify-event", func(_ uintptr, event, _ uintptr) int32 {
			return w.pointerEvent(event, 3)
		}},
		{w.drawingArea, "enter-notify-event", func(_ uintptr, event, _ uintptr) int32 {
			return w.pointerEvent(event, 3)
		}},
		{w.drawingArea, "leave-notify-event", func(_ uintptr, _ uintptr, _ uintptr) int32 {
			if w.callbacks.Leave != nil {
				w.callbacks.Leave()
			}
			return 0
		}},
		{w.drawingArea, "scroll-event", func(_ uintptr, event, _ uintptr) int32 {
			return w.scrollEvent(event)
		}},
		{w.drawingArea, "size-allocate", func(_ uintptr, _ uintptr, _ uintptr) {
			w.emitSize()
		}},
		{w.drawingArea, "notify::scale-factor", func(_ uintptr, _ uintptr, _ uintptr) {
			w.emitSize()
		}},
		{w.drawingArea, "focus-in-event", func(_ uintptr, _ uintptr, _ uintptr) int32 {
			if w.editing {
				w.api.imFocusIn(w.im)
			}
			return 0
		}},
		{w.drawingArea, "focus-out-event", func(_ uintptr, _ uintptr, _ uintptr) int32 {
			if w.editing {
				w.api.imFocusOut(w.im)
			}
			if w.callbacks.Blur != nil {
				w.callbacks.Blur()
			}
			return 0
		}},
		{w.drawingArea, "draw", func(_ uintptr, cr, _ uintptr) int32 {
			if w.callbacks.Draw != nil {
				w.callbacks.Draw(cr)
			}
			return 1
		}},
		{w.window, "delete-event", func(_ uintptr, _ uintptr, _ uintptr) int32 {
			w.destroyed.Store(true)
			if w.callbacks.Close != nil {
				w.callbacks.Close()
			}
			return 0
		}},
	}
	for _, connection := range connections {
		if err := connect(connection.widget, connection.signal, connection.fn); err != nil {
			return err
		}
	}
	return nil
}

func (w *gtkWindow) emitSize() {
	if w.callbacks.Size == nil {
		return
	}
	width := int(w.api.widgetGetAllocatedWidth(w.drawingArea))
	height := int(w.api.widgetGetAllocatedHeight(w.drawingArea))
	scale := int(w.api.widgetGetScaleFactor(w.drawingArea))
	if width > 0 && height > 0 {
		if scale < 1 {
			scale = 1
		}
		w.callbacks.Size(width, height, scale)
	}
}

func (w *gtkWindow) buttonEvent(event uintptr, kind int) int32 {
	var button uint32
	if w.api.eventGetButton(event, &button) == 0 || button != 1 {
		return 0
	}
	return w.pointerEvent(event, kind)
}

func (w *gtkWindow) pointerEvent(event uintptr, kind int) int32 {
	if w.callbacks.Pointer == nil {
		return 0
	}
	var x, y float64
	if w.api.eventGetCoords(event, &x, &y) == 0 {
		return 0
	}
	if w.callbacks.Pointer(x, y, kind) {
		return 1
	}
	return 0
}

func (w *gtkWindow) scrollEvent(event uintptr) int32 {
	if w.callbacks.Scroll == nil {
		return 0
	}
	var dx, dy float64
	if w.api.eventGetScrollDeltas(event, &dx, &dy) != 0 {
		_ = dx
		w.scrollRemainder += dy
		delta := int(w.scrollRemainder)
		w.scrollRemainder -= float64(delta)
		if delta == 0 || w.callbacks.Scroll(delta) {
			return 1
		}
		return 0
	}
	var direction int32
	if w.api.eventGetScrollDirection(event, &direction) == 0 {
		return 0
	}
	switch direction {
	case 0: // GDK_SCROLL_UP
		if w.callbacks.Scroll(-1) {
			return 1
		}
	case 1: // GDK_SCROLL_DOWN
		if w.callbacks.Scroll(1) {
			return 1
		}
	}
	return 0
}

// iterate waits for one GTK event. wake posts a thread-safe GLib idle source to
// wake this call when work arrives from a Go goroutine.
func (w *gtkWindow) iterate() {
	if !w.destroyed.Load() {
		w.api.mainIterationDo(1)
	}
}

func (w *gtkWindow) wake() {
	if w.destroyed.Load() || !w.idleQueued.CompareAndSwap(false, true) {
		return
	}
	if w.api.gIdleAdd(w.idleCallback, 0) == 0 {
		w.idleQueued.Store(false)
	}
}

func (w *gtkWindow) queueDraw() {
	if !w.destroyed.Load() {
		w.api.widgetQueueDraw(w.drawingArea)
	}
}

// syncSearch runs on the GTK thread, outside the renderer lock.
func (w *gtkWindow) syncSearch(editing bool, query string) {
	if w.im == 0 || w.destroyed.Load() {
		return
	}
	if editing != w.editing {
		w.editing = editing
		if !editing {
			w.api.imFocusOut(w.im)
			return
		}
		w.api.imFocusIn(w.im)
	} else if !editing || query == w.query {
		return
	}
	w.query = query
	w.api.imSurrounding(w.im, query, int32(len(query)), int32(len(query)))
}

func (w *gtkWindow) close() {
	if w.im != 0 {
		w.editing = false
		w.api.imSetWindow(w.im, 0)
		w.api.unref(w.im)
		w.im = 0
	}
	if w.destroyed.Swap(true) {
		return
	}
	w.api.widgetDestroy(w.window)
}

// paint presents a Cairo ARGB32 surface over the Go pixel slice. The bytes are
// BGRA on little-endian systems and must already be premultiplied. Cairo keeps
// a reference to its source pattern, so save/restore releases that reference
// before the temporary image surface is destroyed.
func (w *gtkWindow) paint(cr uintptr, pixels []byte, width, height, stride, scale int) {
	if cr == 0 || width <= 0 || height <= 0 || stride < width*4 || len(pixels) < stride*height {
		return
	}
	if scale < 1 {
		scale = 1
	}
	surface := w.api.cairoImageSurfaceCreate(unsafe.Pointer(&pixels[0]), 0, int32(width), int32(height), int32(stride)) // CAIRO_FORMAT_ARGB32
	if surface == 0 {
		runtime.KeepAlive(pixels)
		return
	}
	defer func() {
		w.api.cairoSurfaceDestroy(surface)
		runtime.KeepAlive(pixels)
	}()
	if w.api.cairoSurfaceStatus(surface) != 0 {
		return
	}
	w.api.cairoSurfaceSetScale(surface, float64(scale), float64(scale))
	w.api.cairoSave(cr)
	w.api.cairoSetSourceSurface(cr, surface, 0, 0)
	w.api.cairoPaint(cr)
	w.api.cairoRestore(cr)
}
