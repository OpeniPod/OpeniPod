package ui

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"time"

	"golang.org/x/image/vector"
)

const (
	backHoverDuration = 150 * time.Millisecond
	backHoverAlpha    = 36
)

type backHoverAnimation struct {
	hovered   bool
	from      float64
	start     time.Time
	nextFrame time.Time
}

func (a *backHoverAnimation) opacity(now time.Time) float64 {
	var target float64
	if a.hovered {
		target = 1
	}
	if a.start.IsZero() || !now.Before(a.start.Add(backHoverDuration)) {
		return target
	}
	progress := max(0, float64(now.Sub(a.start))/float64(backHoverDuration))
	eased := progress * progress * (3 - 2*progress)
	return a.from + (target-a.from)*eased
}

// SetBackHovered starts the transition only when the pointer crosses the button.
func (d *Display) SetBackHovered(hovered bool) bool {
	a := d.backHover
	if a.hovered == hovered {
		return false
	}
	now := time.Now()
	a.from, a.start, a.hovered = a.opacity(now), now, hovered
	return true
}

// ResetBackHover clears the transition when its layout is replaced.
func (d *Display) ResetBackHover() { *d.backHover = backHoverAnimation{} }

func (d *Display) renderBackHeader(img *image.RGBA, bounds image.Rectangle, now time.Time) {
	a := d.backHover
	a.nextFrame = time.Time{}
	if end := a.start.Add(backHoverDuration); now.Before(end) {
		a.nextFrame = now.Add(time.Second / 60)
		if end.Before(a.nextFrame) {
			a.nextFrame = end
		}
	}

	if alpha := uint8(math.Round(a.opacity(now) * backHoverAlpha)); alpha > 0 {
		background := color.NRGBA{R: 0xC4, G: 0xBA, B: 0xB0, A: alpha}
		d.drawRoundedRect(img, bounds.Inset(2), 8, background, draw.Over)
	}

	const iconSize = 16
	center := bounds.Min.Add(bounds.Size().Div(2))
	icon := scaleRect(image.Rect(center.X-iconSize/2, center.Y-iconSize/2,
		center.X+iconSize/2, center.Y+iconSize/2), d.scaleX, d.scaleY)
	path := vector.NewRasterizer(icon.Dx(), icon.Dy())
	sx, sy := float32(icon.Dx())/iconSize, float32(icon.Dy())/iconSize
	// A 2 px stroke around (11,2), (5,8), (11,14).
	const diagonal = 0.70710678
	path.MoveTo((11-diagonal)*sx, (2-diagonal)*sy)
	path.LineTo((5-diagonal)*sx, (8-diagonal)*sy)
	path.QuadTo((5-2*diagonal)*sx, 8*sy, (5-diagonal)*sx, (8+diagonal)*sy)
	path.LineTo((11-diagonal)*sx, (14+diagonal)*sy)
	path.QuadTo(11*sx, (14+2*diagonal)*sy, (11+diagonal)*sx, (14+diagonal)*sy)
	path.QuadTo((11+2*diagonal)*sx, 14*sy, (11+diagonal)*sx, (14-diagonal)*sy)
	path.LineTo((5+2*diagonal)*sx, 8*sy)
	path.LineTo((11+diagonal)*sx, (2+diagonal)*sy)
	path.QuadTo((11+2*diagonal)*sx, 2*sy, (11+diagonal)*sx, (2-diagonal)*sy)
	path.QuadTo(11*sx, (2-2*diagonal)*sy, (11-diagonal)*sx, (2-diagonal)*sy)
	path.ClosePath()
	path.Draw(img, icon, image.NewUniform(d.themeColor(colorText)), image.Point{})
}
