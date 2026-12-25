package ui

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"sync"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/vector"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/theme"
)

type titleMarquee struct {
	mu        sync.Mutex
	trackID   string
	title     string
	viewport  int
	textWidth int
	started   time.Time
	active    bool
}

func (m *titleMarquee) offset(trackID, title string, viewport, textWidth int, now time.Time) float64 {
	m.mu.Lock()
	defer m.mu.Unlock()

	if textWidth <= viewport || viewport <= 0 {
		m.active = false
		m.trackID, m.title = "", ""
		return 0
	}
	if !m.active || m.trackID != trackID || m.title != title ||
		m.viewport != viewport || m.textWidth != textWidth {
		m.trackID, m.title = trackID, title
		m.viewport, m.textWidth = viewport, textWidth
		m.started = now
		m.active = true
	}

	overflow := float64(textWidth - viewport)
	scrollDuration := time.Duration(overflow / 24 * float64(time.Second))
	if scrollDuration < 500*time.Millisecond {
		scrollDuration = 500 * time.Millisecond
	}
	const leftPause = 3 * time.Second
	const rightPause = 3 * time.Second
	phase := now.Sub(m.started) % (leftPause + 2*scrollDuration + rightPause)
	if phase < leftPause {
		return 0
	}
	phase -= leftPause
	if phase < scrollDuration {
		return -overflow * float64(phase) / float64(scrollDuration)
	}
	phase -= scrollDuration
	if phase < rightPause {
		return -overflow
	}
	phase -= rightPause
	return -overflow + overflow*float64(phase)/float64(scrollDuration)
}

func (m *titleMarquee) animating() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.active
}

func (m *titleMarquee) stop() {
	m.mu.Lock()
	m.active = false
	m.trackID, m.title = "", ""
	m.mu.Unlock()
}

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

func (d *Display) renderGradientBackground(img *image.RGBA, layout screenLayout, base color.RGBA) {
	highlight := color.RGBA{
		R: uint8(min(255, int(base.R)+30)),
		G: uint8(min(255, int(base.G)+24)),
		B: uint8(min(255, int(base.B)+20)),
		A: 255,
	}
	center := image.Pt(ScreenWidth/2, d.canvasSize.Y/2)
	radius := float64(d.canvasSize.Y) * .65
	if !layout.artwork.Empty() {
		center = image.Pt((layout.artwork.Min.X+layout.artwork.Max.X)/2,
			(layout.artwork.Min.Y+layout.artwork.Max.Y)/2)
		radius = float64(layout.artwork.Dx()) * 1.35
	}
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		logicalY := (float64(y) + .5) / d.scaleY
		offset := img.PixOffset(img.Bounds().Min.X, y)
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			logicalX := (float64(x) + .5) / d.scaleX
			distance := math.Hypot(logicalX-float64(center.X), logicalY-float64(center.Y))
			fade := math.Max(0, 1-distance/radius)
			amount := fade * fade * (3 - 2*fade)
			pixel := img.Pix[offset : offset+4]
			pixel[0] = uint8(float64(base.R) + float64(highlight.R-base.R)*amount)
			pixel[1] = uint8(float64(base.G) + float64(highlight.G-base.G)*amount)
			pixel[2] = uint8(float64(base.B) + float64(highlight.B-base.B)*amount)
			pixel[3] = 255
			offset += 4
		}
	}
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
	l.errorTop, l.errorBottom = height-73, height-41

	top := backButtonSize
	l.statusFooter = image.Rect(left, height-20, right, height-4)
	end := l.statusFooter.Min.Y
	if s.Error != "" || s.Player.OutputError != "" {
		end = height - 80
	}
	n := t.NowPlaying
	gap := max(2, min(6, n.BlockGap))
	h := map[string]int{
		"metadata":  max(40, min(44, n.MetadataHeight)),
		"progress":  max(26, min(34, n.ProgressHeight+19)),
		"transport": max(54, min(65, n.TransportHeight+25)),
	}
	if n.Artwork != "none" && (s.Player.HasTrack || n.Artwork == "cassette") {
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
	for _, block := range []string{"artwork", "metadata", "progress", "transport"} {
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
	for total() > available && gap > 2 {
		gap--
	}
	for _, block := range []struct {
		name    string
		minimum int
	}{
		{"metadata", 40}, {"progress", 24}, {"transport", 48},
	} {
		if extra := total() - available; extra > 0 && h[block.name] > block.minimum {
			h[block.name] -= min(extra, h[block.name]-block.minimum)
		}
	}
	if extra := total() - available; extra > 0 && h["artwork"] > 0 {
		h["artwork"] -= min(extra, h["artwork"])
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
			const hitSize = 32
			y := r.Min.Y + (r.Dy()-hitSize)/2
			l.trackOptions = image.Rect(r.Max.X-hitSize, y, r.Max.X, y+hitSize)
		case "progress":
			l.progressHit = r
			railHeight := clamp(n.ProgressHeight/2, 3, 7)
			l.progress = image.Rect(left, top+8, right, top+8+railHeight)
			l.positionText, l.durationText = top+size, top+size
		case "transport":
			l.transportTop, l.transportBottom = top, top+size
			// Keep the five controls on the same grid regardless of icon size.
			const spacing = ScreenWidth / 5
			button := func(column, diameter int) image.Rectangle {
				x := column*spacing + spacing/2 - diameter/2
				y := top + size/2 - diameter/2
				return image.Rect(x, y, x+diameter, y+diameter)
			}
			l.repeatButton = button(0, 40)
			l.previous = button(1, 40)
			l.playPause = button(2, min(size, 54))
			l.next = button(3, 40)
			l.shuffleButton = button(4, 40)
		}
		top += size + gap
	}
}

