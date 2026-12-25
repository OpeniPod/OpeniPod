package desktop

import (
	"image"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/ui"
)

// pageSwipeEvent turns a vertical drag inside a paginated list into one page
// step. The initial control remains available for a stationary tap, but a
// recognized swipe consumes it so rows and download buttons cannot activate.
func (w *Window) pageSwipeEvent(point image.Point, press *pointerPress) app.Event {
	if press.pageSwipeRows <= 0 || !w.haveState || w.lastState.Screen != press.pageSwipeScreen {
		return nil
	}
	area, rows := ui.PageSwipe(w.lastState, w.logicalSize)
	if rows != press.pageSwipeRows || !press.point.In(area) {
		return nil
	}
	delta := point.Sub(press.point)
	if abs(delta.Y) <= dragTolerance || abs(delta.Y) <= abs(delta.X) {
		return nil
	}
	step := press.pageSwipeRows
	if delta.Y > 0 {
		step = -step
	}
	return app.Scroll{Delta: step, VisibleRows: press.pageSwipeRows}
}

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

func (w *Window) visibleHomeRows() int {
	rows := 0
	for _, control := range w.controls {
		if row, ok := control.Event.(app.ItemActivated); ok && row.Screen == app.ScreenHome {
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
			if event.Screen == app.ScreenTracks || event.Screen == app.ScreenHome {
				bounds = bounds.Union(control.Bounds)
			}
		case app.TrackListScrolledTo:
			bounds = bounds.Union(control.Bounds)
		case app.HomeListScrolledTo:
			bounds = bounds.Union(control.Bounds)
		}
	}
	return bounds
}

func (w *Window) scrollEvent(delta int) app.Event {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.lastState.Screen == app.ScreenSettings {
		return nil
	}
	if rows := w.visibleHomeRows(); rows > 0 && w.lastState.Screen == app.ScreenHome {
		return app.Scroll{Delta: delta, VisibleRows: rows}
	}
	if rows := w.visibleTrackRows(); rows > 0 {
		return app.TrackListScrolled{Delta: delta, VisibleRows: rows}
	}
	return app.Scroll{Delta: delta}
}

func (w *Window) beginTrackDrag(press *pointerPress, row app.ItemActivated) {
	if !w.haveState || w.lastState.Screen != app.ScreenTracks || row.Index < 0 ||
		row.Index >= len(w.lastState.Library.Tracks) || w.lastState.Library.Tracks[row.Index].ID != row.TrackID {
		return
	}
	press.trackMarker.TrackCount = len(w.lastState.Library.Tracks)
	for _, control := range w.controls {
		marker, ok := control.Event.(app.TrackListScrolledTo)
		if ok && marker.TrackCount == press.trackMarker.TrackCount && marker.VisibleRows > 0 && marker.VisibleRows < marker.TrackCount {
			press.trackMarker, press.trackRail = marker, control.Bounds
			press.lastScrollOffset = marker.Offset
			break
		}
	}
	if press.trackRail.Empty() {
		return
	}
	stride := 0
	for _, control := range w.controls {
		other, ok := control.Event.(app.ItemActivated)
		if !ok || other.Screen != app.ScreenTracks || other.Index == row.Index {
			continue
		}
		if difference := abs(control.Bounds.Min.Y - press.control.Bounds.Min.Y); difference > 0 &&
			(stride == 0 || difference < stride) {
			stride = difference
		}
	}
	if stride == 0 {
		stride = press.control.Bounds.Dy()
	}
	press.trackStride = stride
}

func (w *Window) validTrackPress(press *pointerPress) bool {
	row := press.control.Event.(app.ItemActivated)
	tracks := w.lastState.Library.Tracks
	if !w.haveState || w.lastState.Screen != app.ScreenTracks ||
		len(tracks) != press.trackMarker.TrackCount || row.Index < 0 ||
		row.Index >= len(tracks) || tracks[row.Index].ID != row.TrackID {
		return false
	}
	if press.trackRail.Empty() {
		return true
	}
	for _, control := range w.controls {
		marker, ok := control.Event.(app.TrackListScrolledTo)
		if ok && control.Bounds == press.trackRail && marker.TrackCount == press.trackMarker.TrackCount &&
			marker.VisibleRows == press.trackMarker.VisibleRows {
			return true
		}
	}
	return false
}

