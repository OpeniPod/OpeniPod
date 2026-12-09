package ui

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/theme"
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

type searchKeyRegion struct {
	Bounds image.Rectangle
	Label  string
	Event  app.Event
}

// screenLayout owns the geometry shared by rendering and pointer hit testing.
// Keeping the row rectangles here prevents a visual row and its hit region from
// drifting apart as screens are reflowed.
type screenLayout struct {
	homeRows            []itemRegion
	settingsRows        []itemRegion
	trackRows           []itemRegion
	trackPrevious       image.Rectangle
	trackNext           image.Rectangle
	trackPageRows       int
	canPageUp           bool
	canPageDown         bool
	trackSearch         image.Rectangle
	searchQuery         image.Rectangle
	searchClear         image.Rectangle
	searchDone          image.Rectangle
	searchBack          image.Rectangle
	searchRows          []itemRegion
	searchKeys          []searchKeyRegion
	searchKeyboardTop   int
	searchResultsStartY int
	searchPrevious      image.Rectangle
	searchNext          image.Rectangle
	searchPageRows      int
	searchCanPageUp     bool
	searchCanPageDown   bool
	settingsPageRows    int
	settingsCanPageUp   bool
	settingsCanPageDown bool
	settingsPrevious    image.Rectangle
	settingsNext        image.Rectangle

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
	trackMaxRows   = 4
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
	trackPageRows := max(1, 1+(contentBottom-25-trackFirstY-rowHeight)/rowStep)
	trackPageRows = min(trackPageRows, 12)
	settingsCount := state.SettingsItemCount()
	settingsTop := 64
	settingsAvailable := max(1, contentBottom-13-settingsTop)
	settingsPageRows := min(max(1, settingsAvailable/33), max(1, settingsCount))

	layout := screenLayout{
		trackPageRows:    trackPageRows,
		settingsPageRows: settingsPageRows,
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
	selectedSettings := clamp(state.Navigation.SettingsIndex, 0, max(0, settingsCount-1))
	settingsStart := selectedSettings / settingsPageRows * settingsPageRows
	settingsEnd := min(settingsStart+settingsPageRows, settingsCount)
	settingsRows := settingsEnd - settingsStart
	settingsHeight := min(29, (settingsAvailable-4*max(0, settingsRows-1))/max(1, settingsRows))
	for i := settingsStart; i < settingsEnd; i++ {
		y := settingsTop + (i-settingsStart)*(settingsHeight+4)
		layout.settingsRows = append(layout.settingsRows, itemRegion{
			Bounds: image.Rect(margin, y, contentRight, y+settingsHeight), Index: i,
		})
	}
	layout.settingsPrevious = image.Rect(margin, 35, 82, 61)
	layout.settingsNext = image.Rect(158, 35, contentRight, 61)
	layout.settingsCanPageUp = settingsStart > 0
	layout.settingsCanPageDown = settingsEnd < settingsCount

	if modernNowPlaying(state) {
		applyModernLayout(&layout, state, height, activeTheme(state))
	}
	layout.trackSearch = image.Rect(166, 3, contentRight, 26)
	searchPagerY := contentBottom - 25
	searchStartY := 91
	searchRowHeight := 32
	searchRowStep := 35
	layout.searchQuery = image.Rect(margin, 35, 145, 65)
	layout.searchClear = image.Rect(148, 35, 186, 65)
	layout.searchDone = image.Rect(189, 35, contentRight, 65)
	layout.searchResultsStartY = searchStartY
	layout.searchBack = image.Rect(166, 3, contentRight, 26)
	layout.searchPrevious = image.Rect(margin, searchPagerY, 82, contentBottom)
	layout.searchNext = image.Rect(158, searchPagerY, contentRight, contentBottom)
	layout.searchPageRows = max(1, (searchPagerY-searchStartY+2)/(searchRowStep))
	layout.searchPageRows = min(layout.searchPageRows, 12)
	if state.Screen == app.ScreenSearch && state.Search.Editing {
		const keyHeight, keyGap, commandHeight = 27, 2, 30
		keyboardHeight := 6*keyHeight + 5*keyGap + 5 + commandHeight
		layout.searchKeyboardTop = height - 4 - keyboardHeight
		layout.searchResultsStartY = searchStartY + 11
		visibleRows := max(0, (layout.searchKeyboardTop-layout.searchResultsStartY-3)/searchRowStep)
		layout.searchPageRows = visibleRows
	}
	if state.Screen == app.ScreenSearch && len(state.Search.Results) > 0 && layout.searchPageRows > 0 {
		selected := clamp(state.Search.Index, 0, len(state.Search.Results)-1)
		pageSize := max(1, layout.searchPageRows)
		start := selected / pageSize * pageSize
		end := min(start+layout.searchPageRows, len(state.Search.Results))
		for i := start; i < end; i++ {
			row := i - start
			layout.searchRows = append(layout.searchRows, itemRegion{
				Bounds: image.Rect(margin, layout.searchResultsStartY+row*searchRowStep,
					contentRight, layout.searchResultsStartY+row*searchRowStep+searchRowHeight),
				Index: i,
			})
		}
		layout.searchCanPageUp = start > 0
		layout.searchCanPageDown = end < len(state.Search.Results)
	}
	if state.Screen == app.ScreenSearch && state.Search.Editing {
		layout.searchKeys = searchKeyboardLayout(state.Search.Keyboard, layout.searchKeyboardTop)
	}
	tracks := state.Library.Tracks
	if len(tracks) == 0 {
		return layout
	}
	selected := clamp(state.Navigation.TrackIndex, 0, len(tracks)-1)
	start := selected / layout.trackPageRows * layout.trackPageRows
	end := min(start+layout.trackPageRows, len(tracks))
	for i := start; i < end; i++ {
		row := i - start
		layout.trackRows = append(layout.trackRows, itemRegion{
			Bounds: image.Rect(rowMargin, trackFirstY+row*rowStep,
				ScreenWidth-rowMargin, trackFirstY+row*rowStep+rowHeight),
			Index: i,
		})
	}
	layout.trackPrevious = image.Rect(margin, contentBottom-25, 82, contentBottom)
	layout.trackNext = image.Rect(158, contentBottom-25, contentRight, contentBottom)
	layout.canPageUp = start > 0
	layout.canPageDown = end < len(tracks)
	return layout
}

// Controls returns the actionable regions visible for state. Regions that are
// not useful at the current boundary (such as paging beyond the library) are
// intentionally omitted.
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
		controls = append(controls, Control{Bounds: layout.trackSearch.Add(image.Pt(contentOffset, 0)), Event: app.SearchOpened{}})
		if layout.canPageUp {
			controls = append(controls, Control{Bounds: layout.trackPrevious.Add(image.Pt(contentOffset, 0)),
				Event: app.Scroll{Delta: -layout.trackPageRows}})
		}
		if layout.canPageDown {
			controls = append(controls, Control{Bounds: layout.trackNext.Add(image.Pt(contentOffset, 0)),
				Event: app.Scroll{Delta: layout.trackPageRows}})
		}
	case app.ScreenSearch:
		controls = append(controls,
			Control{Bounds: layout.searchQuery.Add(image.Pt(contentOffset, 0)), Event: app.SearchFocused{}},
		)
		if state.Search.Editing {
			controls = append(controls, Control{Bounds: layout.searchDone.Add(image.Pt(contentOffset, 0)), Event: app.SearchEditingFinished{}})
		}
		if state.Search.Editing {
			controls = append(controls, Control{Bounds: layout.searchBack.Add(image.Pt(contentOffset, 0)), Event: app.BackPressed{}})
			for _, key := range layout.searchKeys {
				controls = append(controls, Control{Bounds: key.Bounds.Add(image.Pt(contentOffset, 0)), Event: key.Event})
			}
		}
		if state.Search.Query != "" {
			controls = append(controls, Control{Bounds: layout.searchClear.Add(image.Pt(contentOffset, 0)), Event: app.SearchCleared{}})
		}
		appendItems(layout.searchRows, app.ScreenSearch)
		for i := range controls {
			if activated, ok := controls[i].Event.(app.ItemActivated); ok && activated.Screen == app.ScreenSearch {
				if activated.Index >= 0 && activated.Index < len(state.Search.Results) {
					activated.TrackID = state.Search.Results[activated.Index].ID
					controls[i].Event = activated
				}
			}
		}
		if !state.Search.Editing && layout.searchCanPageUp {
			controls = append(controls, Control{Bounds: layout.searchPrevious.Add(image.Pt(contentOffset, 0)), Event: app.Scroll{Delta: -layout.searchPageRows}})
		}
		if !state.Search.Editing && layout.searchCanPageDown {
			controls = append(controls, Control{Bounds: layout.searchNext.Add(image.Pt(contentOffset, 0)), Event: app.Scroll{Delta: layout.searchPageRows}})
		}
	case app.ScreenSettings:
		appendItems(layout.settingsRows, app.ScreenSettings)
		if layout.settingsCanPageUp {
			controls = append(controls, Control{Bounds: layout.settingsPrevious.Add(image.Pt(contentOffset, 0)),
				Event: app.Scroll{Delta: -layout.settingsPageRows}})
		}
		if layout.settingsCanPageDown {
			controls = append(controls, Control{Bounds: layout.settingsNext.Add(image.Pt(contentOffset, 0)),
				Event: app.Scroll{Delta: layout.settingsPageRows}})
		}
	}

	if seekControlsAvailable(state) && state.Player.Track.Duration > 0 && !layout.progressHit.Empty() {
		// The desktop adapter maps pointer position to Fraction on release.
		controls = append(controls, Control{
			Bounds: layout.progressHit.Add(image.Pt(contentOffset, 0)),
			Event:  app.SeekTo{TrackID: state.Player.Track.ID},
		})
	}

	if state.Screen != app.ScreenSearch || !state.Search.Editing {
		controls = append(controls,
			Control{Bounds: layout.back.Add(image.Pt(contentOffset, 0)), Event: app.BackPressed{}},
			Control{Bounds: layout.previous.Add(image.Pt(contentOffset, 0)), Event: app.PreviousPressed{}},
			Control{Bounds: layout.playPause.Add(image.Pt(contentOffset, 0)), Event: app.PlayPausePressed{}},
			Control{Bounds: layout.next.Add(image.Pt(contentOffset, 0)), Event: app.NextPressed{}},
			Control{Bounds: layout.volumeDown.Add(image.Pt(contentOffset, 0)), Event: app.VolumeChanged{Delta: -10}},
			Control{Bounds: layout.volumeUp.Add(image.Pt(contentOffset, 0)), Event: app.VolumeChanged{Delta: 10}},
		)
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

	faces, err := newDisplayFaces(parsed, 1, [3]int{19, 13, 10})
	if err != nil {
		return nil, err
	}
	return &Display{
		titleFace: faces.title, bodyFace: faces.body, smallFace: faces.small,
		parsedFont: parsed,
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

	img := image.NewRGBA(image.Rectangle{Max: pixelSize})
	draw.Draw(img, img.Bounds(), image.NewUniform(d.themeColor(colorBackground)), image.Point{}, draw.Src)
	contentBounds := scaleRect(image.Rect(0, 0, ScreenWidth, logicalSize.Y), scaleX, scaleY)
	content := image.NewRGBA(image.Rectangle{Max: contentBounds.Size()})
	draw.Draw(content, content.Bounds(), image.NewUniform(d.themeColor(colorBackground)), image.Point{}, draw.Src)
	layout := layoutForSize(state, logicalSize.Y)

	if !layout.modern {
		if state.Screen == app.ScreenTracks {
			d.drawText(content, d.titleFace, screenTitle(state.Screen), margin, 22, colorText)
			d.drawButton(content, layout.trackSearch, "SEARCH", colorText)
			if state.Library.Refreshing {
				const label = "Updating..."
				d.drawText(content, d.smallFace, label, 91, 21, colorAccent)
			}
		} else {
			d.drawText(content, d.titleFace, screenTitle(state.Screen), margin, 22, colorText)
			if state.Screen == app.ScreenSearch && state.Search.Editing {
				d.drawButton(content, layout.searchBack, "BACK", colorText)
			}
		}
		if state.Library.Refreshing && state.Screen != app.ScreenTracks {
			const label = "Updating..."
			x := contentRight - measure(d.smallFace, label)
			if state.Screen == app.ScreenSearch && state.Search.Editing {
				x = 91
			}
			d.drawText(content, d.smallFace, label, x, 22, colorAccent)
		}
		d.fillRect(content, image.Rect(margin, headerRuleY, contentRight, headerRuleY+1), colorPanel)
	}

	switch state.Screen {
	case app.ScreenHome:
		d.renderHome(content, state, layout)
	case app.ScreenTracks:
		d.renderTracks(content, state, layout)
	case app.ScreenSearch:
		d.renderSearch(content, state, layout)
	case app.ScreenNowPlaying:
		d.renderNowPlaying(content, state, layout)
	case app.ScreenSettings:
		d.renderSettings(content, state, layout)
	}

	errorMessage := state.Error
	if errorMessage == "" {
		errorMessage = state.Player.OutputError
	}
	if errorMessage != "" && state.Screen == app.ScreenSearch && state.Search.Editing {
		d.drawText(content, d.smallFace, d.truncate("ERROR: "+errorMessage, contentRight-margin, d.smallFace), margin, 79, colorError)
	} else if errorMessage != "" {
		d.renderError(content, errorMessage, layout)
	}
	if state.Screen != app.ScreenSearch || !state.Search.Editing {
		d.renderGlobalControls(content, state, layout)
	}
	contentX := (logicalSize.X - ScreenWidth) / 2
	contentRect := scaleRect(image.Rect(contentX, 0, contentX+ScreenWidth, logicalSize.Y), scaleX, scaleY)
	draw.Draw(img, contentRect, content, image.Point{}, draw.Src)
	return img
}

func (d *Display) renderHome(img *image.RGBA, state app.AppState, layout screenLayout) {
	labels := []string{"Tracks", "Now Playing", "Settings", "Continue listening"}
	for _, region := range layout.homeRows {
		i, row := region.Index, region.Bounds
		d.drawClickableRow(img, row, i == clamp(state.Navigation.HomeIndex, 0, len(layout.homeRows)-1))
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
		return
	}

	selected := clamp(state.Navigation.TrackIndex, 0, len(tracks)-1)
	for _, region := range layout.trackRows {
		i := region.Index
		row := region.Bounds
		titleWidth := row.Dx() - 20
		d.drawClickableRow(img, row, i == selected)
		d.drawText(img, d.bodyFace,
			d.truncate(tracks[i].Title, titleWidth, d.bodyFace),
			row.Min.X+10, row.Min.Y+16, colorText)
		artist := tracks[i].Artist
		if artist == "" {
			artist = "Unknown artist"
		}
		d.drawText(img, d.smallFace,
			d.truncate(artist, titleWidth, d.smallFace),
			row.Min.X+10, row.Min.Y+29, colorMuted)
	}

	// The pager shares its rectangles with Controls. Disabled buttons remain
	// visible as feedback, but are omitted from Controls at the boundaries.
	if layout.canPageUp {
		d.drawButton(img, layout.trackPrevious, "UP", colorText)
	} else {
		d.drawButton(img, layout.trackPrevious, "UP", colorMuted)
	}
	if layout.canPageDown {
		d.drawButton(img, layout.trackNext, "DOWN", colorText)
	} else {
		d.drawButton(img, layout.trackNext, "DOWN", colorMuted)
	}
	d.drawText(img, d.smallFace, fmt.Sprintf("%d / %d", selected+1, len(tracks)),
		97, layout.contentBottom-9, colorMuted)
}

func (d *Display) renderSearch(img *image.RGBA, state app.AppState, layout screenLayout) {
	d.drawClickableRow(img, layout.searchQuery, state.Search.Editing)
	d.fillRect(img, image.Rect(layout.searchQuery.Min.X, layout.searchQuery.Max.Y-2,
		layout.searchQuery.Max.X, layout.searchQuery.Max.Y), colorAccent)
	if state.Search.Query == "" {
		d.drawText(img, d.smallFace, "Search music...", layout.searchQuery.Min.X+7, 54, colorMuted)
	} else {
		query := fittingSuffix(state.Search.Query, layout.searchQuery.Dx()-14, d.bodyFace)
		d.drawText(img, d.bodyFace, query, layout.searchQuery.Min.X+7, 55, colorText)
	}
	if state.Search.Query != "" {
		d.drawButton(img, layout.searchClear, "CLEAR", colorText)
	} else {
		d.drawButton(img, layout.searchClear, "CLEAR", colorMuted)
	}
	doneColor := colorMuted
	if state.Search.Editing {
		doneColor = colorText
	}
	d.drawButton(img, layout.searchDone, "DONE", doneColor)
	countY := 82
	if state.Search.Editing {
		countY = 96
	}

	if len(state.Library.Tracks) == 0 {
		label := "0 results"
		if state.Search.Editing {
			label = "0 results · No tracks in library"
		}
		d.drawText(img, d.smallFace, label, margin, countY, colorMuted)
		if !state.Search.Editing {
			d.drawText(img, d.bodyFace, "No tracks in library", margin, countY+35, colorText)
			d.drawWrapped(img, "Add music, then update the library.", d.smallFace,
				margin, countY+58, contentRight-margin, 2, colorMuted, 14)
		}
	} else if len(state.Search.Results) == 0 {
		label := "0 results"
		if state.Search.Editing {
			label = "0 results · No matches"
		}
		d.drawText(img, d.smallFace, label, margin, countY, colorMuted)
		if !state.Search.Editing {
			d.drawText(img, d.bodyFace, "No matches", margin, countY+35, colorText)
		}
	} else {
		selected := clamp(state.Search.Index, 0, len(state.Search.Results)-1)
		pageSize := max(1, layout.searchPageRows)
		start := selected / pageSize * pageSize
		end := min(start+layout.searchPageRows, len(state.Search.Results))
		d.drawText(img, d.smallFace, fmt.Sprintf("%d results", len(state.Search.Results)), margin, countY, colorMuted)
		for _, region := range layout.searchRows {
			i, row := region.Index, region.Bounds
			track := state.Search.Results[i]
			d.drawClickableRow(img, row, i == selected)
			d.drawText(img, d.bodyFace, d.truncate(track.Title, row.Dx()-20, d.bodyFace),
				row.Min.X+10, row.Min.Y+14, colorText)
			artist := track.Artist
			if artist == "" {
				artist = "Unknown artist"
			}
			d.drawText(img, d.smallFace, d.truncate(artist, row.Dx()-20, d.smallFace),
				row.Min.X+10, row.Min.Y+28, colorMuted)
		}
		drawDisabledButton := func(bounds image.Rectangle, label string, enabled bool) {
			c := colorMuted
			if enabled {
				c = colorText
			}
			d.drawButton(img, bounds, label, c)
		}
		if !state.Search.Editing {
			drawDisabledButton(layout.searchPrevious, "UP", layout.searchCanPageUp)
			drawDisabledButton(layout.searchNext, "DOWN", layout.searchCanPageDown)
			d.drawText(img, d.smallFace, fmt.Sprintf("%d–%d / %d", start+1, end, len(state.Search.Results)),
				94, layout.contentBottom-9, colorMuted)
		}
	}
	if state.Search.Editing {
		for _, key := range layout.searchKeys {
			d.drawButton(img, key.Bounds, key.Label, colorText)
		}
	}
}

func fittingSuffix(value string, maxWidth int, face font.Face) string {
	runes := []rune(value)
	start := len(runes)
	for start > 0 {
		candidate := string(runes[start-1:])
		if measure(face, candidate) > maxWidth {
			break
		}
		start--
	}
	if start == len(runes) && len(runes) > 0 {
		return string(runes[len(runes)-1:])
	}
	return string(runes[start:])
}

func (d *Display) renderNowPlaying(img *image.RGBA, state app.AppState, layout screenLayout) {
	d.renderModernPlaying(img, state, layout, activeTheme(state))
}

func (d *Display) renderSettings(img *image.RGBA, state app.AppState, layout screenLayout) {
	selected := clamp(state.Navigation.SettingsIndex, 0, state.SettingsItemCount()-1)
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
		"Sleep timer: " + state.SleepTimer.Label(),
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
	for _, region := range layout.settingsRows {
		d.drawClickableRow(img, region.Bounds, region.Index == selected)
		d.drawText(img, d.bodyFace, d.truncate(labels[region.Index], region.Bounds.Dx()-22, d.bodyFace), region.Bounds.Min.X+11, region.Bounds.Min.Y+min(20, region.Bounds.Dy()-5), colorText)
	}
	if layout.settingsCanPageUp {
		d.drawButton(img, layout.settingsPrevious, "UP", colorText)
	} else {
		d.drawButton(img, layout.settingsPrevious, "UP", colorMuted)
	}
	if layout.settingsCanPageDown {
		d.drawButton(img, layout.settingsNext, "DOWN", colorText)
	} else {
		d.drawButton(img, layout.settingsNext, "DOWN", colorMuted)
	}
	hints := []string{
		"Scan music folder for changes",
		"Cycle sound preset",
		"Enter: +10; use +/- to adjust",
		"Cycle Off / All / One",
		"Toggle shuffled playback",
		"Cycle Off / 15 / 30 / 60 minutes",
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
	case app.ScreenSearch:
		return "Search"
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
