//go:build linux && (amd64 || arm64)

package desktop

import (
	"bytes"
	"context"
	"image"
	"testing"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"golang.org/x/mobile/event/key"
	"golang.org/x/mobile/event/mouse"
)

func TestNativeScaleRendersMorePixelsWithoutMovingTouchControls(t *testing.T) {
	window, _ := newTestWindow(t)
	window.frameReady = func() {}
	size := image.Pt(360, 608)
	if err := window.resizeWithScale(size, 2); err != nil {
		t.Fatal(err)
	}
	state := app.AppState{Screen: app.ScreenHome}
	if err := window.Render(state); err != nil {
		t.Fatal(err)
	}
	if got := window.frame.Bounds().Size(); got != image.Pt(720, 1216) {
		t.Fatalf("frame pixels = %v, want (720,1216)", got)
	}

	want := app.ItemActivated{Screen: app.ScreenHome, Index: 0}
	click := clickControl(t, state, want, size)
	window.pointerEvent(click)
	click.Direction = mouse.DirRelease
	if got := window.pointerEvent(click); got != want {
		t.Fatalf("touch at logical window coordinates = %v, want %v", got, want)
	}
}

func TestCairoPixelsUseNativeARGBByteOrder(t *testing.T) {
	frame := image.NewRGBA(image.Rect(0, 0, 2, 1))
	copy(frame.Pix, []byte{1, 2, 3, 255, 4, 5, 6, 127})
	reuse := make([]byte, 0, len(frame.Pix))
	got := cairoPixels(reuse, frame)
	if !bytes.Equal(got, []byte{3, 2, 1, 255, 6, 5, 4, 127}) {
		t.Fatalf("Cairo bytes = %v", got)
	}
	if &got[0] != &reuse[:1][0] {
		t.Fatal("conversion did not reuse the presentation buffer")
	}
}

func TestWaylandKeyEventFromGDKUsesUnicodeText(t *testing.T) {
	const cyrillicYaKeysym = 0x06d1
	event := waylandKeyEventFromGDK(cyrillicYaKeysym, 0, func(keyval uint32) uint32 {
		if keyval != cyrillicYaKeysym {
			t.Fatalf("GDK keyval = %#x, want %#x", keyval, cyrillicYaKeysym)
		}
		return 'я'
	})
	if event.Code != key.CodeUnknown || event.Rune != 'я' {
		t.Fatalf("Wayland key event = %#v, want unknown code with Cyrillic Rune", event)
	}
	window, _ := newTestWindow(t)
	if got := window.keyAction(event); got != (app.TextEntered{Text: "я"}) {
		t.Fatalf("translated event = %#v, want Cyrillic text", got)
	}
}

func TestWaylandKeyEventFromGDKLeavesInvalidUnicodeRuneEmpty(t *testing.T) {
	event := waylandKeyEventFromGDK(0xff08, 0, func(uint32) uint32 { return 0xd800 })
	if event.Rune != 0 || event.Code != key.CodeDeleteBackspace {
		t.Fatalf("Wayland backspace event = %#v, want backspace code without Rune", event)
	}
	window, _ := newTestWindow(t)
	if got := window.keyAction(event); got != (app.SearchBackspace{}) {
		t.Fatalf("translated event = %#v, want SearchBackspace", got)
	}
}

func TestWaylandInputEnqueuePreservesOrderWhenFull(t *testing.T) {
	input := make(waylandInput, 1)
	first, second := app.Scroll{Delta: 1}, app.TextEntered{Text: "я"}
	if !input.enqueue(context.Background(), first) {
		t.Fatal("first event was not enqueued")
	}

	queued := make(chan bool, 1)
	go func() { queued <- input.enqueue(context.Background(), second) }()
	if got := <-input; got != first {
		t.Fatalf("first queued event = %#v, want %#v", got, first)
	}
	if !<-queued {
		t.Fatal("second event was not enqueued after space became available")
	}
	if got := <-input; got != second {
		t.Fatalf("second queued event = %#v, want %#v", got, second)
	}
}

func TestWaylandInputEnqueueStopsOnCancellationWhenFull(t *testing.T) {
	input := make(waylandInput, 1)
	if !input.enqueue(context.Background(), app.Scroll{Delta: 1}) {
		t.Fatal("first event was not enqueued")
	}
	ctx, cancel := context.WithCancel(context.Background())
	queued := make(chan bool, 1)
	go func() { queued <- input.enqueue(ctx, app.TextEntered{Text: "я"}) }()
	cancel()
	if <-queued {
		t.Fatal("enqueue succeeded after cancellation with a full input buffer")
	}
}

func TestCairoDirtyRegionOddWidth(t *testing.T) {
	frame := image.NewRGBA(image.Rect(0, 0, 8, 5))
	for i := range frame.Pix {
		frame.Pix[i] = byte(i)
	}
	dirty := image.Rect(1, 1, 6, 4)
	dst := bytes.Repeat([]byte{199}, len(frame.Pix))
	want := bytes.Clone(dst)
	for y := dirty.Min.Y; y < dirty.Max.Y; y++ {
		for x := dirty.Min.X; x < dirty.Max.X; x++ {
			i := frame.PixOffset(x, y)
			c := frame.RGBAAt(x, y)
			copy(want[i:], []byte{c.B, c.G, c.R, c.A})
		}
	}
	if got := updateCairoPixels(dst, frame, dirty); !bytes.Equal(got, want) {
		t.Fatal("incorrect conversion or pixels changed outside the dirty area")
	}
}

func BenchmarkCairoAnimation(b *testing.B) {
	frame := image.NewRGBA(image.Rect(0, 0, 720, 1218))
	dst := make([]byte, len(frame.Pix))
	dirty := image.Rect(0, 48, 720, 672)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dst = updateCairoPixels(dst, frame, dirty)
	}
}

func TestSearchInputFocusAndUTF8Cursor(t *testing.T) {
	var focus, updates int
	w := gtkWindow{im: 1, api: &gtkAPI{
		imFocusIn:  func(uintptr) { focus++ },
		imFocusOut: func(uintptr) { focus-- },
		imSurrounding: func(_ uintptr, query string, size, cursor int32) {
			updates++
			if int(size) != len(query) || cursor != size {
				t.Fatalf("cursor must follow UTF-8 bytes: %q, %d/%d", query, cursor, size)
			}
		},
	}}
	w.syncSearch(true, "")
	w.syncSearch(true, "mayot-клип")
	w.syncSearch(true, "mayot-клип")
	if focus != 1 || updates != 2 {
		t.Fatalf("focus %d, updates %d", focus, updates)
	}
	w.syncSearch(false, "")
	if focus != 0 {
		t.Fatal("leaving search did not dismiss the keyboard")
	}
}
