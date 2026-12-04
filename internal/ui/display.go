package ui

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/theme"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	ScreenWidth  = 240
	ScreenHeight = 320

	margin          = 16
	contentRight    = ScreenWidth - margin
	headerRuleY     = 27
	contentBottom   = 219
	errorTop        = 220
	errorBottom     = 250
	footerRuleY     = 254
	transportTop    = 254
	transportBottom = 284
	volumeTop       = 288
	volumeBottom    = 318
)

var (
	colorBackground = color.RGBA{R: 10, G: 18, B: 32, A: 255}
	colorPanel      = color.RGBA{R: 22, G: 34, B: 53, A: 255}
	colorSelected   = color.RGBA{R: 31, G: 62, B: 83, A: 255}
	colorText       = color.RGBA{R: 239, G: 245, B: 250, A: 255}
	colorMuted      = color.RGBA{R: 149, G: 167, B: 186, A: 255}
	colorAccent     = color.RGBA{R: 79, G: 209, B: 197, A: 255}
	colorError      = color.RGBA{R: 255, G: 132, B: 132, A: 255}
	colorErrorPanel = color.RGBA{R: 59, G: 35, B: 45, A: 255}
	colorProgress   = color.RGBA{R: 51, G: 69, B: 88, A: 255}
	colorPaused     = color.RGBA{R: 255, G: 201, B: 87, A: 255}
)

type Display struct {
	titleFace   font.Face
	bodyFace    font.Face
	smallFace   font.Face
	parsedFont  *opentype.Font
	scaledFaces *displayFaces
	scaleX      float64
	scaleY      float64
	canvasSize  image.Point
	palette     *theme.Colors
	themeFonts  *displayFaces
	fontSizes   [3]int
	vinyl       *vinylArtwork
}

type vinylArtwork struct {
	mu     sync.Mutex
	source *image.NRGBA
	tinted *image.NRGBA
	tint   color.RGBA
	accent color.RGBA
}

type displayFaces struct {
	scale float64
	sizes [3]int
	title font.Face
	body  font.Face
	small font.Face
}

// Control describes an actionable region in the 240x320 display coordinate
// system. Desktop adapters can scale Bounds with the rendered image and send
// Event when a pointer press lands inside it.
type Control struct {
	Bounds image.Rectangle
	Event  app.Event
}

type itemRegion struct {
	Bounds image.Rectangle
	Index  int
}

// screenLayout owns the geometry shared by rendering and pointer hit testing.
// Keeping the row rectangles here prevents a visual row and its hit region from
// drifting apart as screens are reflowed.
type screenLayout struct {
	homeRows         []itemRegion
	settingsRows     []itemRegion
	trackRows        []itemRegion
	trackVisibleRows int
	miniPlayer       image.Rectangle
	miniArtwork      image.Rectangle
	miniOpen         image.Rectangle
	miniPrevious     image.Rectangle
	miniPlayPause    image.Rectangle
	miniNext         image.Rectangle

	playbackInfo    image.Rectangle
	playbackModes   image.Rectangle
	progress        image.Rectangle
	progressHit     image.Rectangle // expanded touch target around the thin modern rail
	modern          bool
	headerTextY     int
	positionText    int
	durationText    int
	back            image.Rectangle
	previous        image.Rectangle
	playPause       image.Rectangle
	next            image.Rectangle
	volumeDown      image.Rectangle
	volumeUp        image.Rectangle
	volumeText      int
	volumeBar       image.Rectangle
	volumeValue     int
	contentBottom   int
	errorTop        int
	errorBottom     int
	footerRuleY     int
	transportTop    int
	transportBottom int
	volumeTop       int
	volumeBottom    int
	themed          bool
	metadata        image.Rectangle
	artwork         image.Rectangle
}

const (
	trackFirstY    = 35
	trackRowStep   = 35
	trackRowHeight = 33
	trackMaxRows   = 12
)

func layoutFor(state app.AppState) screenLayout {
	return layoutForSize(state, ScreenHeight)
}

