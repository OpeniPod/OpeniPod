package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"golang.org/x/image/font"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/theme"
)

// Now Playing always uses the same modern layout, including before themes
// have loaded and in zero-value application states.
func modernNowPlaying(s app.AppState) bool {
	return s.Screen == app.ScreenNowPlaying
}

func activeTheme(s app.AppState) theme.Theme {
	if t := s.SelectedTheme(); t != nil {
		return *t
	}
	return theme.Default()
}

func themeForRender(s app.AppState) *theme.Theme {
	t := activeTheme(s)
	return &t
}

// applyModernLayout is the single source of modern artwork and control bounds.
// The historical "seek" block remains in version-1 JSON for compatibility,
// but has no rendered row or +/-5s buttons: the progress rail is seekable.
func applyModernLayout(l *screenLayout, s app.AppState, height int, t theme.Theme) {
	l.modern, l.themed = true, true
	left, right := t.Margin, ScreenWidth-t.Margin
	if left < 8 || left > 24 {
		left, right = 16, ScreenWidth-16
	}
	// Every session leaves the system top edge free; no app-owned strip exists.
	headerY := 3
	l.back = image.Rect(left, headerY, left+48, headerY+27)
	l.headerTextY = headerY + 18
	l.volumeTop, l.volumeBottom = height-33, height-3
	l.volumeDown = image.Rect(left, l.volumeTop, left+35, l.volumeBottom)
	l.volumeUp = image.Rect(right-35, l.volumeTop, right, l.volumeBottom)
	l.volumeBar = image.Rect(left+78, height-18, right-64, height-14)
	l.volumeText, l.volumeValue = height-13, height-13
	l.errorTop, l.errorBottom = height-73, height-41

	top := headerY + 34
	end := height - 43
	if s.Error != "" || s.Player.OutputError != "" {
		end = height - 80
	}
	n := t.NowPlaying
	gap := max(2, min(6, n.BlockGap))
	h := map[string]int{
		"metadata":  max(34, min(44, n.MetadataHeight)),
		"status":    21,
		"progress":  max(26, min(34, n.ProgressHeight+19)),
		"transport": max(54, min(65, n.TransportHeight+25)),
	}
	if n.Artwork != "none" && s.Player.HasTrack {
		h["artwork"] = min(max(36, n.ArtworkSize), min(208, right-left))
	}
	if !s.Player.HasTrack {
		h["progress"] = 0
	}
	blocks := make([]string, 0, 5)
	seen := make(map[string]bool, 5)
	for _, block := range n.Order {
		if block == "seek" || seen[block] || h[block] <= 0 {
			continue
		}
		blocks = append(blocks, block)
		seen[block] = true
	}
	// Never let an incomplete, pre-versioned theme remove player navigation.
	for _, block := range []string{"artwork", "metadata", "status", "progress", "transport"} {
		if !seen[block] && h[block] > 0 {
			blocks = append(blocks, block)
		}
	}
	total := func() int {
		sum := max(0, len(blocks)-1) * gap
		for _, block := range blocks {
			sum += h[block]
		}
		return sum
	}
	available := max(0, end-top)
	if extra := total() - available; extra > 0 && h["artwork"] > 0 {
		// The square cover is as large as the screen allows, with controls
		// protected even on the smallest 240x320 layout and in error states.
		cut := min(extra, h["artwork"])
		h["artwork"] -= cut
	}
	for total() > available && gap > 2 {
		gap--
	}
	for _, block := range []struct {
		name    string
		minimum int
	}{
		{"metadata", 30}, {"status", 17}, {"progress", 24}, {"transport", 48},
	} {
		if extra := total() - available; extra > 0 && h[block.name] > block.minimum {
			h[block.name] -= min(extra, h[block.name]-block.minimum)
		}
	}
	// Looser vertical centering on larger screens; small phone layouts start
	// immediately beneath the title to prioritize artwork size.
	if slack := available - total(); slack > 0 {
		top += min(slack/2, 20)
	}
	for _, block := range blocks {
		size := h[block]
		if size == 0 {
			continue
		}
		r := image.Rect(left, top, right, top+size)
		switch block {
		case "artwork":
			x := left
			switch n.ArtworkAlign {
			case "center":
				x = (ScreenWidth - size) / 2
			case "right":
				x = right - size
			}
			l.artwork = image.Rect(x, top, x+size, top+size)
		case "metadata":
			l.metadata = r
		case "status":
			l.playbackInfo = r
			if n.ShowModes {
				l.playbackInfo.Max.X = left + 75
				l.playbackModes = image.Rect(left+80, top, right, top+size)
			}
		case "progress":
			l.progressHit = r
			railHeight := clamp(n.ProgressHeight/2, 3, 7)
			l.progress = image.Rect(left, top+5, right, top+5+railHeight)
			l.positionText, l.durationText = top+size-3, top+size-3
		case "transport":
			l.transportTop, l.transportBottom = top, top+size
			center := (left + right) / 2
			diameter := min(size, 54)
			buttonY := top + (size-diameter)/2
			l.playPause = image.Rect(center-diameter/2, buttonY, center-diameter/2+diameter, buttonY+diameter)
			sideY := top + (size-40)/2
			l.previous = image.Rect(center-81, sideY, center-41, sideY+40)
			l.next = image.Rect(center+41, sideY, center+81, sideY+40)
		}
		top += size + gap
	}
}

