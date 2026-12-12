package ui

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/OpeniPod/OpeniPod/internal/theme"
)

func TestDrawBackgroundAfterThemeAndLayoutChanges(t *testing.T) {
	defaultColors := theme.Default().Colors
	customColors := defaultColors
	customColors.Background = "#534640"
	display := Display{background: &displayBackground{}}
	for _, tc := range []struct {
		name     string
		palette  *theme.Colors
		artwork  image.Rectangle
		cassette bool
		scale    float64
	}{
		{name: "menu", palette: &defaultColors, scale: 1},
		{name: "artwork", palette: &defaultColors, artwork: image.Rect(30, 25, 210, 205), scale: 1},
		{name: "palette", palette: &customColors, artwork: image.Rect(30, 25, 210, 205), scale: 1},
		{name: "cassette", palette: &customColors, cassette: true, scale: 1},
		{name: "resize", palette: &customColors, cassette: true, scale: 1.5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			display.scaleX, display.scaleY = tc.scale, tc.scale
			display.canvasSize = image.Pt(ScreenWidth, ScreenHeight)
			display.palette = tc.palette
			bounds := scaleRect(image.Rectangle{Max: display.canvasSize}, tc.scale, tc.scale)
			layout := screenLayout{artwork: tc.artwork}
			want := image.NewRGBA(bounds)
			base := parseThemeColor(tc.palette.Background)
			if tc.cassette {
				display.renderCassetteBackground(want, base)
			} else {
				display.renderGradientBackground(want, layout, base)
			}
			got := image.NewRGBA(bounds)
			display.drawBackground(got, layout, tc.cassette)
			if !bytes.Equal(got.Pix, want.Pix) {
				t.Fatal("draw used stale background pixels")
			}
			got.SetRGBA(0, 0, color.RGBA{})
			display.drawBackground(got, layout, tc.cassette)
			if !bytes.Equal(got.Pix, want.Pix) {
				t.Fatal("drawing over a frame changed the cached background")
			}
		})
	}
}
