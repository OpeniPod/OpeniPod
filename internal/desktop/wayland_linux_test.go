//go:build linux && (amd64 || arm64)

package desktop

import (
	"bytes"
	"image"
	"testing"

	"github.com/OpeniPod/OpeniPod/internal/app"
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