func (d *Display) renderModernPlaying(img *image.RGBA, s app.AppState, l screenLayout, t theme.Theme) {
	n := t.NowPlaying
	if s.Player.HasTrack {
		if !l.artwork.Empty() {
			d.renderThemeArtwork(img, s, l.artwork, t)
		}
		if !l.metadata.Empty() {
			titleFace := d.titleFace
			if l.metadata.Dy() < 40 {
				titleFace = d.bodyFace
			}
			title := d.truncate(s.Player.Track.Title, l.metadata.Dx(), titleFace)
			d.modernCenteredText(img, titleFace, title, l.metadata, l.metadata.Min.Y+titleFace.Metrics().Ascent.Ceil(), colorText)
			if n.ShowArtist {
				artist := s.Player.Track.Artist
				if artist == "" {
					artist = "Unknown artist"
				}
				artist = d.truncate(artist, l.metadata.Dx(), d.smallFace)
				d.modernCenteredText(img, d.smallFace, artist, l.metadata, l.metadata.Max.Y-6, colorMuted)
			}
		}
	} else if !l.metadata.Empty() {
		d.modernCenteredText(img, d.bodyFace, "Choose a track", l.metadata, l.metadata.Min.Y+19, colorText)
	}
	if !l.playbackInfo.Empty() {
		label, tint := playbackStatus(s.Player.Status)
		if !s.Player.HasTrack {
			label = "READY"
		}
		d.drawText(img, d.smallFace, strings.ToUpper(label), l.playbackInfo.Min.X, l.playbackInfo.Min.Y+15, tint)
	}
	if n.ShowModes && !l.playbackModes.Empty() {
		repeat := "R:OFF"
		if s.Settings.Repeat == app.RepeatOne {
			repeat = "R:ONE"
		} else if s.Settings.Repeat == app.RepeatAll {
			repeat = "R:ALL"
		}
		shuffle := "S:OFF"
		if s.Settings.Shuffle {
			shuffle = "S:ON"
		}
		label := repeat + "  " + shuffle
		d.drawText(img, d.smallFace, d.truncate(label, l.playbackModes.Dx(), d.smallFace), l.playbackModes.Min.X, l.playbackModes.Min.Y+15, colorMuted)
	}
	if !s.Player.HasTrack || l.progress.Empty() {
		return
	}
	// Thin timeline with a visible thumb; the larger progressHit matches the
	// exact tappable bounds used by ControlsForSize and the pointer adapter.
	bar := l.progress
	d.roundedRect(img, bar, 2, colorProgress)
	fraction := 0.0
	if s.Player.Track.Duration > 0 {
		fraction = max(0, min(1, float64(s.Player.Position)/float64(s.Player.Track.Duration)))
	}
	thumbX := bar.Min.X + int(math.Round(fraction*float64(bar.Dx()-1)))
	if thumbX > bar.Min.X {
		d.roundedRect(img, image.Rect(bar.Min.X, bar.Min.Y, thumbX+1, bar.Max.Y), 2, colorAccent)
	}
	d.modernCircle(img, thumbX, (bar.Min.Y+bar.Max.Y)/2, 5, colorAccent)
	d.drawText(img, d.smallFace, displayClock(s.Player.Position), bar.Min.X, l.positionText, colorMuted)
	duration := displayClock(s.Player.Track.Duration)
	d.drawText(img, d.smallFace, duration, bar.Max.X-measure(d.smallFace, duration), l.durationText, colorMuted)
}

func (d *Display) modernCenteredText(img *image.RGBA, face font.Face, title string, bounds image.Rectangle, baseline int, tint color.Color) {
	d.drawText(img, face, title, bounds.Min.X+(bounds.Dx()-measure(face, title))/2, baseline, tint)
}

