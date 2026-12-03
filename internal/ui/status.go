package ui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"

	"github.com/OpeniPod/OpeniPod/internal/app"
)

const statusBarHeight = 18

type shadeLayout struct {
	left, right int
	brightness  image.Rectangle
	volumeDown  image.Rectangle
	volumeUp    image.Rectangle
}

func shadeGeometry(width int) shadeLayout {
	left := max((width-360)/2, 0) + 16
	right := width - left
	return shadeLayout{
		left: left, right: right,
		brightness: image.Rect(left+9, 61, right-9, 92),
		volumeDown: image.Rect(left, 112, left+43, 146),
		volumeUp:   image.Rect(right-43, 112, right, 146),
	}
}

func statusControls(state app.AppState, size image.Point) []Control {
	if !state.StatusShadeOpen {
		return []Control{{Bounds: image.Rect(0, 0, size.X, statusBarHeight), Event: app.OpenStatusShade{}}}
	}
	layout := shadeGeometry(size.X)
	controls := make([]Control, 0, 4)
	if state.Brightness.Known {
		controls = append(controls, Control{Bounds: layout.brightness, Event: app.SetBrightness{}})
	}
	return append(controls,
		Control{Bounds: layout.volumeDown, Event: app.VolumeChanged{Delta: -10}},
		Control{Bounds: layout.volumeUp, Event: app.VolumeChanged{Delta: 10}},
		Control{Bounds: image.Rectangle{Max: size}, Event: app.CloseStatusShade{}},
	)
}

func (d *Display) renderStatus(img *image.RGBA, state app.AppState) {
	width := img.Bounds().Dx()
	if d.canvasSize.X > 0 {
		width = d.canvasSize.X
	}
	battery := state.Battery
	level := "--%"
	if battery.Known {
		level = fmt.Sprintf("%d%%", battery.Percent)
	}

	if state.StatusShadeOpen {
		draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{A: 176}), image.Point{}, draw.Over)
		d.fillRect(img, image.Rect(0, 0, width, 168), colorPanel)
		layout := shadeGeometry(width)
		d.drawText(img, d.titleFace, "Quick controls", layout.left, 43, colorText)
		d.drawText(img, d.smallFace, "Brightness", layout.left, 61, colorMuted)
		brightness := "Unavailable"
		if state.Brightness.Known {
			brightness = fmt.Sprintf("%d%%", state.Brightness.Percent)
			d.renderBrightnessSlider(img, layout.brightness, state.Brightness.Percent)
		}
		if state.BrightnessError {
			brightness = "Could not adjust"
		}
		d.drawText(img, d.smallFace, brightness, layout.right-measure(d.smallFace, brightness), 61, colorMuted)

		volume := fmt.Sprintf("%d%%", state.Settings.Volume)
		d.roundedRect(img, layout.volumeDown, 11, colorSelected)
		d.roundedRect(img, layout.volumeUp, 11, colorSelected)
		d.drawText(img, d.bodyFace, "−", layout.volumeDown.Min.X+16, 133, colorText)
		d.drawText(img, d.bodyFace, "+", layout.volumeUp.Min.X+16, 133, colorText)
		d.drawText(img, d.smallFace, "Player volume", width/2-measure(d.smallFace, "Player volume")/2, 120, colorMuted)
		d.drawText(img, d.bodyFace, volume, width/2-measure(d.bodyFace, volume)/2, 140, colorText)
		d.roundedRect(img, image.Rect(width/2-17, 156, width/2+17, 160), 2, colorMuted)
	} else {
		d.fillRect(img, image.Rect(0, 0, width, statusBarHeight), colorPanel)
		d.drawText(img, d.smallFace, "OPENIPOD", margin, 13, colorAccent)
	}

	if battery.StatusKnown && battery.Charging {
		level += "  Charging"
	}
	d.drawText(img, d.smallFace, level, width-margin-21-measure(d.smallFace, level), 13, colorText)
	d.renderBatteryIcon(img, width-margin-16, battery)
}

func (d *Display) renderBrightnessSlider(img *image.RGBA, hitbox image.Rectangle, percent int) {
	rail := image.Rect(hitbox.Min.X, hitbox.Min.Y+10, hitbox.Max.X, hitbox.Max.Y)
	d.roundedRect(img, rail, 10, colorProgress)
	position := rail.Min.X + 6 + (rail.Dx()-12)*clamp(percent, 1, 100)/100
	d.roundedRect(img, image.Rect(rail.Min.X, rail.Min.Y, position+6, rail.Max.Y), 10, colorAccent)
	d.roundedRect(img, image.Rect(position-3, rail.Min.Y+4, position+3, rail.Max.Y-4), 3, colorText)
}

func (d *Display) renderBatteryIcon(img *image.RGBA, x int, battery app.BatteryState) {
	d.roundedRect(img, image.Rect(x, 5, x+14, 14), 2, colorText)
	d.fillRect(img, image.Rect(x+14, 8, x+16, 11), colorText)
	d.fillRect(img, image.Rect(x+1, 6, x+13, 13), colorPanel)
	if battery.Known {
		d.fillRect(img, image.Rect(x+2, 7, x+2+10*clamp(battery.Percent, 0, 100)/100, 12), colorAccent)
	}
}

func (d *Display) roundedRect(img *image.RGBA, rect image.Rectangle, radius int, c color.Color) {
	if d.scaleX != 0 && d.scaleY != 0 {
		rect = scaleRect(rect, d.scaleX, d.scaleY)
		radius = int(math.Round(float64(radius) * math.Sqrt(d.scaleX*d.scaleY)))
	}
	radius = min(radius, rect.Dx()/2, rect.Dy()/2)
	for y := 0; y < rect.Dy(); y++ {
		edge := max(radius-y-1, y-(rect.Dy()-radius), 0)
		inset := radius - int(math.Sqrt(float64(radius*radius-edge*edge)))
		row := image.Rect(rect.Min.X+inset, rect.Min.Y+y, rect.Max.X-inset, rect.Min.Y+y+1)
		draw.Draw(img, row, image.NewUniform(d.themeColor(c)), image.Point{}, draw.Src)
	}
}