func layoutForSize(state app.AppState, height int) screenLayout {
	height = max(ScreenHeight, height)
	contentBottom := height - 101
	errorTop := height - 100
	errorBottom := height - 70
	footerRule := height - 66
	transportBottom := height - 36
	volumeTop := height - 32
	volumeBottom := height - 2
	rowHeight, rowStep, rowMargin := trackRowHeight, trackRowStep, margin
	defaultTheme := activeTheme(state)
	rowHeight, rowStep, rowMargin = defaultTheme.TrackRowHeight, defaultTheme.TrackRowHeight+defaultTheme.TrackGap, defaultTheme.Margin
	trackListBottom := height - 58
	trackVisibleRows := max(1, 1+(trackListBottom-trackFirstY-rowHeight)/rowStep)
	trackVisibleRows = min(trackVisibleRows, trackMaxRows)
	miniTop := height - 52

	layout := screenLayout{
		trackVisibleRows: trackVisibleRows,
		miniPlayer:       image.Rect(10, miniTop, ScreenWidth-10, height-5),
		miniArtwork:      image.Rect(17, miniTop+7, 49, miniTop+39),
		miniOpen:         image.Rect(10, miniTop, 134, height-5),
		miniPrevious:     image.Rect(137, miniTop+4, 163, height-4),
		miniPlayPause:    image.Rect(167, miniTop+4, 193, height-4),
		miniNext:         image.Rect(197, miniTop+4, 223, height-4),
		playbackInfo:     image.Rect(margin, contentBottom-82, margin+97, contentBottom-59),
		playbackModes:    image.Rect(margin+105, contentBottom-82, contentRight, contentBottom-59),
		progress:         image.Rect(margin, contentBottom-29, contentRight, contentBottom-21),
		positionText:     contentBottom - 4,
		durationText:     contentBottom - 4,
		back:             image.Rect(margin, footerRule, 61, transportBottom),
		previous:         image.Rect(63, footerRule, 110, transportBottom),
		playPause:        image.Rect(112, footerRule, 166, transportBottom),
		next:             image.Rect(168, footerRule, contentRight, transportBottom),
		volumeDown:       image.Rect(margin, volumeTop, 53, volumeBottom),
		volumeUp:         image.Rect(187, volumeTop, contentRight, volumeBottom),
		volumeText:       volumeTop + 15,
		volumeBar:        image.Rect(106, volumeTop+10, 157, volumeTop+17),
		volumeValue:      volumeTop + 15,
		contentBottom:    contentBottom,
		errorTop:         errorTop,
		errorBottom:      errorBottom,
		footerRuleY:      footerRule,
		transportTop:     footerRule,
		transportBottom:  transportBottom,
		volumeTop:        volumeTop,
		volumeBottom:     volumeBottom,
	}
	homeStep := min(62, 39+max(0, height-ScreenHeight)/2)
	homeCount := state.HomeItemCount()
	if homeCount > 3 {
		homeStep = min(homeStep, (contentBottom-20-39-34)/(homeCount-1))
	}
	for i := 0; i < homeCount; i++ {
		y := 39 + i*homeStep
		layout.homeRows = append(layout.homeRows, itemRegion{
			Bounds: image.Rect(margin, y, contentRight, y+34), Index: i,
		})
	}
	settingsCount := state.SettingsItemCount()
	settingsHeight := min(29, (contentBottom-13-35)/settingsCount)
	settingsAvailable := max(settingsCount*settingsHeight, contentBottom-13-35)
	settingsGap := (settingsAvailable - settingsCount*settingsHeight) / max(1, settingsCount-1)
	for i := 0; i < settingsCount; i++ {
		y := 35 + i*(settingsHeight+settingsGap)
		layout.settingsRows = append(layout.settingsRows, itemRegion{
			Bounds: image.Rect(margin, y, contentRight, y+settingsHeight), Index: i,
		})
	}

	if modernNowPlaying(state) {
		applyModernLayout(&layout, state, height, activeTheme(state))
	}
	tracks := state.Library.Tracks
	if len(tracks) == 0 {
		return layout
	}
	selected := clamp(state.Navigation.TrackIndex, 0, len(tracks)-1)
	maxStart := max(0, len(tracks)-layout.trackVisibleRows)
	start := clamp(state.Navigation.TrackScrollOffset, 0, maxStart)
	if selected < start {
		start = selected
	} else if selected >= start+layout.trackVisibleRows {
		start = selected - layout.trackVisibleRows + 1
	}
	start = clamp(start, 0, maxStart)
	end := min(start+layout.trackVisibleRows, len(tracks))
	for i := start; i < end; i++ {
		row := i - start
		layout.trackRows = append(layout.trackRows, itemRegion{
			Bounds: image.Rect(rowMargin, trackFirstY+row*rowStep,
				ScreenWidth-rowMargin, trackFirstY+row*rowStep+rowHeight),
			Index: i,
		})
	}
	return layout
}

// Controls returns the actionable regions visible for state.
func Controls(state app.AppState) []Control {
	return ControlsForSize(state, image.Pt(ScreenWidth, ScreenHeight))
}

// ControlsForSize returns the actionable regions for the logical canvas size
// used by RenderSize. The content stays at the reference width and is centered
// when the canvas is wider.
func ControlsForSize(state app.AppState, size image.Point) []Control {
	return controlsForSize(state, size)
}

func (d *Display) ControlsForSize(state app.AppState, size image.Point) []Control {
	return controlsForSize(state, size)
}

