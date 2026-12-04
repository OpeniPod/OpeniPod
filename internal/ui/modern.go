package ui

import (
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/vector"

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

func (d *Display) renderGradientBackground(img *image.RGBA, layout screenLayout) {
	base := color.RGBAModel.Convert(d.themeColor(colorBackground)).(color.RGBA)
	highlight := color.RGBA{
		R: uint8(min(255, int(base.R)+22)),
		G: uint8(min(255, int(base.G)+18)),
		B: uint8(min(255, int(base.B)+16)),
		A: 255,
	}
	center := image.Pt(ScreenWidth/2, d.canvasSize.Y/2)
	radius := float64(d.canvasSize.Y) * .65
	if !layout.artwork.Empty() {
		center = image.Pt((layout.artwork.Min.X+layout.artwork.Max.X)/2,
			(layout.artwork.Min.Y+layout.artwork.Max.Y)/2)
		radius = float64(layout.artwork.Dx()) * 1.25
	}
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		logicalY := (float64(y) + .5) / d.scaleY
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			logicalX := (float64(x) + .5) / d.scaleX
			distance := math.Hypot(logicalX-float64(center.X), logicalY-float64(center.Y))
			fade := math.Max(0, 1-distance/radius)
			amount := fade * fade * (3 - 2*fade)
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(float64(base.R) + float64(highlight.R-base.R)*amount),
				G: uint8(float64(base.G) + float64(highlight.G-base.G)*amount),
				B: uint8(float64(base.B) + float64(highlight.B-base.B)*amount),
				A: 255,
			})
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
	// The status row shares the former back/title header without reserving more
	// vertical space for the system-owned panel.
	headerY := 3
	l.back = image.Rect(left, headerY, left+48, headerY+21)
	l.headerTextY = headerY + 18
	l.volumeTop, l.volumeBottom = height-33, height-3
	l.volumeDown = image.Rect(left, l.volumeTop, left+35, l.volumeBottom)
	l.volumeUp = image.Rect(right-35, l.volumeTop, right, l.volumeBottom)
	l.volumeBar = image.Rect(left+78, height-18, right-64, height-14)
	l.volumeText, l.volumeValue = height-13, height-13
	l.errorTop, l.errorBottom = height-73, height-41

	top := headerY + 24
	end := height - 4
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
	header, tint := "iPod", colorMuted
	if s.Library.Refreshing {
		header, tint = "UPDATING...", colorAccent
	}
	d.renderStatusHeader(img, header, tint, l.back.Min.X, l.headerTextY)

	if !l.previous.Empty() {
		d.drawSkipIcon(img, l.previous, false)
	}
	if !l.next.Empty() {
		d.drawSkipIcon(img, l.next, true)
	}
	if !l.playPause.Empty() {
		if s.Player.Status == app.StatusPlaying {
			d.drawPauseIcon(img, l.playPause)
		} else {
			d.drawPlayIcon(img, l.playPause)
		}
	}
}

func (d *Display) drawVectorIcon(img *image.RGBA, bounds image.Rectangle, drawShape func(*vector.Rasterizer, float32)) {
	if bounds.Empty() {
		return
	}
	target := scaleRect(bounds, d.scaleX, d.scaleY).Intersect(img.Bounds())
	size := min(target.Dx(), target.Dy()) * 3 / 5
	if size <= 0 {
		return
	}
	origin := image.Pt(target.Min.X+(target.Dx()-size)/2, target.Min.Y+(target.Dy()-size)/2)
	iconBounds := image.Rectangle{Min: origin, Max: origin.Add(image.Pt(size, size))}
	rasterizer := vector.NewRasterizer(size, size)
	drawShape(rasterizer, float32(size))
	rasterizer.Draw(img, iconBounds, image.NewUniform(d.themeColor(colorText)), image.Point{})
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

func (d *Display) renderStatusHeader(img *image.RGBA, header string, tint color.Color, x, baseline int) {
	d.drawText(img, d.smallFace, header, x, baseline, tint)
	d.renderStatusIndicators(img)
}

func (d *Display) renderStatusIndicators(img *image.RGBA) {
	const cy = 11
	now := time.Now().Format("15:04")
	d.modernCenteredText(img, d.smallFace, now, image.Rect(84, 0, 156, 22), 16, colorText)
	drawStatusWiFi(d, img, 174, cy)
	drawStatusBluetooth(d, img, 192, cy)
	drawStatusBattery(d, img, 207, cy)
}

func drawStatusWiFi(d *Display, img *image.RGBA, cx, cy int) {
	for _, radius := range []int{3, 6} {
		var previous image.Point
		for step := 0; step <= 8; step++ {
			angle := math.Pi + math.Pi*float64(step)/8
			point := image.Pt(cx+int(math.Round(math.Cos(angle)*float64(radius))),
				cy+int(math.Round(math.Sin(angle)*float64(radius))))
			if step > 0 {
				d.modernLine(img, previous, point, colorText)
			}
			previous = point
		}
	}
	d.fillRect(img, image.Rect(cx, cy+4, cx+2, cy+6), colorText)
}

func drawStatusBluetooth(d *Display, img *image.RGBA, cx, cy int) {
	center := image.Pt(cx, cy)
	points := []image.Point{
		image.Pt(cx, cy-7), image.Pt(cx+4, cy-3), center,
		image.Pt(cx+4, cy+3), image.Pt(cx, cy+7), image.Pt(cx, cy-7),
		image.Pt(cx-4, cy-3), center, image.Pt(cx-4, cy+3),
	}
	for i := 1; i < len(points); i++ {
		d.modernLine(img, points[i-1], points[i], colorText)
	}
}

func drawStatusBattery(d *Display, img *image.RGBA, x, y int) {
	d.fillRect(img, image.Rect(x, y-5, x+15, y+5), colorMuted)
	d.fillRect(img, image.Rect(x+1, y-4, x+14, y+4), colorBackground)
	d.fillRect(img, image.Rect(x+2, y-3, x+11, y+3), colorText)
	d.fillRect(img, image.Rect(x+15, y-2, x+17, y+2), colorMuted)
}

func (d *Display) modernLine(img *image.RGBA, from, to image.Point, tint color.Color) {
	dx, dy := absInt(to.X-from.X), absInt(to.Y-from.Y)
	steps := max(dx, dy)
	for i := 0; i <= steps; i++ {
		x := from.X + (to.X-from.X)*i/max(steps, 1)
		y := from.Y + (to.Y-from.Y)*i/max(steps, 1)
		d.fillRect(img, image.Rect(x, y, x+1, y+1), tint)
	}
}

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