func (d *Display) renderModernPlaying(img *image.RGBA, s app.AppState, l screenLayout, t theme.Theme) {
	n := t.NowPlaying
	if !s.Player.HasTrack || l.metadata.Empty() {
		d.titleMarquee.stop()
		d.artistMarquee.stop()
	}
	if !s.Player.HasTrack || l.artwork.Empty() || n.Artwork != "vinyl" {
		d.vinylMotion.update(false, s.Player.Track, false, time.Now())
	}
	if !s.Player.HasTrack || l.artwork.Empty() || n.Artwork != "vinyl" || !n.ShowNeedle {
		d.syncTonearm(s)
	}
	if !l.artwork.Empty() {
		clip := scaleRect(artworkBounds(app.ScreenNowPlaying, l, t), d.scaleX, d.scaleY).Intersect(img.Bounds())
		if !clip.Empty() {
			d.renderThemeArtwork(img.SubImage(clip).(*image.RGBA), s, l.artwork, t)
		}
	}
	if s.Player.HasTrack {
		if !l.metadata.Empty() {
			track := s.Player.Track
			if n.Artwork == "vinyl" && !l.artwork.Empty() {
				if transition := d.vinylMotion.trackTransition(time.Now()); transition.active &&
					(!transition.sliding || transition.progress < .5) {
					track = transition.outgoingTrack
				}
			}
			titleFace := d.titleFace
			if l.metadata.Dy() < 40 {
				titleFace = d.bodyFace
			}
			titleBaseline := l.titleText.Min.Y + titleFace.Metrics().Ascent.Ceil()
			d.renderMarqueeText(img, titleFace, track.Title, l.titleText, titleBaseline,
				string(track.ID), d.titleMarquee, colorText)
			if n.ShowArtist {
				artist := track.Artist
				if artist == "" {
					artist = "Unknown artist"
				}
				artistBaseline := l.artistText.Max.Y - d.bodyFace.Metrics().Descent.Ceil() - 1
				d.renderMarqueeText(img, d.bodyFace, artist, l.artistText, artistBaseline,
					string(track.ID), d.artistMarquee, colorMuted)
			} else {
				d.artistMarquee.stop()
			}
		}
	} else if !l.metadata.Empty() {
		d.drawText(img, d.bodyFace, "Choose a track", l.titleText.Min.X, l.titleText.Min.Y+19, colorText)
	}
	d.renderTrackOptionsButton(img, l.trackOptions, s.TrackOptions != app.TrackOptionsClosed)
	repeatIconBounds := centeredModeIconBounds(l.repeatButton)
	shuffleIconBounds := centeredModeIconBounds(l.shuffleButton)
	d.renderRepeatIcon(img, repeatIconBounds, s.Settings.Repeat)
	d.renderShuffleIcon(img, shuffleIconBounds, s.Settings.Shuffle)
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

func (d *Display) renderMarqueeText(
	img *image.RGBA,
	face font.Face,
	text string,
	bounds image.Rectangle,
	baseline int,
	trackID string,
	marquee *titleMarquee,
	tint color.Color,
) {
	textWidth := measure(face, text)
	if textWidth <= bounds.Dx() {
		marquee.stop()
		d.drawText(img, face, text, bounds.Min.X, baseline, tint)
		return
	}

	offset := marquee.offset(trackID, text, bounds.Dx(), textWidth, time.Now())
	textBounds := image.Rect(bounds.Min.X,
		baseline-face.Metrics().Ascent.Ceil(),
		bounds.Max.X,
		baseline+face.Metrics().Descent.Ceil()+1)
	clip := scaleRect(textBounds, d.scaleX, d.scaleY).Intersect(img.Bounds())
	if !clip.Empty() {
		d.drawText(img.SubImage(clip).(*image.RGBA), face, text,
			bounds.Min.X+int(math.Round(offset)), baseline, tint)
	}
}

func centeredModeIconBounds(bounds image.Rectangle) image.Rectangle {
	const size = 28
	center := image.Pt((bounds.Min.X+bounds.Max.X)/2, (bounds.Min.Y+bounds.Max.Y)/2)
	return image.Rectangle{
		Min: image.Pt(center.X-size/2, center.Y-size/2),
		Max: image.Pt(center.X+(size+1)/2, center.Y+(size+1)/2),
	}
}

func (d *Display) modernCenteredText(img *image.RGBA, face font.Face, title string, bounds image.Rectangle, baseline int, tint color.Color) {
	d.drawText(img, face, title, bounds.Min.X+(bounds.Dx()-measure(face, title))/2, baseline, tint)
}

func (d *Display) renderModernControls(img *image.RGBA, s app.AppState, l screenLayout) {
	if !l.previous.Empty() {
		d.drawSkipIcon(img, transportIconBounds(d.transportBounds(l.previous, app.PreviousPressed{})), false)
	}
	if !l.next.Empty() {
		d.drawSkipIcon(img, transportIconBounds(d.transportBounds(l.next, app.NextPressed{})), true)
	}
	if !l.playPause.Empty() {
		iconBounds := transportIconBounds(d.transportBounds(l.playPause, app.PlayPausePressed{}))
		if s.Player.Status == app.StatusPlaying {
			d.drawPauseIcon(img, iconBounds)
		} else {
			d.drawPlayIcon(img, iconBounds)
		}
	}
}

func transportIconBounds(bounds image.Rectangle) image.Rectangle {
	inset := max(1, min(bounds.Dx(), bounds.Dy())/16)
	return bounds.Inset(inset)
}

func (d *Display) drawVectorIcon(img *image.RGBA, bounds image.Rectangle, drawShape func(*vector.Rasterizer, float32)) {
	d.drawTintedVectorIcon(img, bounds, colorText, drawShape)
}

func (d *Display) drawTintedVectorIcon(img *image.RGBA, bounds image.Rectangle, tint color.Color, drawShape func(*vector.Rasterizer, float32)) {
	if bounds.Empty() {
		return
	}
	target := scaleRect(bounds, d.scaleX, d.scaleY)
	size := min(target.Dx(), target.Dy()) * 3 / 5
	if size <= 0 {
		return
	}
	origin := image.Pt(target.Min.X+(target.Dx()-size)/2, target.Min.Y+(target.Dy()-size)/2)
	iconBounds := image.Rectangle{Min: origin, Max: origin.Add(image.Pt(size, size))}
	rasterizer := vector.NewRasterizer(size, size)
	drawShape(rasterizer, float32(size))
	source := image.NewUniform(d.themeColor(tint))
	if !iconBounds.In(img.Bounds()) {
		// A partially visible menu row needs clipping without rescaling its icon.
		mask := image.NewAlpha(rasterizer.Bounds())
		rasterizer.Draw(mask, mask.Bounds(), image.White, image.Point{})
		draw.DrawMask(img, iconBounds, source, image.Point{}, mask, image.Point{}, draw.Over)
		return
	}
	rasterizer.Draw(img, iconBounds, source, image.Point{})
}

func (d *Display) drawPlayIcon(img *image.RGBA, bounds image.Rectangle) {
	d.drawVectorIcon(img, bounds, func(r *vector.Rasterizer, size float32) {
		r.MoveTo(size*.20, size*.02)
		r.CubeTo(size*.15, size*.02, size*.10, size*.06, size*.10, size*.15)
		r.LineTo(size*.10, size*.85)
		r.CubeTo(size*.10, size*.94, size*.15, size*.98, size*.22, size*.98)
		r.CubeTo(size*.26, size*.98, size*.29, size*.96, size*.33, size*.94)
		r.LineTo(size*.93, size*.56)
		r.CubeTo(size*.99, size*.53, size*.99, size*.47, size*.93, size*.44)
		r.LineTo(size*.33, size*.06)
		r.CubeTo(size*.29, size*.04, size*.26, size*.02, size*.20, size*.02)
		r.ClosePath()
	})
}

func (d *Display) drawPauseIcon(img *image.RGBA, bounds image.Rectangle) {
	d.drawVectorIcon(img, bounds, func(r *vector.Rasterizer, size float32) {
		drawRoundedRectPath(r, size*.14, size*.02, size*.40, size*.98, size*.07)
		drawRoundedRectPath(r, size*.59, size*.02, size*.86, size*.98, size*.07)
	})
}

func (d *Display) drawSkipIcon(img *image.RGBA, bounds image.Rectangle, rotate180 bool) {
	d.drawVectorIcon(img, bounds, func(r *vector.Rasterizer, size float32) {
		point := func(x, y float32) (float32, float32) {
			if rotate180 {
				return size - x, size - y
			}
			return x, y
		}
		moveTo := func(x, y float32) {
			x, y = point(x, y)
			r.MoveTo(x, y)
		}
		lineTo := func(x, y float32) {
			x, y = point(x, y)
			r.LineTo(x, y)
		}
		cubeTo := func(x1, y1, x2, y2, x3, y3 float32) {
			x1, y1 = point(x1, y1)
			x2, y2 = point(x2, y2)
			x3, y3 = point(x3, y3)
			r.CubeTo(x1, y1, x2, y2, x3, y3)
		}

		moveTo(size*.045, size*.5)
		cubeTo(size*.045, size*.475, size*.06, size*.46, size*.085, size*.445)
		lineTo(size*.59, size*.125)
		cubeTo(size*.63, size*.10, size*.65, size*.13, size*.65, size*.17)
		lineTo(size*.65, size*.83)
		cubeTo(size*.65, size*.87, size*.63, size*.90, size*.59, size*.875)
		lineTo(size*.085, size*.555)
		cubeTo(size*.06, size*.54, size*.045, size*.525, size*.045, size*.5)
		r.ClosePath()

		barLeft, barRight := float32(.765), float32(.945)
		if rotate180 {
			barLeft, barRight = .055, .235
		}
		drawRoundedRectPath(r, size*barLeft, size*.01, size*barRight, size*.99, size*.075)
	})
}

func drawRoundedRectPath(r *vector.Rasterizer, x0, y0, x1, y1, radius float32) {
	r.MoveTo(x0+radius, y0)
	r.LineTo(x1-radius, y0)
	r.QuadTo(x1, y0, x1, y0+radius)
	r.LineTo(x1, y1-radius)
	r.QuadTo(x1, y1, x1-radius, y1)
	r.LineTo(x0+radius, y1)
	r.QuadTo(x0, y1, x0, y1-radius)
	r.LineTo(x0, y0+radius)
	r.QuadTo(x0, y0, x0+radius, y0)
	r.ClosePath()
}

func (d *Display) renderStatusFooter(img *image.RGBA, state app.AppState, bounds image.Rectangle) {
	if bounds.Empty() {
		return
	}
	label, tint := "", colorMuted
	if state.Library.Refreshing {
		label, tint = "Updating...", colorAccent
	}
	if state.Screen == app.ScreenNowPlaying && state.SleepTimer.Duration > 0 {
		if label != "" {
			label += "  ·  "
		}
		label += "Sleep " + state.SleepTimer.Countdown()
	}
	label = d.truncate(label, bounds.Dx(), d.smallFace)
	d.modernCenteredText(img, d.smallFace, label, bounds, bounds.Max.Y-3, tint)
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
	tintRGBA := color.RGBAModel.Convert(d.themeColor(tint)).(color.RGBA)
	for py := bounds.Min.Y; py < bounds.Max.Y; py++ {
		for px := bounds.Min.X; px < bounds.Max.X; px++ {
			dx, dy := (float64(px)+.5-x)/rx, (float64(py)+.5-y)/ry
			if dx*dx+dy*dy <= 1 {
				img.SetRGBA(px, py, tintRGBA)
			}
		}
	}
}
