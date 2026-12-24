package ui

import (
	_ "embed"
	"hash/fnv"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strconv"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/theme"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
)

//go:embed vinyl/vinyl.png
var vinylAsset []byte

//go:embed vinyl/disk.png
var platterAsset []byte

//go:embed vinyl/tonearm.png
var tonearmAsset []byte

const (
	vinylPlatterScale        = .92
	tonearmOuterGrooveRadius = 0.88
	tonearmInnerGrooveRadius = 0.40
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

func (d *Display) renderThemeArtwork(img *image.RGBA, s app.AppState, r image.Rectangle, t theme.Theme) {
	if r.Empty() {
		return
	}
	if t.NowPlaying.Artwork == "cassette" {
		d.renderCassette(img, s, r, t, false)
		return
	}
	if t.NowPlaying.Artwork == "cover" {
		d.fillRect(img, r, colorPanel)
		if s.Artwork != nil && !s.Artwork.Bounds().Empty() {
			dst := scaleRect(r, d.scaleX, d.scaleY)
			src := s.Artwork.Bounds()
			// Fill the square without letterboxing; crop a non-square source at
			// its centre instead of stretching the album artwork.
			side := min(src.Dx(), src.Dy())
			src = image.Rect(src.Min.X+(src.Dx()-side)/2, src.Min.Y+(src.Dy()-side)/2,
				src.Min.X+(src.Dx()+side)/2, src.Min.Y+(src.Dy()+side)/2)
			xdraw.BiLinear.Scale(img, dst, s.Artwork, src, draw.Src, nil)
		} else {
			label := "No cover artwork"
			d.drawText(img, d.smallFace, d.truncate(label, r.Dx()-8, d.smallFace), r.Min.X+4, r.Min.Y+r.Dy()/2, colorMuted)
		}
		d.roundCoverCorners(img, r, 9)
		return
	}
	if t.NowPlaying.Artwork != "vinyl" {
		return
	}
	labelColor := vinylColorForTrack(t, string(s.Player.Track.ID))
	inset := max(1, min(r.Dx(), r.Dy())/16)
	r = r.Inset(inset)
	now := time.Now()
	angle := d.vinylMotion.update(
		s.Player.Status == app.StatusPlaying && t.NowPlaying.Animate,
		s.Player.Track, t.NowPlaying.Animate, now,
	)
	transition := d.vinylMotion.trackTransition(now)
	px := scaleRect(r, d.scaleX, d.scaleY).Intersect(img.Bounds())
	cx, cy := float64(px.Min.X+px.Max.X)/2, float64(px.Min.Y+px.Max.Y)/2
	radius := float64(min(px.Dx(), px.Dy()))/2 - 1
	if radius <= 0 {
		return
	}
	source := d.vinylImage(labelColor)
	rotating := d.vinylMotion.rotating()
	drawDisc := func(discSource *image.RGBA, offsetX float64) {
		sourceBounds := discSource.Bounds()
		scale := math.Min(float64(px.Dx())/float64(sourceBounds.Dx()), float64(px.Dy())/float64(sourceBounds.Dy()))
		sourceCenterX := float64(sourceBounds.Min.X+sourceBounds.Max.X) / 2
		sourceCenterY := float64(sourceBounds.Min.Y+sourceBounds.Max.Y) / 2
		cosAngle, sinAngle := math.Cos(angle)*scale, math.Sin(angle)*scale
		transform := f64.Aff3{
			cosAngle, -sinAngle, cx - cosAngle*sourceCenterX + sinAngle*sourceCenterY,
			sinAngle, cosAngle, cy - sinAngle*sourceCenterX - cosAngle*sourceCenterY,
		}
		d.vinyl.discLayer.draw(img, discSource, transform, d.vinyl.discRadius, px, offsetX, rotating)
	}
	if transition.active {
		oldColor := vinylColorForTrack(t, string(transition.outgoingTrack.ID))
		oldSource := d.vinylImage(oldColor)
		if !transition.sliding {
			drawDisc(oldSource, 0)
		} else {
			d.vinyl.platterLayer.draw(img, d.vinyl.platter, px, cx, cy)
			travel := cx - float64(img.Bounds().Min.X) + radius + 1
			frame := vinylSlideFrameAt(transition.progress, travel)
			if frame.showOutgoing {
				drawDisc(oldSource, frame.outgoingOffset)
			}
			if frame.showIncoming {
				drawDisc(source, frame.incomingOffset)
			}
		}
	} else {
		drawDisc(source, 0)
	}
	if t.NowPlaying.ShowNeedle {
		d.renderVinylTonearm(img, s, t, cx, cy, radius)
	}
}

func vinylColorForTrack(t theme.Theme, trackID string) color.RGBA {
	value := t.NowPlaying.VinylColor
	if palette := t.NowPlaying.VinylPalette; len(palette) > 0 {
		hash := fnv.New32a()
		_, _ = hash.Write([]byte(trackID))
		value = palette[int(hash.Sum32()%uint32(len(palette)))]
	}
	return parseThemeColor(value)
}

type vinylSlideFrame struct {
	outgoingOffset float64
	incomingOffset float64
	showOutgoing   bool
	showIncoming   bool
}

func vinylSlideFrameAt(progress, travel float64) vinylSlideFrame {
	progress = clampUnit(progress)
	if progress < .5 {
		return vinylSlideFrame{
			outgoingOffset: -travel * smootherstep(progress*2),
			showOutgoing:   true,
		}
	}
	return vinylSlideFrame{
		incomingOffset: -travel * (1 - smootherstep((progress-.5)*2)),
		showIncoming:   true,
	}
}

type vinylHighlight struct {
	cx, cy, radius float64
	pixels         *image.RGBA
}

func (h *vinylHighlight) draw(img *image.RGBA, cx, cy, radius float64) {
	if h.pixels == nil || h.cx != cx || h.cy != cy || h.radius != radius {
		*h = vinylHighlight{cx: cx, cy: cy, radius: radius, pixels: vinylHighlightPixels(cx, cy, radius)}
	}
	overArtwork(img, h.pixels, h.pixels.Bounds().Min)
}

func vinylHighlightPixels(cx, cy, radius float64) *image.RGBA {
	bounds := image.Rect(
		int(math.Floor(cx-radius)), int(math.Floor(cy-radius)),
		int(math.Ceil(cx+radius)), int(math.Ceil(cy+radius)),
	)
	pixels := image.NewRGBA(bounds)
	const mainHighlightAngle = -2.35
	sin, cos := math.Sincos(mainHighlightAngle)
	gaussian := func(x float64) float64 { return math.Exp(-.5 * (x * x)) }
	drawBands(bounds, func(bounds image.Rectangle) {
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				dx, dy := float64(x)+.5-cx, float64(y)+.5-cy
				radial := math.Hypot(dx, dy) / radius
				if radial < .4 || radial > .97 {
					continue
				}
				// Both lobes are symmetric. Project onto the fixed highlight
				// axis once, instead of evaluating sin/cos for each lobe.
				angle := math.Atan2(math.Abs(dy*cos-dx*sin), math.Abs(dx*cos+dy*sin))
				radialOffset := radial - .72
				diffuseRadial := gaussian(radialOffset / .33)
				broadRadial := gaussian(radialOffset / .24)
				streakRadial := gaussian(radialOffset / .27)
				intensity := 0.0
				for _, delta := range [...]float64{angle, math.Pi - angle} {
					diffuse := gaussian(delta/.5) * diffuseRadial
					broad := gaussian(delta/.28) * broadRadial
					streak := gaussian(delta/.075) * streakRadial
					intensity += .15*diffuse + .32*broad + .42*streak
				}
				alpha := int(math.Round(150 * intensity))
				pixels.SetRGBA(x, y, color.RGBA{
					R: uint8((230*alpha + 127) / 255), G: uint8((226*alpha + 127) / 255),
					B: uint8((218*alpha + 127) / 255), A: uint8(alpha),
				})
			}
		}
	})
	return pixels
}

