package ui

import (
	"hash/fnv"
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/theme"
	xdraw "golang.org/x/image/draw"
)

func parseThemeColor(value string) color.RGBA {
	if len(value) != 7 {
		return color.RGBA{A: 255}
	}
	n, err := strconv.ParseUint(value[1:], 16, 24)
	if err != nil {
		return color.RGBA{A: 255}
	}
	return color.RGBA{R: uint8(n >> 16), G: uint8(n >> 8), B: uint8(n), A: 255}
}

func (d *Display) themeColor(c color.Color) color.Color {
	if d.palette == nil {
		return c
	}
	p := d.palette
	if v, ok := c.(color.RGBA); ok {
		switch v {
		case colorBackground:
			return parseThemeColor(p.Background)
		case colorPanel:
			return parseThemeColor(p.Panel)
		case colorSelected:
			return parseThemeColor(p.Selected)
		case colorText:
			return parseThemeColor(p.Text)
		case colorMuted:
			return parseThemeColor(p.Muted)
		case colorAccent:
			return parseThemeColor(p.Accent)
		case colorError:
			return parseThemeColor(p.Error)
		case colorErrorPanel:
			return parseThemeColor(p.ErrorPanel)
		case colorProgress:
			return parseThemeColor(p.Progress)
		case colorPaused:
			return parseThemeColor(p.Paused)
		}
	}
	return c
}

// The exported built-in design keeps the existing geometry.
func defaultThemeGeometry(t theme.Theme) bool {
	n := t.NowPlaying
	return t.Margin == 16 && t.BodySize == 13 && t.SmallSize == 10 && t.TitleSize == 19 && n.Artwork == "none" && n.ShowArtist && n.ShowModes && n.MetadataHeight == 32 && n.TransportHeight == 30 && n.SeekHeight == 24 && n.ProgressHeight == 8 && n.BlockGap == 3 && slices.Equal(n.Order, []string{"artwork", "metadata", "status", "seek", "progress", "transport"})
}

// All custom block bounds are expressed in the same logical coordinates used
// by ControlsForSize. Mandatory navigation and transport remain visible.
func applyThemeLayout(l *screenLayout, state app.AppState, height int, t theme.Theme) {
	l.themed = true
	left, right := t.Margin, ScreenWidth-t.Margin
	top, end := 51, height-36
	if state.Error != "" || state.Player.OutputError != "" {
		end -= 34
		l.errorTop, l.errorBottom = end+2, height-36
	}
	n := t.NowPlaying
	h := map[string]int{"metadata": n.MetadataHeight, "status": 23, "seek": n.SeekHeight, "progress": n.ProgressHeight + 15, "transport": n.TransportHeight}
	if n.Artwork != "none" && state.Player.HasTrack {
		h["artwork"] = n.ArtworkSize
	}
	if !state.Player.HasTrack {
		h["seek"] = 0
		h["progress"] = 0
	}
	gap := n.BlockGap
	total, count := 0, 0
	for _, block := range n.Order {
		if h[block] > 0 {
			total += h[block]
			count++
		}
	}
	total += max(0, count-1) * gap
	if total > end-top && h["artwork"] > 0 {
		reduction := min(h["artwork"], total-(end-top))
		h["artwork"] -= reduction
		total -= reduction
	}
	// Leave room for errors and always preserve all mandatory controls.
	for total > end-top && gap > 0 {
		gap--
		total -= max(0, count-1)
	}
	for _, block := range []string{"metadata", "transport", "seek", "progress"} {
		minimum := map[string]int{"metadata": 32, "transport": 26, "seek": 22, "progress": 21}[block]
		if total > end-top && h[block] > minimum {
			delta := min(h[block]-minimum, total-(end-top))
			h[block] -= delta
			total -= delta
		}
	}
	for _, block := range n.Order {
		size := h[block]
		if size <= 0 {
			continue
		}
		r := image.Rect(left, top, right, top+size)
		switch block {
		case "artwork":
			x := left
			if n.ArtworkAlign == "center" {
				x = (ScreenWidth - size) / 2
			}
			if n.ArtworkAlign == "right" {
				x = right - size
			}
			l.artwork = image.Rect(x, top, x+size, top+size)
		case "metadata":
			l.metadata = r
		case "status":
			mid := (left + right) / 2
			l.playbackInfo = image.Rect(left, top, mid-3, top+size)
			l.playbackModes = image.Rect(mid+3, top, right, top+size)
			if !n.ShowModes {
				l.playbackInfo = r
			}
		case "seek":
			mid := (left + right) / 2
			l.seekBackward = image.Rect(left, top, mid-5, top+size)
			l.seekForward = image.Rect(mid+5, top, right, top+size)
		case "progress":
			l.progress = image.Rect(left, top+2, right, top+size-13)
			l.positionText, l.durationText = top+size-2, top+size-2
		case "transport":
			w := (right - left - 6) / 4
			l.back = image.Rect(left, top, left+w, top+size)
			l.previous = image.Rect(left+w+2, top, left+2*w+2, top+size)
			l.playPause = image.Rect(left+2*w+4, top, left+3*w+4, top+size)
			l.next = image.Rect(left+3*w+6, top, right, top+size)
		}
		top += size + gap
	}
}

