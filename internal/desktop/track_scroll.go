package desktop

import (
	"image"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/ui"
)

// These helpers run with the window mutex held, using the rendered viewport.
func (w *Window) visibleTrackRows() int {
	rows := 0
	for _, control := range w.controls {
		if row, ok := control.Event.(app.ItemActivated); ok && row.Screen == app.ScreenTracks {
			rows++
		}
	}
	return rows
}

func (w *Window) trackViewportBounds() image.Rectangle {
	var bounds image.Rectangle
	for _, control := range w.controls {
		switch event := control.Event.(type) {
		case app.ItemActivated:
			if event.Screen == app.ScreenTracks {
				bounds = bounds.Union(control.Bounds)
			}
		case app.TrackListScrolledTo:
			bounds = bounds.Union(control.Bounds)
		}
	}
	return bounds
}

func (w *Window) scrollEvent(delta int) app.Event {
	w.mu.Lock()
	defer w.mu.Unlock()
	if rows := w.visibleTrackRows(); rows > 0 {
		return app.TrackListScrolled{Delta: delta, VisibleRows: rows}
	}
	return app.Scroll{Delta: delta}
}

func (w *Window) scrollbarEvent(point image.Point, press *pointerPress) app.Event {
	marker := press.control.Event.(app.TrackListScrolledTo)
	valid := false
	for _, control := range w.controls {
		current, ok := control.Event.(app.TrackListScrolledTo)
		if ok && control.Bounds == press.control.Bounds && current.VisibleRows == marker.VisibleRows && current.TrackCount == marker.TrackCount {
			valid = true
			break
		}
	}
	if !valid {
		w.press = nil
		return nil
	}
	rail := press.control.Bounds
	thumb := ui.TrackScrollbarThumb(rail, marker.Offset, marker.VisibleRows, marker.TrackCount)
	travel := rail.Dy() - thumb.Dy()
	if thumb.Empty() || travel <= 0 {
		return nil
	}
	grab := thumb.Dy() / 2
	if press.point.In(thumb) {
		grab = press.point.Y - thumb.Min.Y
	}
	y := max(0, min(travel, point.Y-grab-rail.Min.Y))
	maxOffset := marker.TrackCount - marker.VisibleRows
	offset := (y*maxOffset + travel/2) / travel
	if press.point.In(thumb) && y > 0 && y < travel {
		delta := point.Y - press.point.Y
		shift := (abs(delta)*maxOffset + travel/2) / travel
		if delta < 0 {
			shift = -shift
		}
		offset = marker.Offset + shift
	}
	marker.Offset = max(0, min(maxOffset, offset))
	previous := press.control.Event.(app.TrackListScrolledTo).Offset
	if press.hasScrolled {
		previous = press.lastScrollOffset
	}
	if marker.Offset == previous {
		return nil
	}
	press.hasScrolled, press.lastScrollOffset = true, marker.Offset
	return marker
}