func (d *Display) syncTonearm(s app.AppState) {
	d.tonearm.playbackProgress(s, false, time.Now())
	onRecord := s.Player.Status == app.StatusPlaying
	switch s.TonearmTarget {
	case app.TonearmOnRecord:
		onRecord = true
	case app.TonearmOffRecord:
		onRecord = false
	}
	d.tonearm.update(onRecord, false, true, time.Now())
}

func (d *Display) vinylImage(tint color.RGBA) *image.RGBA {
	d.vinyl.mu.Lock()
	defer d.vinyl.mu.Unlock()
	if d.vinyl.tinted != nil && d.vinyl.tint == tint {
		return d.vinyl.tinted
	}
	if d.vinyl.previousTinted != nil && d.vinyl.previousTint == tint {
		d.vinyl.tinted, d.vinyl.previousTinted = d.vinyl.previousTinted, d.vinyl.tinted
		d.vinyl.tint, d.vinyl.previousTint = d.vinyl.previousTint, d.vinyl.tint
		return d.vinyl.tinted
	}
	// Only the label changes between tracks. Reuse premultiplied grooves,
	// and keep the last record intact for the outgoing animation.
	tinted := image.NewRGBA(d.vinyl.source.Bounds())
	if d.vinyl.tinted == nil {
		draw.Draw(tinted, tinted.Bounds(), d.vinyl.source, tinted.Bounds().Min, draw.Src)
	} else {
		copy(tinted.Pix, d.vinyl.tinted.Pix)
	}
	tintVinylLabel(tinted, d.vinyl.source, tint)
	d.vinyl.previousTinted, d.vinyl.previousTint = d.vinyl.tinted, d.vinyl.tint
	d.vinyl.tinted, d.vinyl.tint = tinted, tint
	return tinted
}