func (d *Display) renderThemedPlaying(img *image.RGBA, s app.AppState, l screenLayout) {
	t := s.SelectedTheme()
	if t == nil {
		return
	}
	n := t.NowPlaying
	meta := l.metadata
	track := s.Player.Track
	if !s.Player.HasTrack {
		d.drawText(img, d.bodyFace, "Select a track", meta.Min.X, meta.Min.Y+15, colorText)
	} else {
		d.drawText(img, d.bodyFace, d.truncate(track.Title, meta.Dx(), d.bodyFace), meta.Min.X, meta.Min.Y+min(17, t.BodySize+1), colorText)
		if n.ShowArtist {
			artist := track.Artist
			if artist == "" {
				artist = "Unknown artist"
			}
			d.drawText(img, d.smallFace, d.truncate(artist, meta.Dx(), d.smallFace), meta.Min.X, meta.Min.Y+29, colorMuted)
		}
		d.renderThemeArtwork(img, s, l.artwork, *t)
	}
	status, statusColor := playbackStatus(s.Player.Status)
	d.fillRect(img, l.playbackInfo, colorPanel)
	d.drawText(img, d.smallFace, status, l.playbackInfo.Min.X+5, l.playbackInfo.Min.Y+15, statusColor)
	if n.ShowModes {
		d.renderPlaybackModes(img, s.Settings, l.playbackModes)
	}
	if seekControlsAvailable(s) {
		d.drawButton(img, l.seekBackward, "-5s", colorText)
		d.drawButton(img, l.seekForward, "+5s", colorText)
	}
	if !s.Player.HasTrack {
		return
	}
	bar := l.progress
	d.fillRect(img, bar, colorProgress)
	progress := 0.0
	if track.Duration > 0 {
		progress = max(0, min(1, float64(s.Player.Position)/float64(track.Duration)))
	}
	d.fillRect(img, image.Rect(bar.Min.X, bar.Min.Y, bar.Min.X+int(progress*float64(bar.Dx())), bar.Max.Y), colorAccent)
	d.drawText(img, d.smallFace, displayClock(s.Player.Position), bar.Min.X, l.positionText, colorText)
	duration := displayClock(track.Duration)
	d.drawText(img, d.smallFace, duration, bar.Max.X-measure(d.smallFace, duration), l.durationText, colorMuted)
}

