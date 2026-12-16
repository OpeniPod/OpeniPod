package ui

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"testing"

	"golang.org/x/image/math/f64"
)

func TestMovingVinylKeepsLabelAndRimAtNativeResolution(t *testing.T) {
	display := newTestDisplay(t)
	record := display.vinylImage(parseThemeColor("#C49391"))
	region := image.Rect(30, 40, 830, 840)
	cx, cy, radius := 430.0, 440.0, 400.0
	scale := 2 * radius / float64(record.Bounds().Dx())
	a, b := math.Cos(.54)*scale, math.Sin(.54)*scale
	sourceCenter := float64(record.Bounds().Dx()) / 2
	transform := f64.Aff3{a, -b, cx - (a-b)*sourceCenter, b, a, cy - (b+a)*sourceCenter}
	bounds := image.Rect(0, 0, 860, 880)
	native, moving := image.NewRGBA(bounds), image.NewRGBA(bounds)
	for _, img := range []*image.RGBA{native, moving} {
		draw.Draw(img, bounds, image.NewUniform(color.RGBA{R: 32, G: 26, B: 21, A: 255}), image.Point{}, draw.Src)
	}
	transformVinyl(native, transform, record, record.Bounds(), display.vinyl.discRadius)
	var highlight vinylHighlight
	highlight.draw(native, cx, cy, radius-1)
	var layer vinylDiscLayer
	layer.draw(moving, record, transform, display.vinyl.discRadius, region, 0, true)
	if layer.grooves == nil || layer.grooves.Bounds().Dx() >= region.Dx() {
		t.Fatal("large moving record did not use a smaller groove texture")
	}
	var total, count int
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			original, reduced := native.RGBAAt(x, y), moving.RGBAAt(x, y)
			distance := math.Hypot(float64(x)+.5-cx, float64(y)+.5-cy)
			if distance < .41*radius || distance >= .89*radius {
				if original != reduced {
					t.Fatalf("native label or rim changed at (%d,%d): %v vs %v", x, y, original, reduced)
				}
			} else {
				total += absInt(int(original.R)-int(reduced.R)) +
					absInt(int(original.G)-int(reduced.G)) + absInt(int(original.B)-int(reduced.B))
				count += 3
			}
		}
	}
	if mean := float64(total) / float64(count); mean > 2 {
		t.Fatalf("average groove colour difference = %.2f levels, want at most 2", mean)
	}
}

func TestVinylPlatterAndStillRecordReuseLayers(t *testing.T) {
	display := newTestDisplay(t)
	img := image.NewRGBA(image.Rect(0, 0, 260, 260))
	region := image.Rect(30, 30, 230, 230)
	platter := &display.vinyl.platterLayer
	platter.draw(img, display.vinyl.platter, region, 130, 130)
	initialPlatter := platter.pixels
	platter.draw(img, display.vinyl.platter, region, 130, 130)
	if platter.pixels != initialPlatter {
		t.Fatal("identical platter geometry rebuilt the layer")
	}

	disc := &display.vinyl.discLayer
	record := display.vinylImage(parseThemeColor("#C49391"))
	transform := f64.Aff3{.15, 0, 36, 0, .15, 36}
	disc.draw(img, record, transform, display.vinyl.discRadius, region, 0, false)
	initialDisc := disc.stillPixels
	disc.draw(img, record, transform, display.vinyl.discRadius, region, -13.5, false)
	if disc.stillPixels != initialDisc {
		t.Fatal("fractional slide rebuilt the stationary record")
	}
	other := display.vinylImage(parseThemeColor("#AAB394"))
	disc.draw(img, other, transform, display.vinyl.discRadius, region, 0, false)
	if disc.stillPixels == initialDisc {
		t.Fatal("record retained the previous track colour")
	}
}