func tintVinylLabel(record *image.RGBA, source *image.NRGBA, tint color.RGBA) {
	// Geometry and reference paper luminance measured on the embedded vinyl PNG.
	const centerX, centerY, radiusX, radiusY = 623, 622, 213, 216
	const spindleX, spindleY, spindleRadius = 625, 616, 28
	const paperWhite = 244
	bounds := image.Rect(centerX-radiusX, centerY-radiusY, centerX+radiusX, centerY+radiusY).Intersect(record.Bounds())
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			dx, dy := int64(x-centerX), int64(y-centerY)
			spindleDX, spindleDY := x-spindleX, y-spindleY
			if dx*dx*radiusY*radiusY+dy*dy*radiusX*radiusX > radiusX*radiusX*radiusY*radiusY ||
				spindleDX*spindleDX+spindleDY*spindleDY <= spindleRadius*spindleRadius {
				continue
			}
			pixel := source.NRGBAAt(x, y)
			luminance := (54*int(pixel.R) + 183*int(pixel.G) + 19*int(pixel.B) + 128) / 256
			if luminance < 24 || pixel.A == 0 {
				continue
			}
			shade := func(channel uint8) uint8 {
				return uint8(min(255, (int(channel)*luminance+paperWhite/2)/paperWhite))
			}
			pixel.R, pixel.G, pixel.B = shade(tint.R), shade(tint.G), shade(tint.B)
			r, g, b, a := pixel.RGBA()
			record.SetRGBA(x, y, color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: uint8(a >> 8)})
		}
	}
}