func (d *Display) renderThemeArtwork(img *image.RGBA, s app.AppState, r image.Rectangle, t theme.Theme) {
	if r.Empty() {
		return
	}
	if t.NowPlaying.Artwork == "cover" {
		d.fillRect(img, r, colorPanel)
		if s.Artwork != nil && !s.Artwork.Bounds().Empty() {
			dst := scaleRect(r, d.scaleX, d.scaleY)
			src := s.Artwork.Bounds()
			scale := min(float64(dst.Dx())/float64(src.Dx()), float64(dst.Dy())/float64(src.Dy()))
			w, h := max(1, int(float64(src.Dx())*scale)), max(1, int(float64(src.Dy())*scale))
			x, y := dst.Min.X+(dst.Dx()-w)/2, dst.Min.Y+(dst.Dy()-h)/2
			xdraw.BiLinear.Scale(img, image.Rect(x, y, x+w, y+h), s.Artwork, src, draw.Over, nil)
		} else {
			label := "Album"
			d.drawText(img, d.smallFace, d.truncate(label, r.Dx()-6, d.smallFace), r.Min.X+3, r.Min.Y+r.Dy()/2, colorMuted)
		}
		return
	}
	if t.NowPlaying.Artwork != "vinyl" {
		return
	}
	value := t.NowPlaying.VinylColor
	if palette := t.NowPlaying.VinylPalette; len(palette) > 0 {
		hash := fnv.New32a()
		_, _ = hash.Write([]byte(s.Player.Track.ID))
		value = palette[int(hash.Sum32()%uint32(len(palette)))]
	}
	disc := parseThemeColor(value)
	// Rotation is derived from decoder position, so it freezes on pause.
	angle := 0.0
	if t.NowPlaying.Animate {
		angle = float64(s.Player.Position%(1800*time.Millisecond)) / float64(1800*time.Millisecond) * 2 * math.Pi
	}
	px := scaleRect(r, d.scaleX, d.scaleY).Intersect(img.Bounds())
	cx, cy := float64(px.Min.X+px.Max.X)/2, float64(px.Min.Y+px.Max.Y)/2
	radius := float64(min(px.Dx(), px.Dy()))/2 - 1
	if radius <= 0 {
		return
	}
	for y := px.Min.Y; y < px.Max.Y; y++ {
		for x := px.Min.X; x < px.Max.X; x++ {
			dx, dy := float64(x)+.5-cx, float64(y)+.5-cy
			dist := math.Hypot(dx, dy) / radius
			if dist > 1 {
				continue
			}
			c := disc
			if dist < .26 {
				c = parseThemeColor(t.Colors.Accent)
			}
			if dist < .07 {
				c = parseThemeColor(t.Colors.Background)
			}
			if dist > .3 && int(dist*18)%3 == 0 {
				c.R = uint8(int(c.R) * 3 / 4)
				c.G = uint8(int(c.G) * 3 / 4)
				c.B = uint8(int(c.B) * 3 / 4)
			}
			if dist > .32 && dist < .93 && math.Cos(math.Atan2(dy, dx)-angle) > .988 {
				c = parseThemeColor(t.Colors.Muted)
			}
			img.SetRGBA(x, y, c)
		}
	}
	if t.NowPlaying.ShowNeedle {
		// A paused or stopped record parks the needle at the outer edge.
		x, y := px.Max.X-3, px.Min.Y+3
		targetX, targetY := px.Max.X-5, px.Min.Y+px.Dy()/4
		if s.Player.Status == app.StatusPlaying {
			targetX, targetY = int(cx+radius*.45), int(cy)
			if t.NowPlaying.Animate && s.Player.Position < 700*time.Millisecond {
				f := max(0, min(1, float64(s.Player.Position)/float64(700*time.Millisecond)))
				targetX = int(float64(px.Max.X-5)*(1-f) + float64(targetX)*f)
				targetY = int(float64(px.Min.Y+px.Dy()/4)*(1-f) + float64(targetY)*f)
			}
		}
		steps := max(absInt(targetX-x), absInt(targetY-y))
		for i := 0; i <= steps; i++ {
			xx, yy := x+(targetX-x)*i/max(steps, 1), y+(targetY-y)*i/max(steps, 1)
			draw.Draw(img, image.Rect(xx-1, yy-1, xx+2, yy+2), image.NewUniform(parseThemeColor(t.Colors.Text)), image.Point{}, draw.Src)
		}
	}
}
func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
