package ui

import (
	"image"
	"math"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
)

const transportPulseDuration = 140 * time.Millisecond

type transportFeedback struct {
	button app.Event
	until  time.Time
}

// PulseTransport gives pointer and keyboard activation the same feedback.
func (d *Display) PulseTransport(event app.Event) {
	switch event.(type) {
	case app.PreviousPressed, app.PlayPausePressed, app.NextPressed:
		*d.transport = transportFeedback{button: event, until: time.Now().Add(transportPulseDuration)}
	}
}

// A short depression remains visible even for a quick click or keyboard tap.
func (d *Display) transportBounds(bounds image.Rectangle, event app.Event) image.Rectangle {
	if d.transport != nil && d.transport.button == event {
		amount := int(math.Round(float64(min(bounds.Dx(), bounds.Dy())) * .07))
		return bounds.Inset(max(1, amount)).Add(image.Pt(0, 1))
	}
	return bounds
}

func (d *Display) transportDeadline() time.Time {
	if d.transport == nil {
		return time.Time{}
	}
	return d.transport.until
}
