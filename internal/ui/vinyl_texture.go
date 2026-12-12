package ui

import (
	"encoding/binary"
	"image"
	"math"
)

// A record does not rotate during a slide. Translate the cached pixels with
// horizontal interpolation rather than sampling its source texture again.
func translateVinylTexture(dst, src *image.RGBA, offset float64) {
	shift := int(math.Floor(offset))
	weight := uint32((offset - float64(shift)) * 256)
	bounds := src.Bounds().Add(image.Pt(shift, 0))
	if weight != 0 {
		bounds.Max.X++
	}
	bounds = bounds.Intersect(dst.Bounds())
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		d := dst.PixOffset(bounds.Min.X, y)
		row := src.Pix[src.PixOffset(src.Bounds().Min.X, y):][:src.Bounds().Dx()*4]
		previous := uint32(0)
		x := (bounds.Min.X - shift - src.Bounds().Min.X) * 4
		if x > 0 {
			previous = binary.LittleEndian.Uint32(row[x-4:])
		}
		for end := x + bounds.Dx()*4; x < end; x, d = x+4, d+4 {
			current := uint32(0)
			if x < len(row) {
				current = binary.LittleEndian.Uint32(row[x:])
			}
			pixel := current
			if weight != 0 {
				pixel = lerpVinylPixel(current, previous, weight)
			}
			previous = current
			if pixel != 0 {
				blendVinylTexturePixel(dst.Pix[d:], pixel)
			}
		}
	}
}

func blendVinylTexturePixel(dst []byte, pixel uint32) {
	if alpha := pixel >> 24; alpha < 255 {
		pixel = overVinylPixel(pixel, binary.LittleEndian.Uint32(dst), 255-alpha)
	}
	binary.LittleEndian.PutUint32(dst, pixel)
}
