package ui

import (
	"image"
	"image/color"
	"math"
)

func (d *Display) renderCassetteBackground(img *image.RGBA, base color.RGBA) {
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		ly := (float64(y) + .5) / d.scaleY
		dy := (ly - float64(d.canvasSize.Y)*.30) / 280
		rowHash := uint32(int(ly*2)) * 668265263
		offset := img.PixOffset(img.Bounds().Min.X, y)
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			lx := (float64(x) + .5) / d.scaleX
			dx := (lx - 170) / 210
			glow := math.Exp(-(dx*dx + dy*dy) * 2)
			h := uint32(int(lx*2))*374761393 + rowHash
			h = (h ^ (h >> 13)) * 1274126177
			grain := float64(int((h^(h>>16))&15)-7) * .7
			channel := func(v uint8, light float64) uint8 { return uint8(max(0, min(255, float64(v)+light*glow+grain))) }
			pixel := img.Pix[offset : offset+4]
			pixel[0], pixel[1], pixel[2], pixel[3] = channel(base.R, 17), channel(base.G, 11), channel(base.B, 29), 255
			offset += 4
		}
	}
}