func controlsForSize(state app.AppState, size image.Point) []Control {
	size.X = max(1, size.X)
	size.Y = max(ScreenHeight, size.Y)
	contentOffset := (size.X - ScreenWidth) / 2
	layout := layoutForSize(state, size.Y)
	controls := make([]Control, 0, 13)
	appendItems := func(rows []itemRegion, screen app.Screen) {
		for _, row := range rows {
			event := app.ItemActivated{Screen: screen, Index: row.Index}
			if screen == app.ScreenTracks {
				event.TrackID = state.Library.Tracks[row.Index].ID
			} else if screen == app.ScreenHome && row.Index == app.HomeContinueListening {
				event.TrackID = state.Player.Track.ID
			}
			controls = append(controls, Control{
				Bounds: row.Bounds.Add(image.Pt(contentOffset, 0)),
				Event:  event,
			})
		}
	}
	switch state.Screen {
	case app.ScreenHome:
		appendItems(layout.homeRows, app.ScreenHome)
	case app.ScreenTracks:
		appendItems(layout.trackRows, app.ScreenTracks)
		if state.Player.HasTrack {
			controls = append(controls,
				Control{Bounds: layout.miniOpen.Add(image.Pt(contentOffset, 0)), Event: app.OpenNowPlaying{}},
				Control{Bounds: layout.miniPrevious.Add(image.Pt(contentOffset, 0)), Event: app.PreviousPressed{}},
				Control{Bounds: layout.miniPlayPause.Add(image.Pt(contentOffset, 0)), Event: app.PlayPausePressed{}},
				Control{Bounds: layout.miniNext.Add(image.Pt(contentOffset, 0)), Event: app.NextPressed{}},
			)
		}
	case app.ScreenSettings:
		appendItems(layout.settingsRows, app.ScreenSettings)
	}

	if seekControlsAvailable(state) && state.Player.Track.Duration > 0 && !layout.progressHit.Empty() {
		// The desktop adapter maps pointer position to Fraction on release.
		controls = append(controls, Control{
			Bounds: layout.progressHit.Add(image.Pt(contentOffset, 0)),
			Event:  app.SeekTo{TrackID: state.Player.Track.ID},
		})
	}

	if state.Screen != app.ScreenTracks {
		controls = append(controls,
			Control{Bounds: layout.back.Add(image.Pt(contentOffset, 0)), Event: app.BackPressed{}},
			Control{Bounds: layout.previous.Add(image.Pt(contentOffset, 0)), Event: app.PreviousPressed{}},
			Control{Bounds: layout.playPause.Add(image.Pt(contentOffset, 0)), Event: app.PlayPausePressed{}},
			Control{Bounds: layout.next.Add(image.Pt(contentOffset, 0)), Event: app.NextPressed{}},
		)
		if !layout.modern {
			controls = append(controls,
				Control{Bounds: layout.volumeDown.Add(image.Pt(contentOffset, 0)), Event: app.VolumeChanged{Delta: -10}},
				Control{Bounds: layout.volumeUp.Add(image.Pt(contentOffset, 0)), Event: app.VolumeChanged{Delta: 10}},
			)
		}
	}
	return controls
}

// UseNativePanel is retained for existing call sites. OpeniPod never draws
// its own system panel or shade, regardless of desktop/session type.
func (d *Display) UseNativePanel() {}

func seekControlsAvailable(state app.AppState) bool {
	if state.Screen != app.ScreenNowPlaying || !state.Player.HasTrack {
		return false
	}
	return state.Player.Status == app.StatusPlaying || state.Player.Status == app.StatusPaused
}

func NewDisplay() (*Display, error) {
	parsed, err := opentype.Parse(goregular.TTF)
	if err != nil {
		return nil, fmt.Errorf("parse embedded display font: %w", err)
	}
	decodedVinyl, err := png.Decode(bytes.NewReader(vinylAsset))
	if err != nil {
		return nil, fmt.Errorf("decode embedded vinyl artwork: %w", err)
	}
	vinyl := image.NewNRGBA(decodedVinyl.Bounds())
	draw.Draw(vinyl, vinyl.Bounds(), decodedVinyl, decodedVinyl.Bounds().Min, draw.Src)

	faces, err := newDisplayFaces(parsed, 1, [3]int{19, 13, 10})
	if err != nil {
		return nil, err
	}
	return &Display{
		titleFace: faces.title, bodyFace: faces.body, smallFace: faces.small,
		parsedFont: parsed, vinyl: &vinylArtwork{source: vinyl},
	}, nil
}

func newDisplayFaces(parsed *opentype.Font, scale float64, sizesPoints [3]int) (*displayFaces, error) {
	faces := &displayFaces{scale: scale, sizes: sizesPoints}
	sizes := []struct {
		pointSize float64
		face      *font.Face
	}{
		{float64(sizesPoints[0]), &faces.title},
		{float64(sizesPoints[1]), &faces.body},
		{float64(sizesPoints[2]), &faces.small},
	}
	for _, entry := range sizes {
		face, err := opentype.NewFace(parsed, &opentype.FaceOptions{
			Size: entry.pointSize * scale, DPI: 72, Hinting: font.HintingFull,
		})
		if err != nil {
			_ = faces.close()
			return nil, fmt.Errorf("create display font face at %g points: %w", entry.pointSize*scale, err)
		}
		*entry.face = face
	}
	return faces, nil
}

func (f *displayFaces) close() error {
	var result error
	for _, face := range []font.Face{f.title, f.body, f.small} {
		if face != nil {
			result = errors.Join(result, face.Close())
		}
	}
	return result
}

