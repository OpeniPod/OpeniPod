package ui

import (
	"image"
	"image/color"
	"math"
)

func (d *Display) renderCassetteBackground(img *image.RGBA) {
	base := color.RGBAModel.Convert(d.themeColor(colorBackground)).(color.RGBA)
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			lx, ly := (float64(x)+.5)/d.scaleX, (float64(y)+.5)/d.scaleY
			dx, dy := (lx-170)/210, (ly-float64(d.canvasSize.Y)*.30)/280
			glow := math.Exp(-(dx*dx + dy*dy) * 2)
			h := uint32(int(lx*2))*374761393 + uint32(int(ly*2))*668265263
			h = (h ^ (h >> 13)) * 1274126177
			grain := float64(int((h^(h>>16))&15)-7) * .7
			channel := func(v uint8, light float64) uint8 { return uint8(max(0, min(255, float64(v)+light*glow+grain))) }
			img.SetRGBA(x, y, color.RGBA{R: channel(base.R, 17), G: channel(base.G, 11), B: channel(base.B, 29), A: 255})
		}
	}
}
