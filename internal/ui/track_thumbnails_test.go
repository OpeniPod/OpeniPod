package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"testing"

	xdraw "golang.org/x/image/draw"
)

func TestTrackThumbnailsMatchUncachedScaling(t *testing.T) {
	artwork := image.NewRGBA(image.Rect(3, 5, 65, 77))
	for y := artwork.Rect.Min.Y; y < artwork.Rect.Max.Y; y++ {
		for x := artwork.Rect.Min.X; x < artwork.Rect.Max.X; x++ {
			artwork.Set(x, y, color.NRGBA{R: uint8(x * 3), G: uint8(y * 3), A: uint8(x + y)})
		}
	}
	replacement := image.NewRGBA(artwork.Bounds())
	draw.Draw(replacement, replacement.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	var cache trackThumbnails
	crop := image.Rect(3, 10, 65, 72)
	for _, tc := range []struct {
		artwork      image.Image
		bounds, crop image.Rectangle
	}{
		{artwork, image.Rect(8, 8, 32, 32), crop},
		{artwork, image.Rect(-2, 67, 22, 91), crop},
		{artwork, image.Rect(8, 8, 40, 40), crop},
		{artwork, image.Rect(8, 8, 40, 40), crop.Inset(2)},
		{replacement, image.Rect(8, 8, 32, 32), crop},
	} {
		want, got := image.NewRGBA(image.Rect(0, 0, 80, 80)), image.NewRGBA(image.Rect(0, 0, 80, 80))
		xdraw.BiLinear.Scale(want, tc.bounds, tc.artwork, tc.crop, draw.Src, nil)
		cache.draw(got, tc.bounds, tc.artwork, tc.crop)
		if !bytes.Equal(got.Pix, want.Pix) {
			t.Fatalf("cached thumbnail at %v differs from direct scaling", tc.bounds)
		}
	}
}
