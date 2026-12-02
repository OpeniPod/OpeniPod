package ui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"

	"github.com/OpeniPod/OpeniPod/internal/app"
)

const statusBarHeight = 18

func (d *Display) renderStatus(img *image.RGBA, state app.AppState) {
	battery := state.Battery
	level := "--%"
	if battery.Known {
		level = fmt.Sprintf("%d%%", battery.Percent)
	}
	label := level
	switch {
	case battery.StatusKnown && battery.Charging:
		label += "  Charging"
	case battery.StatusKnown:
		label += "  Not charging"
	case battery.Known:
		label += "  ?"
	}

	if state.StatusShadeOpen {
		draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{A: 144}), image.Point{}, draw.Over)
		d.fillRect(img, image.Rect(0, statusBarHeight, ScreenWidth, 120), colorPanel)
		d.drawText(img, d.bodyFace, "Battery", margin, 41, colorText)
		if !battery.Known {
			level = "Charge level unavailable"
		}
		d.drawText(img, d.bodyFace, level, margin, 65, colorText)
		status := "Charging status unavailable"
		if battery.StatusKnown {
			status = "Not charging"
			if battery.Charging {
				status = "Charging"
			}
		}
		d.drawText(img, d.smallFace, status, margin, 85, colorMuted)
		d.drawText(img, d.smallFace, "Tap or swipe up to close", margin, 107, colorMuted)
	}
	d.fillRect(img, image.Rect(0, 0, ScreenWidth, statusBarHeight), colorPanel)
	d.drawText(img, d.smallFace, "OPENIPOD", margin, 13, colorAccent)
	d.drawText(img, d.smallFace, label, contentRight-measure(d.smallFace, label), 13, colorText)
}