func (d *Display) renderModernControls(img *image.RGBA, s app.AppState, l screenLayout) {
	// Header back is always available without consuming the cover's height.
	d.roundedRect(img, l.back, 9, colorPanel)
	d.drawText(img, d.smallFace, "BACK", l.back.Min.X+6, l.back.Min.Y+18, colorText)
	label, tint := nowPlayingHeaderLabel(s, d.smallFace, contentRight-l.back.Max.X-8)
	d.drawText(img, d.smallFace, label, contentRight-measure(d.smallFace, label), l.headerTextY, tint)

	if !l.previous.Empty() {
		d.modernCircle(img, (l.previous.Min.X+l.previous.Max.X)/2, (l.previous.Min.Y+l.previous.Max.Y)/2, l.previous.Dx()/2, colorPanel)
		d.modernSkip(img, l.previous, -1)
	}
	if !l.next.Empty() {
		d.modernCircle(img, (l.next.Min.X+l.next.Max.X)/2, (l.next.Min.Y+l.next.Max.Y)/2, l.next.Dx()/2, colorPanel)
		d.modernSkip(img, l.next, 1)
	}
	if !l.playPause.Empty() {
		cx, cy := (l.playPause.Min.X+l.playPause.Max.X)/2, (l.playPause.Min.Y+l.playPause.Max.Y)/2
		d.modernCircle(img, cx, cy, l.playPause.Dx()/2, colorAccent)
		if s.Player.Status == app.StatusPlaying {
			d.fillRect(img, image.Rect(cx-9, cy-11, cx-3, cy+11), colorBackground)
			d.fillRect(img, image.Rect(cx+3, cy-11, cx+9, cy+11), colorBackground)
		} else {
			d.modernTriangle(img, cx, cy, 1, 15, colorBackground)
		}
	}
	for _, button := range []struct {
		r     image.Rectangle
		label string
	}{{l.volumeDown, "−"}, {l.volumeUp, "+"}} {
		d.roundedRect(img, button.r, 9, colorPanel)
		d.drawText(img, d.bodyFace, button.label, button.r.Min.X+(button.r.Dx()-measure(d.bodyFace, button.label))/2, button.r.Min.Y+21, colorText)
	}
	bar := l.volumeBar
	d.roundedRect(img, bar, 2, colorProgress)
	percentage := clamp(s.Settings.Volume, 0, 100)
	d.roundedRect(img, image.Rect(bar.Min.X, bar.Min.Y, bar.Min.X+bar.Dx()*percentage/100, bar.Max.Y), 2, colorAccent)
	label = fmt.Sprintf("%d%%", percentage)
	d.drawText(img, d.smallFace, label, bar.Max.X+7, l.volumeValue, colorMuted)
}

func nowPlayingHeaderLabel(s app.AppState, face font.Face, available int) (string, color.Color) {
	label, tint := "NOW PLAYING", colorMuted
	if s.Library.Refreshing {
		label, tint = "UPDATING...", colorAccent
	}
	if s.SleepTimer.Duration > 0 {
		timerLabel := "Sleep " + s.SleepTimer.Countdown()
		combined := label + "  " + timerLabel
		if measure(face, combined) <= available {
			label = combined
		} else {
			label = timerLabel
		}
	}
	return label, tint
}

// The glyphs are rasterized from shapes, so playback symbols remain legible
// with any font face and at 1x/2x/native phone compositor scale.
func (d *Display) modernCircle(img *image.RGBA, cx, cy, radius int, tint color.Color) {
	if radius <= 0 {
		return
	}
	bounds := scaleRect(image.Rect(cx-radius, cy-radius, cx+radius+1, cy+radius+1), d.scaleX, d.scaleY).Intersect(img.Bounds())
	x, y := (float64(cx)+.5)*d.scaleX, (float64(cy)+.5)*d.scaleY
	rx, ry := float64(radius)*d.scaleX, float64(radius)*d.scaleY
	for py := bounds.Min.Y; py < bounds.Max.Y; py++ {
		for px := bounds.Min.X; px < bounds.Max.X; px++ {
			dx, dy := (float64(px)+.5-x)/rx, (float64(py)+.5-y)/ry
			if dx*dx+dy*dy <= 1 {
				img.Set(px, py, d.themeColor(tint))
			}
		}
	}
}

func (d *Display) modernTriangle(img *image.RGBA, cx, cy, direction, radius int, tint color.Color) {
	if radius <= 0 {
		return
	}
	for dy := -radius; dy <= radius; dy++ {
		// Triangle with the arrow tip at (+/-radius, 0) and a vertical base.
		for dx := -radius; dx <= radius-2*absInt(dy); dx++ {
			x := cx + direction*dx
			d.fillRect(img, image.Rect(x, cy+dy, x+1, cy+dy+1), tint)
		}
	}
}

func (d *Display) modernSkip(img *image.RGBA, bounds image.Rectangle, direction int) {
	cx, cy := (bounds.Min.X+bounds.Max.X)/2, (bounds.Min.Y+bounds.Max.Y)/2
	d.modernTriangle(img, cx-4*direction, cy, direction, 8, colorText)
	x := cx + 7*direction
	d.fillRect(img, image.Rect(x-1, cy-9, x+1, cy+9), colorText)
}
