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

//go:embed vinyl.png
var vinylAsset []byte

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
	value := t.NowPlaying.VinylColor
	if palette := t.NowPlaying.VinylPalette; len(palette) > 0 {
		hash := fnv.New32a()
		_, _ = hash.Write([]byte(s.Player.Track.ID))
		value = palette[int(hash.Sum32()%uint32(len(palette)))]
	}
	disc := parseThemeColor(value)
	angle := 0.0
	px := scaleRect(r, d.scaleX, d.scaleY).Intersect(img.Bounds())
	cx, cy := float64(px.Min.X+px.Max.X)/2, float64(px.Min.Y+px.Max.Y)/2
	radius := float64(min(px.Dx(), px.Dy()))/2 - 1
	if radius <= 0 {
		return
	}
	source := d.vinylImage(disc, parseThemeColor(t.Colors.Accent))
	sourceBounds := source.Bounds()
	scale := math.Min(float64(px.Dx())/float64(sourceBounds.Dx()), float64(px.Dy())/float64(sourceBounds.Dy()))
	sourceCenterX := float64(sourceBounds.Min.X+sourceBounds.Max.X) / 2
	sourceCenterY := float64(sourceBounds.Min.Y+sourceBounds.Max.Y) / 2
	cosAngle, sinAngle := math.Cos(angle)*scale, math.Sin(angle)*scale
	transform := f64.Aff3{
		cosAngle, -sinAngle, cx - cosAngle*sourceCenterX + sinAngle*sourceCenterY,
		sinAngle, cosAngle, cy - sinAngle*sourceCenterX - cosAngle*sourceCenterY,
	}
	xdraw.ApproxBiLinear.Transform(img, transform, source, sourceBounds, xdraw.Over, nil)
	if t.NowPlaying.ShowNeedle {
		d.renderVinylTonearm(img, s, t, cx, cy, radius, angle)
	}
}

func (d *Display) vinylImage(tint, accent color.RGBA) *image.NRGBA {
	defaultTheme := theme.Default()
	defaultTint := parseThemeColor(defaultTheme.NowPlaying.VinylColor)
	defaultAccent := parseThemeColor(defaultTheme.Colors.Accent)
	if tint == defaultTint && accent == defaultAccent {
		return d.vinyl.source
	}

	d.vinyl.mu.Lock()
	defer d.vinyl.mu.Unlock()
	if d.vinyl.tinted != nil && d.vinyl.tint == tint && d.vinyl.accent == accent {
		return d.vinyl.tinted
	}
	tinted := image.NewNRGBA(d.vinyl.source.Bounds())
	copy(tinted.Pix, d.vinyl.source.Pix)
	for y := d.vinyl.source.Bounds().Min.Y; y < d.vinyl.source.Bounds().Max.Y; y++ {
		for x := d.vinyl.source.Bounds().Min.X; x < d.vinyl.source.Bounds().Max.X; x++ {
			original := d.vinyl.source.NRGBAAt(x, y)
			if original.A == 0 {
				continue
			}
			labelPixel := float64(original.R) > float64(original.G)*1.3 &&
				float64(original.R) > float64(original.B)*1.3 && original.R > 55
			if labelPixel && accent != defaultAccent {
				tinted.SetNRGBA(x, y, tintVinylPixel(original, accent, .62))
			} else if !labelPixel && tint != defaultTint && original.R < 145 && original.G < 145 && original.B < 145 {
				tinted.SetNRGBA(x, y, tintVinylPixel(original, tint, .72))
			}
		}
	}
	d.vinyl.tinted, d.vinyl.tint, d.vinyl.accent = tinted, tint, accent
	return tinted
}

func tintVinylPixel(original color.NRGBA, tint color.RGBA, amount float64) color.NRGBA {
	luminance := .2126*float64(original.R) + .7152*float64(original.G) + .0722*float64(original.B)
	shade := math.Min(1, luminance/180)
	channel := func(value uint8, tintValue uint8) uint8 {
		target := float64(tintValue) * shade
		return uint8(math.Round(float64(value)*(1-amount) + target*amount))
	}
	return color.NRGBA{
		R: channel(original.R, tint.R),
		G: channel(original.G, tint.G),
		B: channel(original.B, tint.B),
		A: original.A,
	}
}

