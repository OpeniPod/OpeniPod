package ui

import (
	"bytes"
	_ "embed"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"sync"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/music"
	"github.com/OpeniPod/OpeniPod/internal/theme"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
)

//go:embed cassette/cassette.png
var cassetteAsset []byte

//go:embed cassette/cassette-player.png
var cassettePlayerAsset []byte

//go:embed cassette/mechanism.jpg
var cassetteMechanism []byte

type cassetteSources struct {
	tape      *image.NRGBA
	player    image.Image
	buttons   [len(cassetteButtonRects)]image.Image
	mechanism image.Image
}

type cassetteArtwork struct {
	cassetteSources
	once   sync.Once
	bay    *image.RGBA
	err    error
	motion cassetteMotion
	bezel  *image.RGBA
	loaded *image.RGBA
}

const (
	cassetteInsertDuration = 1250 * time.Millisecond
	cassetteEjectDuration  = 220 * time.Millisecond
	cassetteButtonDuration = 270 * time.Millisecond
	cassetteLeftReel       = 474.0
	cassetteRightReel      = 1106.0
	cassetteReelY          = 455.5
)

type tapeButton uint8

const (
	tapePause tapeButton = iota
	tapePrevious
	tapePlay
	tapeNext
	tapeStart
)

var cassetteButtonRects = [...]image.Rectangle{
	tapePause:    image.Rect(246, 77, 380, 129),
	tapePrevious: image.Rect(386, 77, 517, 129),
	tapePlay:     image.Rect(527, 77, 702, 129),
	tapeNext:     image.Rect(710, 77, 863, 129),
	tapeStart:    image.Rect(865, 77, 994, 129),
}

type cassetteMotion struct {
	track         music.TrackID
	started       time.Time
	buttonStarted time.Time
	actionAt      time.Time
	action        tapeButton
	status        app.PlaybackStatus
	pendingStart  bool
	sampleTime    time.Time
	position      time.Duration
	playing       bool
	animating     bool
	reelsOnly     bool
	replacing     bool
}

func (m *cassetteMotion) update(s app.PlayerState, animate bool, now time.Time) (load, angle float64) {
	if !s.HasTrack {
		*m = cassetteMotion{}
		return 0, 0
	}
	if m.track != s.Track.ID || m.sampleTime.IsZero() {
		replacing := !m.sampleTime.IsZero() && m.track != s.Track.ID
		*m = cassetteMotion{track: s.Track.ID, replacing: replacing}
		if replacing || s.Position < 500*time.Millisecond && s.Status != app.StatusPaused {
			m.started = now
			m.pendingStart = true
		} else {
			// Opening the deck on an already playing track is not a new action.
			m.status = s.Status
		}
	}
	switch {
	case s.Status == app.StatusStarting && m.status != app.StatusStarting:
		m.pendingStart = true
	case s.Status == app.StatusPlaying && m.status != app.StatusPlaying:
		m.action, m.actionAt = tapePlay, now
		if m.pendingStart {
			m.buttonStarted, m.pendingStart = now, false
		}
	case s.Status == app.StatusPaused && m.status == app.StatusPlaying:
		m.action, m.actionAt = tapePause, now
	}
	m.status = s.Status
	playing := s.Status == app.StatusPlaying
	if m.sampleTime.IsZero() || m.position != s.Position || m.playing != playing {
		m.position, m.sampleTime, m.playing = s.Position, now, playing
	}
	load = 1
	if animate && !m.started.IsZero() {
		age := now.Sub(m.started)
		if m.replacing && age < cassetteEjectDuration {
			load = 1 - smootherstep(float64(age)/float64(cassetteEjectDuration))
		} else {
			delay := 150 * time.Millisecond
			if m.replacing {
				delay += cassetteEjectDuration
			}
			load = smootherstep(float64(age-delay) / float64(cassetteInsertDuration-delay))
		}
	}
	position := m.position
	if playing {
		position += min(250*time.Millisecond, max(0, now.Sub(m.sampleTime)))
	}
	moving := !m.started.IsZero() && now.Sub(m.started) < cassetteInsertDuration ||
		!m.buttonStarted.IsZero() && now.Sub(m.buttonStarted) < cassetteButtonDuration ||
		!m.actionAt.IsZero() && now.Sub(m.actionAt) < cassetteButtonDuration
	m.animating = animate && (playing || moving)
	m.reelsOnly = animate && playing && !moving
	if animate {
		angle = float64(position%(2400*time.Millisecond)) / float64(2400*time.Millisecond) * 2 * math.Pi
	}
	return load, angle
}

var embeddedCassette = sync.OnceValues(func() (cassetteSources, error) {
	var a cassetteSources
	tape, err := decodeNRGBA(cassetteAsset)
	if err != nil {
		return a, err
	}
	a.tape = tape
	player, err := png.Decode(bytes.NewReader(cassettePlayerAsset))
	if err != nil {
		return a, err
	}
	bezel := image.NewNRGBA(player.Bounds())
	draw.Draw(bezel, bezel.Bounds(), player, player.Bounds().Min, draw.Src)
	for i, bounds := range cassetteButtonRects {
		button := image.NewNRGBA(bounds)
		draw.Draw(button, bounds, player, bounds.Min, draw.Src)
		draw.Draw(bezel, bounds, image.Transparent, image.Point{}, draw.Src)
		a.buttons[i] = button
	}
	a.player = bezel
	a.mechanism, err = jpeg.Decode(bytes.NewReader(cassetteMechanism))
	return a, err
})

