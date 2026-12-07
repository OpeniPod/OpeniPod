package ui

import "image"

// TrackScrollbarThumb is shared by the renderer and drag hit testing.
func TrackScrollbarThumb(rail image.Rectangle, offset, visibleRows, count int) image.Rectangle {
	if rail.Empty() || count <= visibleRows || visibleRows <= 0 {
		return image.Rectangle{}
	}
	height := min(rail.Dy(), max(28, rail.Dy()*visibleRows/count))
	maxOffset := count - visibleRows
	y := rail.Min.Y + (rail.Dy()-height)*clamp(offset, 0, maxOffset)/maxOffset
	return image.Rect(rail.Min.X, y, rail.Max.X, y+height)
}

func (d *Display) renderTrackScrollbar(img *image.RGBA, layout screenLayout) {
	if layout.trackScrollbar.Empty() {
		*s = trackScrollbarAnimation{}
		return 0
	}
	offset := layout.trackRows[0].Index
	scrolled := layout.trackScrollbar == s.rail && count == s.trackCount && layout.trackVisibleRows == s.visible && offset != s.offset
	s.rail, s.offset, s.trackCount, s.visible = layout.trackScrollbar, offset, count, layout.trackVisibleRows
	if scrolled || held {
		s.fadeAt = now.Add(scrollbarHold)
	}
	s.nextFrame = time.Time{}
	if s.fadeAt.IsZero() {
		return 0
	}
	if now.Before(s.fadeAt) {
		// One wakeup starts the fade. Wheel events supply frames in the meantime.
		s.nextFrame = s.fadeAt
		return 255
	}
	end := s.fadeAt.Add(scrollbarFade)
	if !now.Before(end) {
		return 0
	}
	s.nextFrame = now.Add(time.Second / 30)
	if end.Before(s.nextFrame) {
		s.nextFrame = end
	}
	return uint8((255*end.Sub(now) + scrollbarFade - 1) / scrollbarFade)
}

// SetTrackScrollbarHeld keeps the list indicator visible during a drag.
func (d *Display) SetTrackScrollbarHeld(held bool) { d.scrollbarHeld = held }

// NextFrameDeadline returns the next redraw needed by a UI transition.
func (d *Display) NextFrameDeadline() time.Time {
	deadline := d.scrollbar.nextFrame
	for _, candidate := range []time.Time{d.backHover.nextFrame, d.transportDeadline()} {
		if !candidate.IsZero() && (deadline.IsZero() || candidate.Before(deadline)) {
			deadline = candidate
		}
	}
	return deadline
}

func (d *Display) renderTrackScrollbar(img *image.RGBA, layout screenLayout, count int, now time.Time) {
	opacity := d.scrollbar.update(layout, count, d.scrollbarHeld, now)
	if opacity == 0 {
		return
	}
	cx := (layout.trackScrollbar.Min.X + layout.trackScrollbar.Max.X) / 2
	d.roundedRect(img, image.Rect(cx-1, layout.trackScrollbar.Min.Y, cx+1, layout.trackScrollbar.Max.Y), 1, colorPanel)
	d.roundedRect(img, image.Rect(cx-3, layout.trackThumb.Min.Y, cx+3, layout.trackThumb.Max.Y), 3, colorAccent)
}