func (d *Display) renderVinylTonearm(img *image.RGBA, s app.AppState, t theme.Theme, cx, cy, radius float64) {
	pivot := image.Pt(int(cx+radius*.91), int(cy-radius*.74))
	source := d.vinyl.tonearm
	bounds := source.Bounds()
	sourcePivot := image.Pt(int(float64(bounds.Dx())*.79), int(float64(bounds.Dy())*.18))
	sourceTip := image.Pt(int(float64(bounds.Dx())*.20), int(float64(bounds.Dy())*.96))
	sourceAngle := math.Atan2(float64(sourceTip.Y-sourcePivot.Y), float64(sourceTip.X-sourcePivot.X))
	sourceLength := math.Hypot(float64(sourceTip.X-sourcePivot.X), float64(sourceTip.Y-sourcePivot.Y))
	armLength := math.Hypot(float64(int(cx+radius*.49)-pivot.X), float64(int(cy+radius*.41)-pivot.Y))
	playbackProgress := d.tonearm.playbackProgress(s, t.NowPlaying.Animate, time.Now())
	grooveRadius := radius * (tonearmOuterGrooveRadius +
		(tonearmInnerGrooveRadius-tonearmOuterGrooveRadius)*playbackProgress)
	playingAngle, ok := tonearmAngleForRadius(cx, cy, pivot, armLength, grooveRadius)
	if !ok {
		return
	}
	outerAngle, ok := tonearmAngleForRadius(cx, cy, pivot, armLength, radius*tonearmOuterGrooveRadius)
	if !ok {
		return
	}
	parkedAngle := outerAngle - 2*math.Pi/15
	onRecord := s.Player.Status == app.StatusPlaying
	if s.Player.Status == app.StatusStarting {
		onRecord = true
	}
	switch s.TonearmTarget {
	case app.TonearmOnRecord:
		onRecord = true
	case app.TonearmOffRecord:
		onRecord = false
	}
	if d.vinylMotion.stoppingForTrackChange() {
		onRecord = false
	}
	explicitTarget := s.TonearmTarget != app.TonearmFollowPlayback
	progress := d.tonearm.update(onRecord, t.NowPlaying.Animate, explicitTarget, time.Now())
	angle := parkedAngle + (playingAngle-parkedAngle)*progress
	// Reuse the needle layer while its tip moves less than a quarter pixel.
	angle = math.Round(angle*armLength*4) / (armLength * 4)
	scale := armLength / sourceLength
	rotation := angle - sourceAngle
	cosAngle, sinAngle := math.Cos(rotation)*scale, math.Sin(rotation)*scale
	transform := f64.Aff3{
		cosAngle, -sinAngle, float64(pivot.X) - cosAngle*float64(sourcePivot.X) + sinAngle*float64(sourcePivot.Y),
		sinAngle, cosAngle, float64(pivot.Y) - sinAngle*float64(sourcePivot.X) - cosAngle*float64(sourcePivot.Y),
	}
	shadowOffset := max(1.0, radius*.018)
	shadowTransform := transform
	shadowTransform[2] += shadowOffset
	shadowTransform[5] += shadowOffset
	d.vinyl.needleLayer.draw(img, source, d.vinyl.tonearmShadow, d.vinyl.tonearmBounds, transform, shadowTransform)
}

func tonearmAngleForRadius(cx, cy float64, pivot image.Point, armLength, radius float64) (float64, bool) {
	dx, dy := float64(pivot.X)-cx, float64(pivot.Y)-cy
	pivotDistance := math.Hypot(dx, dy)
	if pivotDistance == 0 || radius <= 0 {
		return 0, false
	}
	cosine := (pivotDistance*pivotDistance + radius*radius - armLength*armLength) /
		(2 * pivotDistance * radius)
	if cosine < -1 || cosine > 1 {
		return 0, false
	}
	stylusAngle := math.Atan2(dy, dx) + math.Acos(cosine)
	stylusX := cx + radius*math.Cos(stylusAngle)
	stylusY := cy + radius*math.Sin(stylusAngle)
	return math.Atan2(stylusY-float64(pivot.Y), stylusX-float64(pivot.X)), true
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// roundCoverCorners rounds the true album raster after scaling, so cover art
// has the same radius at 1x and 2x and no sharp rectangular bitmap corners.
func (d *Display) roundCoverCorners(img *image.RGBA, r image.Rectangle, radius int) {
	r = scaleRect(r, d.scaleX, d.scaleY).Intersect(img.Bounds())
	if r.Empty() {
		return
	}
	radius = min(radius*max(1, int(math.Round(math.Sqrt(d.scaleX*d.scaleY)))), r.Dx()/2, r.Dy()/2)
	if radius <= 0 {
		return
	}
	background := d.themeColor(colorBackground)
	for y := 0; y < radius; y++ {
		for x := 0; x < radius; x++ {
			dx, dy := float64(radius-x)-.5, float64(radius-y)-.5
			if dx*dx+dy*dy <= float64(radius*radius) {
				continue
			}
			for _, point := range []image.Point{
				image.Pt(r.Min.X+x, r.Min.Y+y),
				image.Pt(r.Max.X-1-x, r.Min.Y+y),
				image.Pt(r.Min.X+x, r.Max.Y-1-y),
				image.Pt(r.Max.X-1-x, r.Max.Y-1-y),
			} {
				img.Set(point.X, point.Y, background)
			}
		}
	}
}
