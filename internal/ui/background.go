package ui

import (
	"image"
	"image/color"
	"image/draw"
)

type backgroundGeometry struct {
	size           image.Point
	canvasHeight   int
	scaleX, scaleY float64
	base           color.RGBA
	artwork        image.Rectangle
	cassette       bool
}

// Keep one background per display. It is shared by the per-frame renderer copy
// and remains separate from the returned image, which the caller can retain.
type displayBackground struct {
	geometry backgroundGeometry
	image    *image.RGBA
}

func (d *Display) drawBackground(img *image.RGBA, layout screenLayout, cassette bool) {
	geometry := backgroundGeometry{
		size: img.Bounds().Size(), canvasHeight: d.canvasSize.Y,
		scaleX: d.scaleX, scaleY: d.scaleY,
		base:     color.RGBAModel.Convert(d.themeColor(colorBackground)).(color.RGBA),
		cassette: cassette,
	}
	if !cassette {
		geometry.artwork = layout.artwork
	}
	if d.background.image == nil || d.background.geometry != geometry {
		background := image.NewRGBA(img.Bounds())
		drawBands(background.Bounds(), func(bounds image.Rectangle) {
			band := background.SubImage(bounds).(*image.RGBA)
			if cassette {
				d.renderCassetteBackground(band, geometry.base)
			} else {
				d.renderGradientBackground(band, layout, geometry.base)
			}
		})
		*d.background = displayBackground{geometry: geometry, image: background}
	}
	draw.Draw(img, img.Bounds(), d.background.image, image.Point{}, draw.Src)
}