func (a *cassetteArtwork) load() error {
	a.once.Do(func() {
		a.cassetteSources, a.err = embeddedCassette()
	})
	return a.err
}

func (d *Display) renderCassette(img *image.RGBA, s app.AppState, r image.Rectangle, t theme.Theme, partial bool) image.Rectangle {
	px := scaleRect(r, d.scaleX, d.scaleY).Intersect(img.Bounds())
	if px.Dx() <= 4 || px.Empty() || d.cassette == nil {
		return px
	}
	if err := d.cassette.load(); err != nil {
		d.drawText(img, d.smallFace, "Artwork unavailable", r.Min.X, r.Min.Y+r.Dy()/2, colorError)
		return px
	}
	img = img.SubImage(px).(*image.RGBA)
	device := d.cassette.player.Bounds()
	deviceScale := math.Min(float64(px.Dx()-4)/float64(device.Dx()), float64(px.Dy())*.88/float64(device.Dy()))
	deviceX := float64(px.Min.X) + (float64(px.Dx())-float64(device.Dx())*deviceScale)/2
	deviceY := float64(px.Min.Y) + float64(px.Dy())*.02
	window := image.Rect(int(deviceX+155*deviceScale), int(deviceY+429*deviceScale), int(deviceX+1094*deviceScale), int(deviceY+857*deviceScale)).Intersect(px)
	source := d.cassette.tape.Bounds()
	scale := cassetteTapeScale(window.Dx(), source.Dx())
	x := float64(window.Min.X+window.Max.X)/2 - float64(source.Dx())*scale/2
	if !window.Empty() {
		bay := d.cassette.bay
		if bay == nil || bay.Bounds().Size() != window.Size() {
			bay = prepareCassetteBay(d.cassette.mechanism, window.Size(), source.Dx())
			d.cassette.bay = bay
			d.cassette.loaded = nil
		}
	}
	now := time.Now()
	load, angle := d.cassette.motion.update(s.Player, t.NowPlaying.Animate, now)
	switch d.transport.button.(type) {
	case app.PreviousPressed, app.NextPressed:
		d.cassette.motion.animating = d.cassette.motion.animating ||
			t.NowPlaying.Animate && now.Before(d.transport.until)
	}
	y := float64(window.Min.Y+window.Max.Y)/2 - cassetteReelY*scale - (1-load)*float64(device.Dy())*deviceScale*.55
	if !window.Empty() {
		inside := img.SubImage(window).(*image.RGBA)
		// Once the tape has settled, only the reels move. Cache the scaled
		// tape over the bay; never sample a previous frame's rotated hubs.
		if load == 1 && d.cassette.loaded != nil {
			draw.Draw(inside, window, d.cassette.loaded, image.Point{}, draw.Src)
		} else {
			draw.Draw(inside, window, d.cassette.bay, image.Point{}, draw.Src)
			if load > 0 {
				xdraw.ApproxBiLinear.Transform(inside, f64.Aff3{scale, 0, x, 0, scale, y}, d.cassette.tape, source, xdraw.Over, nil)
			}
			if load == 1 {
				d.cassette.loaded = image.NewRGBA(image.Rectangle{Max: window.Size()})
				draw.Draw(d.cassette.loaded, d.cassette.loaded.Bounds(), inside, window.Min, draw.Src)
			}
		}
		if load > 0 && t.NowPlaying.Animate {
			for _, centerX := range []float64{cassetteLeftReel, cassetteRightReel} {
				d.rotateCassetteHub(inside, d.cassette.bay, window.Min, x, y, scale, centerX, cassetteReelY, 168, angle)
			}
		}
		if partial {
			overArtwork(inside, d.cassette.bezel, px.Min)
			return window
		}
	}
	// Cache the sized bezel, which masks the tape behind the edges of the door.
	if d.cassette.bezel == nil || d.cassette.bezel.Bounds().Size() != px.Size() {
		bezel := image.NewRGBA(image.Rectangle{Max: px.Size()})
		xdraw.ApproxBiLinear.Transform(bezel, f64.Aff3{
			deviceScale, 0, deviceX - float64(px.Min.X),
			0, deviceScale, deviceY - float64(px.Min.Y),
		}, d.cassette.player, device, xdraw.Over, nil)
		d.cassette.bezel = bezel
	}
	overArtwork(img, d.cassette.bezel, px.Min)
	buttonClip := image.Rect(px.Min.X, px.Min.Y, px.Max.X, int(math.Ceil(deviceY+129*deviceScale))).Intersect(px)
	buttonLayer := img.SubImage(buttonClip).(*image.RGBA)
	for i, bounds := range cassetteButtonRects {
		depth := 0.0
		if t.NowPlaying.Animate {
			depth = d.cassette.motion.pressDepth(tapeButton(i), *d.transport, now) * deviceScale
		}
		xdraw.ApproxBiLinear.Transform(buttonLayer, f64.Aff3{
			deviceScale, 0, deviceX,
			0, deviceScale, deviceY + depth,
		}, d.cassette.buttons[i], bounds, xdraw.Over, nil)
	}
	return px
}

