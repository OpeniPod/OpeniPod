//go:build linux && (amd64 || arm64)

package desktop

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/OpeniPod/OpeniPod/internal/app"
)

func TestCairoRedrawOnlyConvertsChangedRows(t *testing.T) {
	frame := image.NewRGBA(image.Rect(0, 0, 9, 13))
	frame.SetRGBA(0, 0, color.RGBA{12, 13, 14, 255})
	pixels := updateCairoPixels(nil, frame, image.Rectangle{})
	want := cairoPixels(nil, frame)
	if !bytes.Equal(pixels, want) {
		t.Fatal("missing full conversion on first frame")
	}
	frame.SetRGBA(5, 7, color.RGBA{155, 89, 12, 255})
	frame.SetRGBA(0, 0, color.RGBA{})
	pixels = updateCairoPixels(pixels, frame, image.Rect(4, 6, 6, 9))
	frame.SetRGBA(0, 0, color.RGBA{12, 13, 14, 255})
	if !bytes.Equal(pixels, cairoPixels(nil, frame)) {
		t.Fatal("partial redraw touched pixels outside the damage region")
	}
}

func TestUnpaintedAnimationDoesNotBlockStateUpdates(t *testing.T) {
	w, _ := newTestWindow(t)
	requests := 0
	w.frameReady = func() { requests++ }
	state := app.AppState{Screen: app.ScreenHome}
	if err := w.Render(state); err != nil {
		t.Fatal(err)
	}
	if err := w.RenderAnimation(); err != nil || requests != 1 {
		t.Fatalf("extra pending frame = %d, %v", requests, err)
	}
	state.Screen = app.ScreenTracks
	if err := w.Render(state); err != nil || requests != 2 || w.lastState.Screen != state.Screen || w.dirty != w.frame.Bounds() {
		t.Fatalf("state update: requests %d, error %v", requests, err)
	}
	w.dirty = image.Rectangle{}
	if err := w.RenderAnimation(); err != nil || requests != 3 {
		t.Fatalf("redraw after painting: %d, %v", requests, err)
	}
}