func (d *Display) Close() error {
	result := errors.Join(d.titleFace.Close(), d.bodyFace.Close(), d.smallFace.Close())
	if d.themeFonts != nil {
		result = errors.Join(result, d.themeFonts.close())
		d.themeFonts = nil
	}
	if d.scaledFaces != nil {
		result = errors.Join(result, d.scaledFaces.close())
		d.scaledFaces = nil
	}
	return result
}

func (d *Display) Render(state app.AppState) *image.RGBA {
	return d.RenderSize(state, image.Pt(ScreenWidth, ScreenHeight))
}

// RenderSize renders into a logical canvas. The application content keeps its
// reference width and is centered on wider canvases; extra height is used by
// the page layout and bottom controls instead of stretching the image.
func (d *Display) RenderSize(state app.AppState, size image.Point) *image.RGBA {
	size.X = max(1, size.X)
	size.Y = max(ScreenHeight, size.Y)
	return d.RenderPixels(state, size, size)
}

// RenderPixels draws the logical layout directly at pixelSize. Vector fonts
// and geometry are rasterized at the output resolution instead of enlarging a
// low-resolution frame. Controls remain in logicalSize coordinates.
func (d *Display) RenderPixels(state app.AppState, logicalSize, pixelSize image.Point) *image.RGBA {
	logicalSize.X = max(1, logicalSize.X)
	logicalSize.Y = max(ScreenHeight, logicalSize.Y)
	pixelSize.X = max(1, pixelSize.X)
	pixelSize.Y = max(1, pixelSize.Y)
	scaleX := float64(pixelSize.X) / float64(logicalSize.X)
	scaleY := float64(pixelSize.Y) / float64(logicalSize.Y)
	scale := math.Sqrt(scaleX * scaleY)

	if t := themeForRender(state); t != nil {
		sizes := [3]int{t.TitleSize, t.BodySize, t.SmallSize}
		if d.themeFonts == nil || d.fontSizes != sizes {
			fresh, err := newDisplayFaces(d.parsedFont, 1, sizes)
			if err == nil {
				if d.themeFonts != nil {
					_ = d.themeFonts.close()
				}
				d.themeFonts, d.fontSizes = fresh, sizes
			}
		}
		if d.themeFonts != nil && d.fontSizes == sizes {
			// Use logical theme fonts to measure text and rasterize the same faces
			// directly at the compositor's pixel resolution.
			renderer := *d
			renderer.titleFace, renderer.bodyFace, renderer.smallFace = d.themeFonts.title, d.themeFonts.body, d.themeFonts.small
			renderer.palette = &t.Colors
			faces := d.facesForScale(scale, sizes)
			return renderer.renderPixels(state, logicalSize, pixelSize, scaleX, scaleY, faces)
		}
	}
	faces := d.facesForScale(scale, [3]int{19, 13, 10})
	return d.renderPixels(state, logicalSize, pixelSize, scaleX, scaleY, faces)
}

func (d *Display) facesForScale(scale float64, sizes [3]int) *displayFaces {
	if scale == 1 {
		if d.scaledFaces != nil {
			_ = d.scaledFaces.close()
			d.scaledFaces = nil
		}
		return nil
	}
	if d.scaledFaces != nil && d.scaledFaces.scale == scale && d.scaledFaces.sizes == sizes {
		return d.scaledFaces
	}
	faces, err := newDisplayFaces(d.parsedFont, scale, sizes)
	if err != nil {
		return nil
	}
	if d.scaledFaces != nil {
		_ = d.scaledFaces.close()
	}
	d.scaledFaces = faces
	return faces
}

func (d *Display) renderPixels(state app.AppState, logicalSize, pixelSize image.Point, scaleX, scaleY float64, faces *displayFaces) *image.RGBA {
	renderer := *d
	renderer.scaleX = scaleX
	renderer.scaleY = scaleY
	renderer.canvasSize = logicalSize
	renderer.scaledFaces = faces
	d = &renderer

	layout := layoutForSize(state, logicalSize.Y)
	img := image.NewRGBA(image.Rectangle{Max: pixelSize})
	draw.Draw(img, img.Bounds(), image.NewUniform(d.themeColor(colorBackground)), image.Point{}, draw.Src)
	contentBounds := scaleRect(image.Rect(0, 0, ScreenWidth, logicalSize.Y), scaleX, scaleY)
	content := image.NewRGBA(image.Rectangle{Max: contentBounds.Size()})
	d.renderGradientBackground(content, layout)

	if !layout.modern {
		if state.Screen == app.ScreenHome || state.Screen == app.ScreenTracks {
			header, tint := screenTitle(state.Screen), colorMuted
			if state.Library.Refreshing {
				header, tint = "UPDATING...", colorAccent
			}
			d.renderStatusHeader(content, header, tint, margin, 22)
		} else {
			d.drawText(content, d.titleFace, screenTitle(state.Screen), margin, 22, colorText)
			if state.Library.Refreshing {
				const label = "Updating..."
				d.drawText(content, d.smallFace, label, contentRight-measure(d.smallFace, label), 22, colorAccent)
			}
			d.fillRect(content, image.Rect(margin, headerRuleY, contentRight, headerRuleY+1), colorPanel)
		}
	}

	switch state.Screen {
	case app.ScreenHome:
		d.renderHome(content, state, layout)
	case app.ScreenTracks:
		d.renderTracks(content, state, layout)
	case app.ScreenNowPlaying:
		d.renderNowPlaying(content, state, layout)
	case app.ScreenSettings:
		d.renderSettings(content, state, layout)
	}

	errorMessage := state.Error
	if errorMessage == "" {
		errorMessage = state.Player.OutputError
	}
	if errorMessage != "" {
		d.renderError(content, errorMessage, layout)
	}
	d.renderGlobalControls(content, state, layout)
	contentX := (logicalSize.X - ScreenWidth) / 2
	contentRect := scaleRect(image.Rect(contentX, 0, contentX+ScreenWidth, logicalSize.Y), scaleX, scaleY)
	draw.Draw(img, contentRect, content, image.Point{}, draw.Src)
	return img
}

