package ui

import (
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
		d.renderCassette(img, s, r, t)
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
