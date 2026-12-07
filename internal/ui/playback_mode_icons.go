package ui

import (
	"image"
	"image/color"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"golang.org/x/image/vector"
)

func (d *Display) modeIconColor(active bool) color.Color {
	if active {
		return colorAccent
	}
	return colorMuted
}

func (d *Display) renderRepeatIcon(img *image.RGBA, bounds image.Rectangle, mode app.RepeatMode) {
	tint := d.modeIconColor(mode != app.RepeatOff)
	d.drawTintedVectorIcon(img, bounds, tint, func(r *vector.Rasterizer, size float32) {
		for _, reverse := range []bool{false, true} {
			point := func(x, y float32) (float32, float32) {
				if reverse {
					x, y = 24-x, 24-y
				}
				return x * size / 24, y * size / 24
			}
			move := func(x, y float32) { x, y = point(x, y); r.MoveTo(x, y) }
			line := func(x, y float32) { x, y = point(x, y); r.LineTo(x, y) }
			curve := func(x, y, endX, endY float32) {
				x, y = point(x, y)
				endX, endY = point(endX, endY)
				r.QuadTo(x, y, endX, endY)
			}
			move(4, 12.5)
			curve(2.5, 12.5, 2.5, 11)
			line(2.5, 9)
			curve(2.5, 4, 7.5, 4)
			line(16, 4)
			line(16, 1.5)
			curve(16, 1, 16.6, 1.5)
			line(22, 5)
			curve(22.7, 5.5, 22, 6)
			line(16.6, 9.5)
			curve(16, 10, 16, 9.5)
			line(16, 7)
			line(7.5, 7)
			curve(5.5, 7, 5.5, 9)
			line(5.5, 11)
			curve(5.5, 12.5, 4, 12.5)
			r.ClosePath()
		}
	})
	if mode == app.RepeatOne {
		d.modernCenteredText(img, d.smallFace, "1", bounds, (bounds.Min.Y+bounds.Max.Y)/2+3, tint)
	}
	if mode != app.RepeatOff {
		d.modernCircle(img, (bounds.Min.X+bounds.Max.X)/2, bounds.Max.Y-2, 1, tint)
	}
}

func (d *Display) renderShuffleIcon(img *image.RGBA, bounds image.Rectangle, active bool) {
	tint := d.modeIconColor(active)
	d.drawTintedVectorIcon(img, bounds, tint, func(r *vector.Rasterizer, size float32) {
		u := size / 24
		move := func(x, y float32) { r.MoveTo(x*u, y*u) }
		line := func(x, y float32) { r.LineTo(x*u, y*u) }
		curve := func(x, y, endX, endY float32) { r.QuadTo(x*u, y*u, endX*u, endY*u) }
		move(3, 18)
		line(7, 18)
		curve(8, 18, 9, 17)
		line(15, 7)
		curve(16, 6, 18, 6)
		line(19, 6)
		line(19, 3)
		line(23, 7.5)
		line(19, 12)
		line(19, 9)
		line(18, 9)
		curve(17, 9, 16, 10)
		line(10, 20)
		curve(9, 21, 7, 21)
		line(3, 21)
		curve(1.5, 21, 1.5, 19.5)
		curve(1.5, 18, 3, 18)
		r.ClosePath()

		move(3, 4)
		line(7, 4)
		curve(9, 4, 11, 7)
		line(11.5, 8)
		line(9.5, 11)
		line(8, 8)
		curve(7.5, 7, 6.5, 7)
		line(3, 7)
		curve(1.5, 7, 1.5, 5.5)
		curve(1.5, 4, 3, 4)
		r.ClosePath()

		move(14, 13)
		line(16, 16)
		curve(17, 17, 18, 17)
		line(19, 17)
		line(19, 14)
		line(23, 18.5)
		line(19, 23)
		line(19, 20)
		line(18, 20)
		curve(16, 20, 14.5, 18)
		line(12.5, 15)
		r.ClosePath()
	})
	if active {
		d.modernCircle(img, (bounds.Min.X+bounds.Max.X)/2, bounds.Max.Y-2, 1, tint)
	}
}