func (d *Display) renderHome(img *image.RGBA, state app.AppState, layout screenLayout) {
	labels := []string{"Tracks", "Now Playing", "Settings", "Continue listening"}
	for _, region := range layout.homeRows {
		i, row := region.Index, region.Bounds
		d.drawTransparentRow(img, row,
			i == clamp(state.Navigation.HomeIndex, 0, len(layout.homeRows)-1),
			i < len(layout.homeRows)-1)
		if i == app.HomeContinueListening {
			d.drawText(img, d.bodyFace, labels[i], row.Min.X+12, row.Min.Y+15, colorText)
			position := displayClock(state.Player.Position)
			titleWidth := row.Dx() - 24 - measure(d.smallFace, position) - 8
			d.drawText(img, d.smallFace, d.truncate(state.Player.Track.Title, titleWidth, d.smallFace), row.Min.X+12, row.Min.Y+28, colorMuted)
			d.drawText(img, d.smallFace, position, row.Max.X-12-measure(d.smallFace, position), row.Min.Y+28, colorMuted)
		} else {
			d.drawText(img, d.bodyFace, labels[i], row.Min.X+12, row.Min.Y+23, colorText)
		}
	}
	count := len(state.Library.Tracks)
	label := "tracks"
	if count == 1 {
		label = "track"
	}
	d.drawText(img, d.smallFace, fmt.Sprintf("%d %s in library", count, label), margin, layout.contentBottom-10, colorMuted)
}

func (d *Display) renderTracks(img *image.RGBA, state app.AppState, layout screenLayout) {
	tracks := state.Library.Tracks
	if len(tracks) == 0 {
		d.drawText(img, d.bodyFace, "No tracks in library", margin, 74, colorText)
		d.drawWrapped(img, "Add music, then update the library.", d.smallFace,
			margin, 97, contentRight-margin, 2, colorMuted, 14)
	} else {
		selected := clamp(state.Navigation.TrackIndex, 0, len(tracks)-1)
		for _, region := range layout.trackRows {
			i := region.Index
			row, track := region.Bounds, tracks[i]
			d.drawTransparentRow(img, row, i == selected, i < len(tracks)-1)
			cover := state.Library.Artwork[track.ID]
			if cover == nil && state.Player.HasTrack && state.Player.Track.ID == track.ID {
				cover = state.Artwork
			}
			artSize := min(32, row.Dy()-4)
			artBounds := image.Rect(row.Min.X+5, row.Min.Y+(row.Dy()-artSize)/2,
				row.Min.X+5+artSize, row.Min.Y+(row.Dy()+artSize)/2)
			d.drawTrackArtwork(img, artBounds, cover)

			title := track.Title
			if title == "" {
				title = "Unknown title"
			}
			artist := track.Artist
			if artist == "" {
				artist = "Unknown artist"
			}
			duration := trackDuration(track.Duration)
			durationWidth := measure(d.smallFace, duration)
			durationX := row.Max.X - 7 - durationWidth
			textX := artBounds.Max.X + 8
			textWidth := max(0, durationX-textX-8)
			d.drawText(img, d.bodyFace, d.fitText(title, textWidth, d.bodyFace),
				textX, row.Min.Y+14, colorText)
			d.drawText(img, d.smallFace, d.fitText(artist, textWidth, d.smallFace),
				textX, row.Min.Y+28, colorMuted)
			d.drawText(img, d.smallFace, duration, durationX, row.Min.Y+21, colorMuted)
		}
	}

	d.renderMiniPlayer(img, state, layout)
}

func (d *Display) renderNowPlaying(img *image.RGBA, state app.AppState, layout screenLayout) {
	d.renderModernPlaying(img, state, layout, activeTheme(state))
}

