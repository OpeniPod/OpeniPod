package ui

import (
	"image"
	"image/draw"

	xdraw "golang.org/x/image/draw"
)

type trackThumbnail struct {
	source *image.RGBA
	crop   image.Rectangle
	pixels *image.RGBA
}

// Reuse scaled artwork for overlapping rows and the mini-player. The library
// supplies immutable RGBA images, so replacement artwork has a new identity.
type trackThumbnails struct {
	entries [16]trackThumbnail
	next    int
}

func (c *trackThumbnails) draw(dst *image.RGBA, bounds image.Rectangle, artwork image.Image, crop image.Rectangle) {
	size := bounds.Size()
	if size.X <= 0 || size.Y <= 0 {
		return
	}
	source, cacheable := artwork.(*image.RGBA)
	if !cacheable || size.X > 256 || size.Y > 256 {
		xdraw.BiLinear.Scale(dst, bounds, artwork, crop, draw.Src, nil)
		return
	}
	for i := range c.entries {
		entry := &c.entries[i]
		if entry.source == source && entry.crop == crop && entry.pixels.Bounds().Size() == size {
			draw.Draw(dst, bounds, entry.pixels, image.Point{}, draw.Src)
			return
		}
	}
	pixels := image.NewRGBA(image.Rectangle{Max: size})
	xdraw.BiLinear.Scale(pixels, pixels.Bounds(), artwork, crop, draw.Src, nil)
	c.entries[c.next] = trackThumbnail{source: source, crop: crop, pixels: pixels}
	c.next = (c.next + 1) % len(c.entries)
	draw.Draw(dst, bounds, pixels, image.Point{}, draw.Src)
}