func (d *Display) renderVinylTonearm(img *image.RGBA, s app.AppState, t theme.Theme, cx, cy, radius, angle float64) {
	scale := math.Sqrt(d.scaleX * d.scaleY)
	pivot := image.Pt(int(cx+radius*.91), int(cy-radius*.74))
	parked := image.Pt(int(cx+radius*.82), int(cy-radius*.38))
	target := parked
	if s.Player.Status == app.StatusPlaying {
		target = image.Pt(int(cx+radius*.49), int(cy+radius*.41))
		if t.NowPlaying.Animate && s.Player.Position < 700*time.Millisecond {
			progress := math.Max(0, math.Min(1, float64(s.Player.Position)/float64(700*time.Millisecond)))
			target = image.Pt(
				int(float64(parked.X)+float64(target.X-parked.X)*progress),
				int(float64(parked.Y)+float64(target.Y-parked.Y)*progress),
			)
		}
	}

	p1 := image.Pt(int(cx+radius*.89), int(cy-radius*.22))
	p2 := image.Pt(int(cx+radius*.78), int(cy+radius*.19))
	previous := pivot
	for step := 1; step <= 32; step++ {
		fraction := float64(step) / 32
		u := 1 - fraction
		point := image.Pt(
			int(u*u*u*float64(pivot.X)+3*u*u*fraction*float64(p1.X)+3*u*fraction*fraction*float64(p2.X)+fraction*fraction*fraction*float64(target.X)),
			int(u*u*u*float64(pivot.Y)+3*u*u*fraction*float64(p1.Y)+3*u*fraction*fraction*float64(p2.Y)+fraction*fraction*fraction*float64(target.Y)),
		)
		drawVinylLine(img, previous, point, max(2, int(math.Round(5.5*scale))), color.RGBA{R: 9, G: 8, B: 8, A: 255})
		drawVinylLine(img, previous, point, max(1, int(math.Round(3*scale))), color.RGBA{R: 112, G: 103, B: 95, A: 255})
		drawVinylLine(img, previous.Add(image.Pt(-1, -1)), point.Add(image.Pt(-1, -1)),
			max(1, int(math.Round(scale))), color.RGBA{R: 213, G: 200, B: 186, A: 255})
		previous = point
	}

	logicalPivot := image.Pt(int(float64(pivot.X)/d.scaleX), int(float64(pivot.Y)/d.scaleY))
	pivotRadius := max(3, int(math.Round(radius*.105/scale)))
	d.modernCircle(img, logicalPivot.X, logicalPivot.Y, pivotRadius, color.RGBA{R: 40, G: 36, B: 33, A: 255})
	d.modernCircle(img, logicalPivot.X, logicalPivot.Y, max(2, pivotRadius-2), color.RGBA{R: 117, G: 106, B: 96, A: 255})
	d.modernCircle(img, logicalPivot.X, logicalPivot.Y, max(1, pivotRadius/3), color.RGBA{R: 57, G: 52, B: 48, A: 255})

	tangent := math.Atan2(float64(target.Y-p2.Y), float64(target.X-p2.X))
	drawVinylRotatedRect(img, target, radius*.12/scale, radius*.065/scale, tangent,
		color.RGBA{R: 34, G: 31, B: 29, A: 255}, d.scaleX, d.scaleY)
	drawVinylRotatedRect(img, target, radius*.09/scale, radius*.038/scale, tangent,
		color.RGBA{R: 119, G: 108, B: 98, A: 255}, d.scaleX, d.scaleY)
	stylus := image.Pt(target.X+int(math.Cos(tangent)*radius*.1), target.Y+int(math.Sin(tangent)*radius*.1))
	drawVinylLine(img, target, stylus, max(1, int(math.Round(scale))), color.RGBA{R: 213, G: 200, B: 186, A: 255})
}

func drawVinylLine(img *image.RGBA, from, to image.Point, width int, c color.RGBA) {
	dx, dy := absInt(to.X-from.X), absInt(to.Y-from.Y)
	steps := max(dx, dy)
	for step := 0; step <= steps; step++ {
		x := from.X + (to.X-from.X)*step/max(steps, 1)
		y := from.Y + (to.Y-from.Y)*step/max(steps, 1)
		for py := y - width/2; py < y+(width+1)/2; py++ {
			for px := x - width/2; px < x+(width+1)/2; px++ {
				if image.Pt(px, py).In(img.Bounds()) {
					img.SetRGBA(px, py, c)
				}
			}
		}
	}
}

func drawVinylRotatedRect(img *image.RGBA, center image.Point, halfLength, halfWidth, angle float64, c color.RGBA, scaleX, scaleY float64) {
	extent := math.Hypot(halfLength, halfWidth)
	bounds := image.Rect(
		center.X-int(math.Ceil(extent*scaleX))-1, center.Y-int(math.Ceil(extent*scaleY))-1,
		center.X+int(math.Ceil(extent*scaleX))+2, center.Y+int(math.Ceil(extent*scaleY))+2,
	).Intersect(img.Bounds())
	cosAngle, sinAngle := math.Cos(angle), math.Sin(angle)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			dx, dy := float64(x-center.X)/scaleX, float64(y-center.Y)/scaleY
			along := dx*cosAngle + dy*sinAngle
			across := -dx*sinAngle + dy*cosAngle
			if math.Abs(along) <= halfLength && math.Abs(across) <= halfWidth {
				img.SetRGBA(x, y, c)
			}
		}
	}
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