func (d *Display) renderSettings(img *image.RGBA, state app.AppState, layout screenLayout) {
	selected := clamp(state.Navigation.SettingsIndex, 0, len(layout.settingsRows)-1)
	shuffle := "Off"
	if state.Settings.Shuffle {
		shuffle = "On"
	}
	labels := []string{
		"Update Library",
		"Equalizer: " + state.Settings.Equalizer.String(),
		fmt.Sprintf("Volume: %d%%", state.Settings.Volume),
		"Repeat: " + state.Settings.Repeat.String(),
		"Shuffle: " + shuffle,
	}
	if state.ThemesEnabled {
		name := "Default"
		if t := state.SelectedTheme(); t != nil {
			name = t.Name
		}
		labels = append(labels, "Themes: "+name)
	}
	if state.Library.Refreshing {
		labels[app.SettingsUpdateLibrary] = "Updating Library..."
	}
	for i, region := range layout.settingsRows {
		d.drawTransparentRow(img, region.Bounds, i == selected, i < len(layout.settingsRows)-1)
		d.drawText(img, d.bodyFace, d.truncate(labels[i], region.Bounds.Dx()-22, d.bodyFace), region.Bounds.Min.X+11, region.Bounds.Min.Y+min(20, region.Bounds.Dy()-5), colorText)
	}
	hints := []string{
		"Scan music folder for changes",
		"Cycle sound preset",
		"Enter: +10; use +/- to adjust",
		"Cycle Off / All / One",
		"Toggle shuffled playback",
	}
	if state.ThemesEnabled {
		hints = append(hints, "Cycle installed JSON themes")
	}
	if state.Library.Refreshing {
		hints[app.SettingsUpdateLibrary] = "Scan in progress"
	}
	d.drawText(img, d.smallFace, hints[selected], margin, layout.contentBottom-2, colorMuted)
}

func (d *Display) renderError(img *image.RGBA, message string, layout screenLayout) {
	box := image.Rect(margin, layout.errorTop, contentRight, layout.errorBottom)
	d.fillRect(img, box, colorErrorPanel)
	d.drawText(img, d.smallFace, "ERROR", box.Min.X+8, box.Min.Y+9, colorError)
	d.drawWrapped(img, message, d.smallFace, box.Min.X+8, box.Min.Y+18,
		box.Dx()-16, 2, colorText, 10)
}

func (d *Display) renderGlobalControls(img *image.RGBA, state app.AppState, layout screenLayout) {
	if state.Screen == app.ScreenTracks {
		return
	}
	if layout.modern {
		d.renderModernControls(img, state, layout)
		return
	}
	for _, button := range []struct {
		bounds image.Rectangle
		label  string
	}{
		{layout.back, "BACK"},
		{layout.previous, "PREV"},
		{layout.playPause, playbackButtonLabel(state.Player.Status)},
		{layout.next, "NEXT"},
	} {
		d.drawButton(img, button.bounds, button.label, colorText)
	}

	d.drawButton(img, layout.volumeDown, "-", colorText)
	d.drawButton(img, layout.volumeUp, "+", colorText)
	volume := clamp(state.Settings.Volume, 0, 100)
	d.drawText(img, d.smallFace, "VOLUME", 58, layout.volumeText, colorMuted)
	volumeBar := layout.volumeBar
	d.fillRect(img, volumeBar, colorProgress)
	if filled := volumeBar.Dx() * volume / 100; filled > 0 {
		d.fillRect(img, image.Rect(volumeBar.Min.X, volumeBar.Min.Y,
			volumeBar.Min.X+filled, volumeBar.Max.Y), colorAccent)
	}
	d.drawText(img, d.smallFace, fmt.Sprintf("%d%%", volume), 162, layout.volumeValue, colorText)
}

func (d *Display) renderMiniPlayer(img *image.RGBA, state app.AppState, layout screenLayout) {
	d.roundedRect(img, layout.miniPlayer, 9, colorPanel)
	track := state.Player.Track
	if !state.Player.HasTrack {
		d.drawText(img, d.smallFace, "Nothing playing", layout.miniPlayer.Min.X+13,
			layout.miniPlayer.Min.Y+layout.miniPlayer.Dy()/2+4, colorMuted)
		return
	}
	cover := state.Artwork
	if cover == nil {
		cover = state.Library.Artwork[track.ID]
	}
	d.drawTrackArtwork(img, layout.miniArtwork, cover)
	title := track.Title
	if title == "" {
		title = "Unknown title"
	}
	artist := track.Artist
	if artist == "" {
		artist = "Unknown artist"
	}
	metadataWidth := layout.miniOpen.Max.X - layout.miniArtwork.Max.X - 9
	d.drawText(img, d.smallFace, d.fitText(title, metadataWidth, d.smallFace),
		layout.miniArtwork.Max.X+7, layout.miniPlayer.Min.Y+19, colorText)
	d.drawText(img, d.smallFace, d.fitText(artist, metadataWidth, d.smallFace),
		layout.miniArtwork.Max.X+7, layout.miniPlayer.Min.Y+34, colorMuted)

	d.drawSkipIcon(img, layout.miniPrevious, false)
	if state.Player.Status == app.StatusPlaying {
		d.drawPauseIcon(img, layout.miniPlayPause)
	} else {
		d.drawPlayIcon(img, layout.miniPlayPause)
	}
	d.drawSkipIcon(img, layout.miniNext, true)
}

