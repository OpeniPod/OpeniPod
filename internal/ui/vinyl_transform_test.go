package ui

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"testing"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/theme"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
)

func TestVinylTransformMatchesBilinearComposition(t *testing.T) {
	src := image.NewRGBA(image.Rect(3, 5, 37, 32))
	for y := 7; y < 30; y++ {
		for x := 5; x < 35; x++ {
			src.Set(x, y, color.NRGBA{R: uint8(x * 7), G: uint8(y * 8), B: 123, A: uint8((x*13 + y*3) % 256)})
		}
	}
	for _, tc := range []struct {
		name  string
		angle float64
		scale float64
		x, y  float64
	}{
		{"native", 0, 1, 0, 0},
		{"scaled", 0, 1.8, -9.25, 4.5},
		{"rotated and clipped", .63, 1.4, 33.25, -12.5},
		{"downscaled and clipped", -.84, .45, -1.5, 23.75},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bounds := image.Rect(2, 4, 59, 52)
			want, got := image.NewRGBA(bounds), image.NewRGBA(bounds)
			background := image.NewUniform(color.RGBA{R: 18, G: 35, B: 53, A: 160})
			draw.Draw(want, bounds, background, image.Point{}, draw.Src)
			copy(got.Pix, want.Pix)
			a, b := math.Cos(tc.angle)*tc.scale, math.Sin(tc.angle)*tc.scale
			transform := f64.Aff3{a, -b, tc.x, b, a, tc.y}
			if tc.name == "native" {
				target := src.Bounds().Intersect(bounds)
				draw.Draw(want, target, src, target.Min, draw.Over)
			} else {
				xdraw.ApproxBiLinear.Transform(want, transform, src, src.Bounds(), draw.Over, nil)
			}
			transformVinyl(got, transform, src, vinylAlphaBounds(src), 0)
			for i, value := range want.Pix {
				if absInt(int(got.Pix[i])-int(value)) > 2 {
					t.Fatalf("channel %d = %d, reference = %d", i, got.Pix[i], value)
				}
			}
		})
	}
}

func TestRenderPixelsIntoReusesFrameWithoutLeavingPreviousPixels(t *testing.T) {
	display := newTestDisplay(t)
	size := image.Pt(ScreenWidth, ScreenHeight)
	home := themeUITestState(theme.Default(), app.ScreenHome)
	frame := display.RenderPixels(home, size, size)
	tracks := home
	tracks.Screen = app.ScreenTracks
	reused := display.RenderPixelsInto(frame, tracks, size, size)
	if reused != frame {
		t.Fatal("matching frame buffer was not reused")
	}
	want := display.RenderPixels(tracks, size, size)
	if !imagesEqualInRect(reused, want, want.Bounds()) {
		t.Fatal("reused frame differs from a fresh render")
	}
	large := size.Mul(2)
	if resized := display.RenderPixelsInto(reused, tracks, size, large); resized == reused || resized.Bounds().Size() != large {
		t.Fatal("resize did not allocate a matching buffer")
	}
}