func (m cassetteMotion) pressDepth(button tapeButton, input transportFeedback, now time.Time) float64 {
	var pressedAt time.Time
	duration := cassetteButtonDuration
	switch button {
	case tapeStart:
		pressedAt = m.buttonStarted
	case tapePlay, tapePause:
		if button == m.action {
			pressedAt = m.actionAt
		}
	case tapePrevious, tapeNext:
		if (button == tapePrevious && input.button == (app.PreviousPressed{})) ||
			(button == tapeNext && input.button == (app.NextPressed{})) {
			duration = transportPulseDuration
			pressedAt = input.until.Add(-duration)
		}
	}
	age := now.Sub(pressedAt)
	if pressedAt.IsZero() || age <= 0 || age >= duration {
		return 0
	}
	progress := float64(age) / float64(duration)
	return 27 * smootherstep(min(progress/.3, (1-progress)/.55))
}

func cassetteTapeScale(bayWidth, tapeWidth int) float64 {
	return float64(bayWidth) * 1.10 / float64(tapeWidth)
}

// Register the two spindle centers in the mechanism photo with the centers of
// the tape holes. The three column bands preserve the surrounding deck, and
// the two row bands put the spindle axis at the exact height of the tape.
func prepareCassetteBay(mechanism image.Image, size image.Point, tapeWidth int) *image.RGBA {
	bay := image.NewRGBA(image.Rectangle{Max: size})
	scale := cassetteTapeScale(size.X, tapeWidth)
	left := float64(size.X)/2 - float64(tapeWidth)*scale/2
	dstX := [4]int{0, int(math.Round(left + cassetteLeftReel*scale)),
		int(math.Round(left + cassetteRightReel*scale)), size.X}
	dstY := [3]int{0, (size.Y + 1) / 2, size.Y}
	// The spindles in mechanism.jpg are at (660, 560) and (1125, 560).
	srcX, srcY := [4]int{308, 660, 1125, 1456}, [3]int{197, 560, 870}
	for row := range 2 {
		for col := range 3 {
			to := image.Rect(dstX[col], dstY[row], dstX[col+1], dstY[row+1])
			from := image.Rect(srcX[col], srcY[row], srcX[col+1], srcY[row+1])
			if !to.Empty() {
				xdraw.ApproxBiLinear.Scale(bay, to, mechanism, from, draw.Src, nil)
			}
		}
	}
	// Shade the perimeter as a recess beneath the cassette door.
	for y := range size.Y {
		for x := range size.X {
			edgeX := float64(min(x, size.X-1-x)) / float64(max(1, size.X))
			edgeY := float64(min(y, size.Y-1-y)) / float64(max(1, size.Y))
			shade := .72 - .38*(1-smootherstep(edgeX/.07)) - .21*(1-smootherstep(edgeY/.13))
			i := bay.PixOffset(x, y)
			for channel := range 3 {
				bay.Pix[i+channel] = uint8(float64(bay.Pix[i+channel]) * shade)
			}
		}
	}
	return bay
}

func (d *Display) rotateCassetteHub(img *image.RGBA, backdrop *image.RGBA, bayOrigin image.Point, x, y, scale, sourceX, sourceY, radius, angle float64) {
	cx, cy := x+sourceX*scale, y+sourceY*scale
	r := radius * scale
	bounds := image.Rect(int(cx-r)-1, int(cy-r)-1, int(cx+r)+2, int(cy+r)+2).Intersect(img.Bounds())
	cos, sin := math.Cos(angle), math.Sin(angle)
	for py := bounds.Min.Y; py < bounds.Max.Y; py++ {
		for px := bounds.Min.X; px < bounds.Max.X; px++ {
			dx, dy := (float64(px)+.5-cx)/scale, (float64(py)+.5-cy)/scale
			if dx*dx+dy*dy > radius*radius {
				continue
			}
			sx := int(math.Round(sourceX + dx*cos + dy*sin))
			sy := int(math.Round(sourceY - dx*sin + dy*cos))
			c := d.cassette.tape.NRGBAAt(sx, sy)
			a := uint32(c.A)
			behind := backdrop.RGBAAt(px-bayOrigin.X, py-bayOrigin.Y)
			img.SetRGBA(px, py, color.RGBA{
				R: uint8((uint32(c.R)*a + uint32(behind.R)*(255-a)) / 255),
				G: uint8((uint32(c.G)*a + uint32(behind.G)*(255-a)) / 255),
				B: uint8((uint32(c.B)*a + uint32(behind.B)*(255-a)) / 255), A: 255,
			})
		}
	}
}