func (d *Display) drawTrackArtwork(img *image.RGBA, rect image.Rectangle, artwork image.Image) {
	if rect.Empty() {
		return
	}
	if artwork != nil && !artwork.Bounds().Empty() {
		source := artwork.Bounds()
		side := min(source.Dx(), source.Dy())
		source = image.Rect(source.Min.X+(source.Dx()-side)/2, source.Min.Y+(source.Dy()-side)/2,
			source.Min.X+(source.Dx()+side)/2, source.Min.Y+(source.Dy()+side)/2)
		xdraw.BiLinear.Scale(img, scaleRect(rect, d.scaleX, d.scaleY), artwork, source, draw.Src, nil)
		d.roundCoverCorners(img, rect, 4)
		return
	}
	d.roundedRect(img, rect, 4, colorSelected)
	centerX, centerY := rect.Min.X+rect.Dx()/2, rect.Min.Y+rect.Dy()/2
	d.fillRect(img, image.Rect(centerX-7, centerY-1, centerX-4, centerY+7), colorAccent)
	d.fillRect(img, image.Rect(centerX-2, centerY-5, centerX+1, centerY+7), colorText)
	d.fillRect(img, image.Rect(centerX+3, centerY-3, centerX+6, centerY+7), colorMuted)
}

func trackDuration(duration time.Duration) string {
	if duration <= 0 {
		return "--:--"
	}
	seconds := max(0, int64(duration/time.Second))
	if seconds >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
	}
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}

func playbackButtonLabel(status app.PlaybackStatus) string {
	if status == app.StatusPlaying {
		return "PAUSE"
	}
	return "PLAY"
}

func (d *Display) drawClickableRow(img *image.RGBA, row image.Rectangle, selected bool) {
	d.fillRect(img, row, colorPanel)
	if selected {
		d.drawSelection(img, row)
	}
}

func (d *Display) drawTransparentRow(img *image.RGBA, row image.Rectangle, selected, hasNext bool) {
	if selected {
		d.fillRect(img, image.Rect(row.Min.X, row.Min.Y, row.Min.X+3, row.Max.Y), colorAccent)
	}
	if hasNext {
		d.fillRect(img, image.Rect(row.Min.X+5, row.Max.Y, row.Max.X-5, row.Max.Y+1), colorPanel)
	}
}

func (d *Display) drawButton(img *image.RGBA, bounds image.Rectangle, label string, c color.Color) {
	d.fillRect(img, bounds, colorPanel)
	width := measure(d.smallFace, label)
	d.drawText(img, d.smallFace, label,
		bounds.Min.X+(bounds.Dx()-width)/2, bounds.Min.Y+(bounds.Dy()+d.smallFace.Metrics().Ascent.Ceil()-d.smallFace.Metrics().Descent.Ceil())/2, c)
}

func (d *Display) drawSelection(img *image.RGBA, row image.Rectangle) {
	d.fillRect(img, row, colorSelected)
	d.fillRect(img, image.Rect(row.Min.X, row.Min.Y, row.Min.X+3, row.Max.Y), colorAccent)
}

func (d *Display) drawText(img *image.RGBA, face font.Face, text string, x, baseline int, c color.Color) {
	drawFace := face
	if d.scaledFaces != nil {
		switch face {
		case d.titleFace:
			drawFace = d.scaledFaces.title
		case d.bodyFace:
			drawFace = d.scaledFaces.body
		case d.smallFace:
			drawFace = d.scaledFaces.small
		}
	}
	drawer := font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(d.themeColor(c)),
		Face: drawFace,
		Dot: fixed.Point26_6{
			X: fixed.Int26_6(math.Round(float64(x) * d.scaleX * 64)),
			Y: fixed.Int26_6(math.Round(float64(baseline) * d.scaleY * 64)),
		},
	}
	drawer.DrawString(text)
}

func (d *Display) fillRect(img *image.RGBA, rect image.Rectangle, c color.Color) {
	if d.scaleX != 0 && d.scaleY != 0 {
		rect = scaleRect(rect, d.scaleX, d.scaleY)
	}
	draw.Draw(img, rect, &image.Uniform{C: d.themeColor(c)}, image.Point{}, draw.Src)
}

func scaleRect(rect image.Rectangle, scaleX, scaleY float64) image.Rectangle {
	// Select pixels whose centers fall inside the scaled rectangle. Hit
	// testing uses the same pixel centers, including at fractional scales.
	return image.Rect(
		int(math.Ceil(float64(rect.Min.X)*scaleX-0.5)),
		int(math.Ceil(float64(rect.Min.Y)*scaleY-0.5)),
		int(math.Ceil(float64(rect.Max.X)*scaleX-0.5)),
		int(math.Ceil(float64(rect.Max.Y)*scaleY-0.5)),
	)
}

