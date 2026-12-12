package ui

import (
	"image"
	"image/color"
	"image/draw"
	"time"
)

const (
	scrollbarHold       = 800 * time.Millisecond
	scrollbarFade       = 200 * time.Millisecond
	scrollbarThumbAlpha = 153 // 60% opacity before the fade.
)

type trackScrollbarAnimation struct {
	rail       image.Rectangle
	offset     int
	trackCount int
	visible    int
	fadeAt     time.Time
	nextFrame  time.Time
}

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

func (s *trackScrollbarAnimation) update(layout screenLayout, count int, held bool, now time.Time) uint8 {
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
	withOpacity := func(base color.Color, maxAlpha uint8) color.NRGBA {
		c := color.NRGBAModel.Convert(d.themeColor(base)).(color.NRGBA)
		c.A = uint8((uint16(opacity)*uint16(maxAlpha) + 127) / 255)
		return c
	}
	cx := (layout.trackScrollbar.Min.X + layout.trackScrollbar.Max.X) / 2
	d.drawRoundedRect(img, image.Rect(cx-2, layout.trackThumb.Min.Y, cx+2, layout.trackThumb.Max.Y), 2, withOpacity(colorMuted, scrollbarThumbAlpha), draw.Over)
}