// trackContentDrag validates the original list snapshot before translating
// pointer movement into an absolute viewport offset.
func (w *Window) trackContentDrag(point image.Point, press *pointerPress) app.Event {
	if press.trackStride <= 0 || !w.validTrackPress(press) {
		w.press = nil
		return nil
	}
	deltaY := point.Y - press.point.Y
	deltaX := point.X - press.point.X
	if !press.trackDrag && abs(deltaY) <= abs(deltaX) {
		w.press = nil
		return nil
	}
	press.trackDrag = true
	rows := (abs(deltaY) + press.trackStride/2) / press.trackStride
	if rows == 0 && abs(deltaY) > dragTolerance {
		rows = 1
	}
	if deltaY < 0 {
		rows = -rows
	}
	maxOffset := max(0, press.trackMarker.TrackCount-press.trackMarker.VisibleRows)
	offset := max(0, min(maxOffset, press.trackMarker.Offset-rows))
	if offset == press.lastScrollOffset {
		return nil
	}
	press.lastScrollOffset = offset
	marker := press.trackMarker
	marker.Offset = offset
	return marker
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

func (w *Window) beginHomeDrag(press *pointerPress, row app.ItemActivated) {
	if !w.haveState || w.lastState.Screen != app.ScreenHome || row.Index < 0 || row.Index >= app.HomeSectionCount {
		return
	}
	for _, control := range w.controls {
		marker, ok := control.Event.(app.HomeListScrolledTo)
		if ok && marker.ItemCount == app.HomeSectionCount && marker.VisibleRows > 0 && marker.VisibleRows < marker.ItemCount {
			press.homeMarker, press.homeRail = marker, control.Bounds
			press.homeLastOffset = marker.Offset
			break
		}
	}
	if press.homeRail.Empty() {
		return
	}
	for _, control := range w.controls {
		other, ok := control.Event.(app.ItemActivated)
		if !ok || other.Screen != app.ScreenHome || other.Index == row.Index {
			continue
		}
		if stride := abs(control.Bounds.Min.Y - press.control.Bounds.Min.Y); stride > 0 &&
			(press.homeStride == 0 || stride < press.homeStride) {
			press.homeStride = stride
		}
	}
	if press.homeStride == 0 {
		press.homeStride = press.control.Bounds.Dy()
	}
}

func (w *Window) validHomePress(press *pointerPress) bool {
	row, ok := press.control.Event.(app.ItemActivated)
	if !ok || !w.haveState || w.lastState.Screen != app.ScreenHome || row.Screen != app.ScreenHome || row.Index < 0 || row.Index >= app.HomeSectionCount {
		return false
	}
	if press.homeRail.Empty() {
		return true
	}
	for _, control := range w.controls {
		marker, ok := control.Event.(app.HomeListScrolledTo)
		if ok && control.Bounds == press.homeRail && marker.ItemCount == press.homeMarker.ItemCount && marker.VisibleRows == press.homeMarker.VisibleRows {
			return true
		}
	}
	return false
}

func (w *Window) homeContentDrag(point image.Point, press *pointerPress) app.Event {
	if press.homeStride <= 0 || !w.validHomePress(press) {
		w.press = nil
		return nil
	}
	deltaY, deltaX := point.Y-press.point.Y, point.X-press.point.X
	if !press.homeDrag && abs(deltaY) <= abs(deltaX) {
		w.press = nil
		return nil
	}
	press.homeDrag = true
	rows := (abs(deltaY) + press.homeStride/2) / press.homeStride
	if rows == 0 && abs(deltaY) > dragTolerance {
		rows = 1
	}
	if deltaY < 0 {
		rows = -rows
	}
	maxOffset := max(0, press.homeMarker.ItemCount-press.homeMarker.VisibleRows)
	offset := max(0, min(maxOffset, press.homeMarker.Offset-rows))
	if offset == press.homeLastOffset {
		return nil
	}
	press.homeLastOffset = offset
	marker := press.homeMarker
	marker.Offset = offset
	return marker
}

func (w *Window) homeScrollbarEvent(point image.Point, press *pointerPress) app.Event {
	marker := press.control.Event.(app.HomeListScrolledTo)
	valid := false
	for _, control := range w.controls {
		current, ok := control.Event.(app.HomeListScrolledTo)
		if ok && control.Bounds == press.control.Bounds && current.VisibleRows == marker.VisibleRows && current.ItemCount == marker.ItemCount {
			valid = true
			break
		}
	}
	if !valid {
		w.press = nil
		return nil
	}
	rail := press.control.Bounds
	thumb := ui.TrackScrollbarThumb(rail, marker.Offset, marker.VisibleRows, marker.ItemCount)
	travel := rail.Dy() - thumb.Dy()
	if thumb.Empty() || travel <= 0 {
		return nil
	}
	grab := thumb.Dy() / 2
	if press.point.In(thumb) {
		grab = press.point.Y - thumb.Min.Y
	}
	y := max(0, min(travel, point.Y-grab-rail.Min.Y))
	maxOffset := marker.ItemCount - marker.VisibleRows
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
	// Only the fractional part is local to the drag. Whole rows go to App.
	top := rail.Min.Y + y
	if top == rail.Min.Y+travel*marker.Offset/maxOffset {
		top = 0
	}
	moved := top != press.homeThumbTop
	press.homeThumbTop = top
	previous := press.control.Event.(app.HomeListScrolledTo).Offset
	if press.hasScrolled {
		previous = press.homeLastOffset
	}
	if marker.Offset == previous {
		if moved && press == w.press {
			return press.requestPreview()
		}
		return nil
	}
	press.hasScrolled, press.homeLastOffset = true, marker.Offset
	return marker
}
