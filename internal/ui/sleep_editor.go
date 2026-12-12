package ui

import (
	"fmt"
	"image"

	"github.com/OpeniPod/OpeniPod/internal/app"
)

type sleepEditorLayout struct {
	sliders [3]image.Rectangle
	action  image.Rectangle
}

func layoutSleepEditor(panel image.Rectangle) sleepEditorLayout {
	left, right := panel.Min.X+14, panel.Max.X-14
	top := panel.Min.Y + 37
	return sleepEditorLayout{
		sliders: [3]image.Rectangle{
			image.Rect(left, top+18, right, top+42),
			image.Rect(left, top+62, right, top+86),
			image.Rect(left, top+106, right, top+130),
		},
		action: image.Rect(left, top+137, right, top+166),
	}
}

func sleepEditorAction(state app.AppState) (string, app.Event) {
	if state.SleepTimer.Duration > 0 {
		return "Turn off", app.SleepEditorCleared{}
	}
	return "Set timer", app.SleepEditorApplied{}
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
	label, _ := sleepEditorAction(state)
	d.roundedRect(img, layout.action, 6, colorProgress)
	metrics := d.bodyFace.Metrics()
	baseline := (layout.action.Min.Y + layout.action.Max.Y + metrics.Ascent.Ceil() - metrics.Descent.Ceil()) / 2
	d.modernCenteredText(img, d.bodyFace, label, layout.action, baseline, colorText)
}
