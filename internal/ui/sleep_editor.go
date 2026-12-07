package ui

import (
	"fmt"
	"image"

	"github.com/OpeniPod/OpeniPod/internal/app"
)

type sleepEditorLayout struct {
	sliders [3]image.Rectangle
	clear   image.Rectangle
	apply   image.Rectangle
}

func layoutSleepEditor(panel image.Rectangle) sleepEditorLayout {
	left, right := panel.Min.X+14, panel.Max.X-14
	center := (left + right) / 2
	top := panel.Min.Y + 37
	return sleepEditorLayout{
		sliders: [3]image.Rectangle{
			image.Rect(left, top+18, right, top+42),
			image.Rect(left, top+62, right, top+86),
			image.Rect(left, top+106, right, top+130),
		},
		clear: image.Rect(left, top+137, center-4, top+166),
		apply: image.Rect(center+4, top+137, right, top+166),
	}
}

func (d *Display) renderSleepEditor(img *image.RGBA, state app.AppState, layout sleepEditorLayout) {
	labels := [3]string{"Hours", "Minutes", "Seconds"}
	for part, bounds := range layout.sliders {
		value := state.SleepEditor.Parts[part]
		base := bounds.Min.Y - 2
		d.drawText(img, d.bodyFace, labels[part], bounds.Min.X, base, colorText)
		number := fmt.Sprintf("%02d", value)
		d.drawText(img, d.bodyFace, number, bounds.Max.X-measure(d.bodyFace, number), base, colorText)
		y := (bounds.Min.Y + bounds.Max.Y) / 2
		x := bounds.Min.X + (bounds.Dx()-1)*value/app.SleepPartLimit(part)
		d.roundedRect(img, image.Rect(bounds.Min.X, y-2, bounds.Max.X, y+2), 2, colorProgress)
		d.roundedRect(img, image.Rect(bounds.Min.X, y-2, x+1, y+2), 2, colorAccent)
		d.modernCircle(img, x, y, 5, colorAccent)
	}
	d.drawButton(img, layout.clear, "Turn off", colorMuted)
	d.drawButton(img, layout.apply, "Set timer", colorAccent)
}