func (d *Display) drawWrapped(
	img *image.RGBA,
	text string,
	face font.Face,
	x, baseline, maxWidth, maxLines int,
	c color.Color,
	lineHeight int,
) int {
	lines := wrapText(text, face, maxWidth)
	if len(lines) > maxLines {
		lines = lines[:maxLines]
		lines[maxLines-1] = d.ellipsize(lines[maxLines-1], maxWidth, face)
	}
	for i, line := range lines {
		d.drawText(img, face, line, x, baseline+i*lineHeight, c)
	}
	return len(lines)
}

func (d *Display) ellipsize(text string, maxWidth int, face font.Face) string {
	if maxWidth <= 0 {
		return ""
	}
	const ellipsis = "..."
	if measure(face, ellipsis) > maxWidth {
		var fit strings.Builder
		for _, r := range text {
			candidate := fit.String() + string(r)
			if measure(face, candidate) > maxWidth {
				break
			}
			fit.WriteRune(r)
		}
		return fit.String()
	}
	runes := []rune(text)
	for len(runes) > 0 && measure(face, string(runes)+ellipsis) > maxWidth {
		runes = runes[:len(runes)-1]
	}
	return string(runes) + ellipsis
}

func (d *Display) truncate(text string, maxWidth int, face font.Face) string {
	if measure(face, text) <= maxWidth {
		return text
	}
	return d.ellipsize(text, maxWidth, face)
}

func (d *Display) fitText(text string, maxWidth int, face font.Face) string {
	if maxWidth <= 0 {
		return ""
	}
	var fit strings.Builder
	for _, r := range text {
		candidate := fit.String() + string(r)
		if measure(face, candidate) > maxWidth {
			break
		}
		fit.WriteRune(r)
	}
	return fit.String()
}

func wrapText(text string, face font.Face, maxWidth int) []string {
	if maxWidth <= 0 {
		return []string{""}
	}
	words := strings.Fields(text)
	if len(words) == 0 {
		return []string{""}
	}

	var lines []string
	line := ""
	for _, word := range words {
		if measure(face, word) > maxWidth {
			if line != "" {
				lines = append(lines, line)
				line = ""
			}
			chunks := splitWord(word, face, maxWidth)
			lines = append(lines, chunks[:len(chunks)-1]...)
			word = chunks[len(chunks)-1]
		}
		candidate := word
		if line != "" {
			candidate = line + " " + word
		}
		if measure(face, candidate) > maxWidth && line != "" {
			lines = append(lines, line)
			line = word
		} else {
			line = candidate
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

func splitWord(word string, face font.Face, maxWidth int) []string {
	var chunks []string
	var chunk strings.Builder
	for _, r := range word {
		candidate := chunk.String() + string(r)
		if chunk.Len() > 0 && measure(face, candidate) > maxWidth {
			chunks = append(chunks, chunk.String())
			chunk.Reset()
		}
		chunk.WriteRune(r)
	}
	if chunk.Len() > 0 {
		chunks = append(chunks, chunk.String())
	}
	return chunks
}

func measure(face font.Face, text string) int {
	return font.MeasureString(face, text).Ceil()
}

func screenTitle(screen app.Screen) string {
	switch screen {
	case app.ScreenTracks:
		return "Tracks"
	case app.ScreenNowPlaying:
		return "Now Playing"
	case app.ScreenSettings:
		return "Settings"
	default:
		return "Music"
	}
}

func playbackStatus(status app.PlaybackStatus) (string, color.Color) {
	switch status {
	case app.StatusStarting:
		return "STARTING", colorAccent
	case app.StatusPlaying:
		return "PLAYING", colorAccent
	case app.StatusPaused:
		return "PAUSED", colorPaused
	default:
		return "STOPPED", colorMuted
	}
}

func displayClock(value time.Duration) string {
	seconds := int(value / time.Second)
	if seconds < 0 {
		seconds = 0
	}
	return fmt.Sprintf("%02d:%02d", seconds/60, seconds%60)
}

func clamp(value, low, high int) int {
	return max(low, min(value, high))
}

func (d *Display) roundedRect(img *image.RGBA, rect image.Rectangle, radius int, c color.Color) {
	if d.scaleX != 0 && d.scaleY != 0 {
		rect = scaleRect(rect, d.scaleX, d.scaleY)
		radius = int(math.Round(float64(radius) * math.Sqrt(d.scaleX*d.scaleY)))
	}
	radius = min(radius, rect.Dx()/2, rect.Dy()/2)
	for y := 0; y < rect.Dy(); y++ {
		edge := max(radius-y-1, y-(rect.Dy()-radius), 0)
		inset := radius - int(math.Sqrt(float64(radius*radius-edge*edge)))
		row := image.Rect(rect.Min.X+inset, rect.Min.Y+y, rect.Max.X-inset, rect.Min.Y+y+1)
		draw.Draw(img, row, image.NewUniform(d.themeColor(c)), image.Point{}, draw.Src)
	}
}
