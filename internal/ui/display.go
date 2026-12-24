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
	"github.com/OpeniPod/OpeniPod/internal/music"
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
	contentBottom   = 219
	errorTop        = 220
	errorBottom     = 250
	footerRuleY     = 254
	transportTop    = 254
	transportBottom = 284
	volumeTop       = 288
	volumeBottom    = 318
)

const (
	vinylSpinTransitionDuration = 600 * time.Millisecond
	vinylTrackSlideDuration     = 800 * time.Millisecond
	vinylTargetAngularSpeed     = 2 * math.Pi * 45 / 60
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
	titleFace     font.Face
	bodyFace      font.Face
	smallFace     font.Face
	parsedFont    *opentype.Font
	scaledFaces   *displayFaces
	scaleX        float64
	scaleY        float64
	canvasSize    image.Point
	palette       *theme.Colors
	themeFonts    *displayFaces
	fontSizes     [3]int
	vinyl         *vinylArtwork
	cassette      *cassetteArtwork
	vinylMotion   *vinylRotation
	tonearm       *tonearmMotion
	titleMarquee  *titleMarquee
	artistMarquee *titleMarquee
	background    *displayBackground
	thumbnails    *trackThumbnails
	scrollbar     *trackScrollbarAnimation
	backHover     *backHoverAnimation
	transport     *transportFeedback
	scrollbarHeld bool
}

type vinylRotation struct {
	mu               sync.Mutex
	angle            float64
	updated          time.Time
	speed            float64
	targetSpeed      float64
	rampFrom         float64
	rampTo           float64
	rampStarted      time.Time
	ramping          bool
	track            music.Track
	outgoingTrack    music.Track
	trackInitialized bool
	outgoingTrackSet bool
	stoppingForTrack bool
	trackStoppedAt   time.Time
	initialized      bool
}

type vinylTrackTransition struct {
	outgoingTrack music.Track
	active        bool
	sliding       bool
	progress      float64
}

type tonearmMotion struct {
	mu          sync.Mutex
	initialized bool
	active      bool
	progress    float64
	from        float64
	to          float64
	started     time.Time
	tracking    bool

	positionInitialized bool
	trackID             music.TrackID
	position            time.Duration
	positionAt          time.Time
	playing             bool
	seekSequence        uint64
	seekActive          bool
	seekFrom            float64
	seekTo              float64
	seekStarted         time.Time
}

// The decoded source pixels are read-only. Each display owns its layers,
// color choices and motion independently, including simultaneous previews.
type vinylSources struct {
	source        *image.NRGBA
	discRadius    float64
	platter       *image.NRGBA
	tonearm       *image.RGBA
	tonearmBounds image.Rectangle
	tonearmShadow *image.RGBA
}

type vinylArtwork struct {
	vinylSources
	mu             sync.Mutex
	needleLayer    vinylNeedleLayer
	discLayer      vinylDiscLayer
	platterLayer   vinylPlatterLayer
	tinted         *image.RGBA
	tint           color.RGBA
	previousTinted *image.RGBA
	previousTint   color.RGBA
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
	homeTitleY          int
	homeRows            []itemRegion
	homeArtwork         image.Rectangle
	homeDetails         image.Rectangle
	homePrevious        image.Rectangle
	homePlayPause       image.Rectangle
	homeNext            image.Rectangle
	homeProgress        image.Rectangle
	homeProgressHit     image.Rectangle
	homeScrollbar       image.Rectangle
	homeScrollbarVisual image.Rectangle
	homeThumb           image.Rectangle
	settingsRows        []itemRegion
	settingsVolumeDown  image.Rectangle
	settingsVolumeUp    image.Rectangle
	trackRows           []itemRegion
	trackSearch         image.Rectangle
	trackVisibleRows    int
	trackScrollbar      image.Rectangle
	trackThumb          image.Rectangle
	favoriteRows        []itemRegion
	favoritePrevious    image.Rectangle
	favoriteNext        image.Rectangle
	favoritePageRows    int
	favoriteCanPageUp   bool
	favoriteCanPageDown bool
	queueEntries        []app.QueueEntry
	queueRows           []itemRegion
	queuePrevious       image.Rectangle
	queueNext           image.Rectangle
	queuePageRows       int
	queueCanPageUp      bool
	queueCanPageDown    bool
	browseRows          []itemRegion
	browsePrevious      image.Rectangle
	browseNext          image.Rectangle
	browsePageRows      int
	browseCanPageUp     bool
	browseCanPageDown   bool
	miniPlayer          image.Rectangle
	miniArtwork         image.Rectangle
	miniOpen            image.Rectangle
	miniPrevious        image.Rectangle
	miniPlayPause       image.Rectangle
	miniNext            image.Rectangle
	searchQuery         image.Rectangle
	searchClear         image.Rectangle
	searchDone          image.Rectangle
	searchRows          []itemRegion
	searchKeys          []searchKeyRegion
	searchKeyboardTop   int
	searchResultsStartY int
	searchPrevious      image.Rectangle
	searchNext          image.Rectangle
	searchPageRows      int
	searchCanPageUp     bool
	searchCanPageDown   bool

	repeatButton    image.Rectangle
	shuffleButton   image.Rectangle
	progress        image.Rectangle
	progressHit     image.Rectangle // expanded touch target around the thin modern rail
	modern          bool
	trackOptions    image.Rectangle
	statusFooter    image.Rectangle
	positionText    int
	durationText    int
	back            image.Rectangle
	previous        image.Rectangle
	playPause       image.Rectangle
	next            image.Rectangle
	contentBottom   int
	errorTop        int
	errorBottom     int
	footerRuleY     int
	transportTop    int
	transportBottom int
	themed          bool
	metadata        image.Rectangle
	titleText       image.Rectangle
	artistText      image.Rectangle
	artwork         image.Rectangle
	positioned      bool
}

const (
	backButtonSize = 40
	trackFirstY    = backButtonSize
	trackRowStep   = 35
	trackRowHeight = 33
	trackMaxRows   = 12
)

func layoutFor(state app.AppState) screenLayout {
	return layoutForSize(state, ScreenHeight)
}

func layoutForSize(state app.AppState, height int) screenLayout {
	return layoutForTheme(state, height, activeTheme(state))
}

func layoutForTheme(state app.AppState, height int, defaultTheme theme.Theme) screenLayout {
	height = max(ScreenHeight, height)
	contentBottom := height - 101
	errorTop := height - 100
	errorBottom := height - 70
	footerRule := height - 66
	transportBottom := height - 36
	rowHeight, rowStep, rowMargin := trackRowHeight, trackRowStep, margin
	rowHeight, rowStep, rowMargin = defaultTheme.TrackRowHeight, defaultTheme.TrackRowHeight+defaultTheme.TrackGap, defaultTheme.Margin
	trackListBottom := height - 58
	if state.Screen == app.ScreenTracks && state.Library.Refreshing {
		trackListBottom -= 16
	}
	trackVisibleRows := max(1, 1+(trackListBottom-trackFirstY-rowHeight)/rowStep)
	trackVisibleRows = min(trackVisibleRows, trackMaxRows)
	miniTop := height - 52
	settingsCount := state.SettingsItemCount()
	settingsTop := backButtonSize
	settingsAvailable := max(1, contentBottom-13-settingsTop)

	layout := screenLayout{
		trackVisibleRows: trackVisibleRows,
		miniPlayer:       image.Rect(10, miniTop, ScreenWidth-10, height-5),
		miniArtwork:      image.Rect(17, miniTop+7, 49, miniTop+39),
		miniOpen:         image.Rect(10, miniTop, 134, height-5),
		miniPrevious:     image.Rect(137, miniTop+4, 163, height-4),
		miniPlayPause:    image.Rect(167, miniTop+4, 193, height-4),
		miniNext:         image.Rect(197, miniTop+4, 223, height-4),
		progress:         image.Rect(margin, contentBottom-29, contentRight, contentBottom-21),
		positionText:     contentBottom - 4,
		durationText:     contentBottom - 4,
		previous:         image.Rect(63, footerRule, 110, transportBottom),
		playPause:        image.Rect(112, footerRule, 166, transportBottom),
		next:             image.Rect(168, footerRule, contentRight, transportBottom),
		contentBottom:    contentBottom,
		errorTop:         errorTop,
		errorBottom:      errorBottom,
		footerRuleY:      footerRule,
		transportTop:     footerRule,
		transportBottom:  transportBottom,
	}
	if state.Screen == app.ScreenTracks && state.Library.Refreshing {
		layout.statusFooter = image.Rect(margin, trackListBottom, contentRight, trackListBottom+16)
	}
	if state.Screen == app.ScreenHome {
		applyHomeLayout(&layout, state, height)
	}
	settingsHeight := min(29, (settingsAvailable-4*(settingsCount-1))/settingsCount)
	for i := 0; i < settingsCount; i++ {
		y := settingsTop + i*(settingsHeight+4)
		layout.settingsRows = append(layout.settingsRows, itemRegion{
			Bounds: image.Rect(margin, y, contentRight, y+settingsHeight), Index: i,
		})
	}
	for _, row := range layout.settingsRows {
		if row.Index != app.SettingsVolume {
			continue
		}
		volumeRow := row.Bounds
		layout.settingsVolumeDown = image.Rect(volumeRow.Max.X-65, volumeRow.Min.Y+1, volumeRow.Max.X-35, volumeRow.Max.Y-1)
		layout.settingsVolumeUp = image.Rect(volumeRow.Max.X-30, volumeRow.Min.Y+1, volumeRow.Max.X, volumeRow.Max.Y-1)
		break
	}

	if state.Screen == app.ScreenArtists || state.Screen == app.ScreenAlbums || state.Screen == app.ScreenAlbumTracks {
		layoutBrowseRows(&layout, state, height)
	}
	if state.Screen == app.ScreenFavorites {
		layoutFavoriteRows(&layout, state)
	}
	if state.Screen == app.ScreenQueue {
		layoutQueueRows(&layout, state)
	}
	if state.Screen != app.ScreenHome {
		layout.back = image.Rect(margin-8, 0, margin-8+backButtonSize, backButtonSize)
	}
	layout.trackSearch = image.Rect(151, 3, contentRight, 36)
	searchPagerY := contentBottom - 25
	searchStartY := 91
	searchRowHeight := 32
	searchRowStep := 35
	layout.searchQuery = image.Rect(margin, 43, 142, 71)
	layout.searchClear = image.Rect(145, 43, 185, 71)
	layout.searchDone = image.Rect(188, 43, contentRight, 71)
	layout.searchResultsStartY = searchStartY
	layout.searchPrevious = image.Rect(margin, searchPagerY, 82, contentBottom)
	layout.searchNext = image.Rect(158, searchPagerY, contentRight, contentBottom)
	layout.searchPageRows = max(1, (searchPagerY-searchStartY+2)/(searchRowStep))
	layout.searchPageRows = min(layout.searchPageRows, 12)
	if state.Screen == app.ScreenSearch && state.Search.Editing {
		const keyHeight, keyGap, commandHeight = 24, 1, 25
		keyboardHeight := 6*keyHeight + 5*keyGap + 5 + commandHeight
		layout.searchKeyboardTop = height - 4 - keyboardHeight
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
	if modernNowPlaying(state) {
		applyModernLayout(&layout, state, height, defaultTheme)
		applyPositions(&layout, state, height, defaultTheme.NowPlaying)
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
	rowRight := ScreenWidth - rowMargin
	if maxStart > 0 {
		layout.trackScrollbar = image.Rect(ScreenWidth-8, trackFirstY, ScreenWidth, trackListBottom)
		layout.trackThumb = TrackScrollbarThumb(layout.trackScrollbar, start, layout.trackVisibleRows, len(tracks))
	}
	end := min(start+layout.trackVisibleRows, len(tracks))
	for i := start; i < end; i++ {
		row := i - start
		layout.trackRows = append(layout.trackRows, itemRegion{
			Bounds: image.Rect(rowMargin, trackFirstY+row*rowStep,
				rowRight, trackFirstY+row*rowStep+rowHeight),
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
	if state.Screen == app.ScreenNowPlaying && state.TrackOptions != app.TrackOptionsClosed {
		return trackPopupControls(state, layout, size)
	}
	appendItems := func(rows []itemRegion, screen app.Screen) {
		for _, row := range rows {
			event := app.ItemActivated{Screen: screen, Index: row.Index}
			bounds := row.Bounds
			if screen == app.ScreenTracks {
				event.TrackID = state.Library.Tracks[row.Index].ID
				bounds = trackActivationBounds(row.Bounds)
			}
			if screen == app.ScreenSettings && row.Index == app.SettingsVolume {
				bounds.Max.X = layout.settingsVolumeDown.Min.X - 3
			}
			controls = append(controls, Control{
				Bounds: bounds.Add(image.Pt(contentOffset, 0)),
				Event:  event,
			})
		}
	}
	switch state.Screen {
	case app.ScreenHome:
		appendItems(layout.homeRows, app.ScreenHome)
		open := app.HomeHeroActivated{TrackID: state.Player.Track.ID}
		controls = append(controls,
			Control{Bounds: layout.homeArtwork.Add(image.Pt(contentOffset, 0)), Event: open},
			Control{Bounds: layout.homeDetails.Add(image.Pt(contentOffset, 0)), Event: open},
			Control{Bounds: layout.homePrevious.Add(image.Pt(contentOffset, 0)), Event: app.PreviousPressed{}},
			Control{Bounds: layout.homePlayPause.Add(image.Pt(contentOffset, 0)), Event: app.PlayPausePressed{}},
			Control{Bounds: layout.homeNext.Add(image.Pt(contentOffset, 0)), Event: app.NextPressed{}},
		)
		if !layout.homeScrollbar.Empty() {
			controls = append(controls, Control{
				Bounds: layout.homeScrollbar.Add(image.Pt(contentOffset, 0)),
				Event: app.HomeListScrolledTo{Offset: layout.homeRows[0].Index,
					VisibleRows: len(layout.homeRows), ItemCount: app.HomeSectionCount},
			})
		}
	case app.ScreenTracks:
		appendItems(layout.trackRows, app.ScreenTracks)
		for _, row := range layout.trackRows {
			track := state.Library.Tracks[row.Index]
			controls = append(controls, Control{
				Bounds: trackFavoriteBounds(row.Bounds).Add(image.Pt(contentOffset, 0)),
				Event:  app.TrackLikeChanged{TrackID: track.ID, Liked: !state.IsLiked(track.ID)},
			})
			controls = append(controls, Control{
				Bounds: trackQueueBounds(row.Bounds).Add(image.Pt(contentOffset, 0)),
				Event:  app.TrackQueued{TrackID: track.ID},
			})
		}
		controls = append(controls, Control{Bounds: layout.trackSearch.Add(image.Pt(contentOffset, 0)), Event: app.SearchOpened{}})
		if !layout.trackScrollbar.Empty() {
			controls = append(controls, Control{
				Bounds: layout.trackScrollbar.Add(image.Pt(contentOffset, 0)),
				Event:  app.TrackListScrolledTo{Offset: layout.trackRows[0].Index, VisibleRows: layout.trackVisibleRows, TrackCount: len(state.Library.Tracks)},
			})
		}
	case app.ScreenSearch:
		if state.Search.CatalogEnabled {
			var action app.Event = app.CatalogRequested{Query: state.Search.Query}
			if state.Search.Online {
				action = app.LocalRequested{}
			}
			if !state.Search.Busy() || state.Search.Online {
				controls = append(controls, Control{Bounds: layout.trackSearch.Add(image.Pt(contentOffset, 0)), Event: action})
			}
		}
		controls = append(controls,
			Control{Bounds: layout.searchQuery.Add(image.Pt(contentOffset, 0)), Event: app.SearchFocused{}},
		)
		if state.Search.Editing {
			controls = append(controls, Control{Bounds: layout.searchDone.Add(image.Pt(contentOffset, 0)), Event: app.SearchEditingFinished{}})
		}
		if state.Search.Editing {
			for _, key := range layout.searchKeys {
				controls = append(controls, Control{Bounds: key.Bounds.Add(image.Pt(contentOffset, 0)), Event: key.Event})
			}
		}
		if state.Search.Query != "" {
			controls = append(controls, Control{Bounds: layout.searchClear.Add(image.Pt(contentOffset, 0)), Event: app.SearchCleared{}})
		}
		if state.Search.Online {
			if !state.Search.Busy() && !state.Library.Refreshing {
				for _, row := range layout.searchRows {
					if state.Search.Results[row.Index].MetadataOnly {
						continue
					}
					controls = append(controls, Control{
						Bounds: downloadButton(row.Bounds).Add(image.Pt(contentOffset, 0)),
						Event:  app.DownloadRequested{TrackID: state.Search.Results[row.Index].ID},
					})
				}
			}
		} else {
			appendItems(layout.searchRows, app.ScreenSearch)
		}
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
		if !layout.settingsVolumeDown.Empty() {
			controls = append(controls,
				Control{Bounds: layout.settingsVolumeDown.Add(image.Pt(contentOffset, 0)), Event: app.VolumeChanged{Delta: -10}},
				Control{Bounds: layout.settingsVolumeUp.Add(image.Pt(contentOffset, 0)), Event: app.VolumeChanged{Delta: 10}},
			)
		}
	case app.ScreenArtists, app.ScreenAlbums, app.ScreenAlbumTracks:
		for _, row := range layout.browseRows {
			event := browseActivation(state, row.Index)
			controls = append(controls, Control{Bounds: row.Bounds.Add(image.Pt(contentOffset, 0)), Event: event})
		}
		if layout.browseCanPageUp {
			controls = append(controls, Control{Bounds: layout.browsePrevious.Add(image.Pt(contentOffset, 0)),
				Event: app.Scroll{Delta: -layout.browsePageRows}})
		}
		if layout.browseCanPageDown {
			controls = append(controls, Control{Bounds: layout.browseNext.Add(image.Pt(contentOffset, 0)),
				Event: app.Scroll{Delta: layout.browsePageRows}})
		}
	case app.ScreenFavorites:
		tracks := state.LikedTracks()
		for _, row := range layout.favoriteRows {
			track := tracks[row.Index]
			bounds := row.Bounds
			bounds.Max.X = favoriteHeartBounds(row.Bounds).Min.X
			controls = append(controls, Control{
				Bounds: bounds.Add(image.Pt(contentOffset, 0)),
				Event:  app.ItemActivated{Screen: app.ScreenFavorites, Index: row.Index, TrackID: track.ID},
			})
			controls = append(controls, Control{
				Bounds: favoriteHeartBounds(row.Bounds).Add(image.Pt(contentOffset, 0)),
				Event:  app.TrackLikeChanged{TrackID: track.ID, Liked: false},
			})
		}
		if layout.favoriteCanPageUp {
			controls = append(controls, Control{Bounds: layout.favoritePrevious.Add(image.Pt(contentOffset, 0)),
				Event: app.Scroll{Delta: -layout.favoritePageRows}})
		}
		if layout.favoriteCanPageDown {
			controls = append(controls, Control{Bounds: layout.favoriteNext.Add(image.Pt(contentOffset, 0)),
				Event: app.Scroll{Delta: layout.favoritePageRows}})
		}
	case app.ScreenQueue:
		if layout.queueCanPageUp {
			controls = append(controls, Control{Bounds: layout.queuePrevious.Add(image.Pt(contentOffset, 0)),
				Event: app.Scroll{Delta: -layout.queuePageRows}})
		}
		if layout.queueCanPageDown {
			controls = append(controls, Control{Bounds: layout.queueNext.Add(image.Pt(contentOffset, 0)),
				Event: app.Scroll{Delta: layout.queuePageRows}})
		}
	}

	progressHit := layout.progressHit
	if state.Screen == app.ScreenHome {
		progressHit = layout.homeProgressHit
	}
	if seekControlsAvailable(state) && state.Player.Track.Duration > 0 && !progressHit.Empty() {
		// The desktop adapter maps pointer position to Fraction on release.
		controls = append(controls, Control{
			Bounds: progressHit.Add(image.Pt(contentOffset, 0)),
			Event:  app.SeekTo{TrackID: state.Player.Track.ID},
		})
	}

	if state.Screen != app.ScreenHome {
		controls = append(controls, Control{Bounds: layout.back.Add(image.Pt(contentOffset, 0)), Event: app.BackPressed{}})
	}
	if layout.modern {
		controls = append(controls, Control{Bounds: layout.trackOptions.Add(image.Pt(contentOffset, 0)), Event: app.TrackOptionsChanged{Page: app.TrackOptionsMenu}})
		controls = append(controls,
			Control{Bounds: layout.repeatButton.Add(image.Pt(contentOffset, 0)), Event: app.RepeatPressed{}},
			Control{Bounds: layout.shuffleButton.Add(image.Pt(contentOffset, 0)), Event: app.ShufflePressed{}},
		)
	}
	if layout.modern {
		controls = append(controls,
			Control{Bounds: layout.previous.Add(image.Pt(contentOffset, 0)), Event: app.PreviousPressed{}},
			Control{Bounds: layout.playPause.Add(image.Pt(contentOffset, 0)), Event: app.PlayPausePressed{}},
			Control{Bounds: layout.next.Add(image.Pt(contentOffset, 0)), Event: app.NextPressed{}},
		)
	} else if state.Screen != app.ScreenHome && state.Player.HasTrack &&
		!(state.Screen == app.ScreenSearch && state.Search.Editing) {
		controls = append(controls,
			Control{Bounds: layout.miniOpen.Add(image.Pt(contentOffset, 0)), Event: app.OpenNowPlaying{}},
			Control{Bounds: layout.miniPrevious.Add(image.Pt(contentOffset, 0)), Event: app.PreviousPressed{}},
			Control{Bounds: layout.miniPlayPause.Add(image.Pt(contentOffset, 0)), Event: app.PlayPausePressed{}},
			Control{Bounds: layout.miniNext.Add(image.Pt(contentOffset, 0)), Event: app.NextPressed{}},
		)
	}
	return controls
}

// UseNativePanel is retained for existing call sites. OpeniPod never draws
// its own system panel or shade, regardless of desktop/session type.
func (d *Display) UseNativePanel() {}

func seekControlsAvailable(state app.AppState) bool {
	if (state.Screen != app.ScreenNowPlaying && state.Screen != app.ScreenHome) || !state.Player.HasTrack {
		return false
	}
	return state.Player.Status == app.StatusPlaying || state.Player.Status == app.StatusPaused
}

func decodeNRGBA(data []byte) (*image.NRGBA, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if src, ok := img.(*image.NRGBA); ok {
		return src, nil
	}
	out := image.NewNRGBA(img.Bounds())
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	return out, nil
}

var embeddedVinyl = sync.OnceValues(func() (vinylSources, error) {
	var sources vinylSources
	var vinylErr, platterErr error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		sources.source, vinylErr = decodeNRGBA(vinylAsset)
		if vinylErr == nil {
			sources.discRadius = vinylDiscRadius(sources.source)
		}
	}()
	go func() {
		defer wg.Done()
		sources.platter, platterErr = decodeNRGBA(platterAsset)
	}()
	decodedTonearm, err := png.Decode(bytes.NewReader(tonearmAsset))
	wg.Wait()
	if err := errors.Join(vinylErr, platterErr, err); err != nil {
		return vinylSources{}, fmt.Errorf("decode embedded vinyl artwork: %w", err)
	}
	tonearm := image.NewRGBA(decodedTonearm.Bounds())
	draw.Draw(tonearm, tonearm.Bounds(), decodedTonearm, decodedTonearm.Bounds().Min, draw.Src)
	tonearmShadow := image.NewRGBA(tonearm.Bounds())
	for y := tonearm.Bounds().Min.Y; y < tonearm.Bounds().Max.Y; y++ {
		for x := tonearm.Bounds().Min.X; x < tonearm.Bounds().Max.X; x++ {
			alpha := tonearm.RGBAAt(x, y).A
			tonearmShadow.SetRGBA(x, y, color.RGBA{A: uint8(math.Round(float64(alpha) * .22))})
		}
	}

	sources.tonearm, sources.tonearmShadow = tonearm, tonearmShadow
	sources.tonearmBounds = vinylAlphaBounds(tonearm)
	return sources, nil
})

func NewDisplay() (*Display, error) {
	parsed, err := opentype.Parse(goregular.TTF)
	if err != nil {
		return nil, fmt.Errorf("parse embedded display font: %w", err)
	}
	sources, err := embeddedVinyl()
	if err != nil {
		return nil, err
	}
	faces, err := newDisplayFaces(parsed, 1, [3]int{19, 13, 10})
	if err != nil {
		return nil, err
	}
	return &Display{
		titleFace: faces.title, bodyFace: faces.body, smallFace: faces.small,
		parsedFont: parsed, vinyl: &vinylArtwork{vinylSources: sources},
		cassette: &cassetteArtwork{}, vinylMotion: &vinylRotation{},
		tonearm: &tonearmMotion{}, titleMarquee: &titleMarquee{},
		artistMarquee: &titleMarquee{},
		background:    &displayBackground{},
		thumbnails:    &trackThumbnails{},
		scrollbar:     &trackScrollbarAnimation{},
		backHover:     &backHoverAnimation{},
		transport:     &transportFeedback{},
	}, nil
}

func (m *vinylRotation) update(spinning bool, track music.Track, animate bool, now time.Time) float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.initialized {
		m.initialized = true
		m.updated = now
	} else {
		m.advance(now)
	}
	if !animate {
		m.speed = 0
		m.targetSpeed = 0
		m.ramping = false
		m.stoppingForTrack = false
		m.trackStoppedAt = time.Time{}
		m.outgoingTrackSet = false
		m.track = track
		m.trackInitialized = true
		return m.angle
	}
	trackChanged := m.trackInitialized && m.track.ID != track.ID
	if trackChanged && m.track.ID != "" && !m.stoppingForTrack {
		m.outgoingTrack = m.track
		m.outgoingTrackSet = true
		m.stoppingForTrack = true
		m.trackStoppedAt = time.Time{}
	}
	m.track = track
	m.trackInitialized = true

	targetSpeed := 0.0
	if spinning {
		targetSpeed = vinylTargetAngularSpeed
	}
	if m.stoppingForTrack {
		if m.speed > 0 {
			targetSpeed = 0
		} else if m.trackStoppedAt.IsZero() {
			m.trackStoppedAt = now
			targetSpeed = 0
		} else if now.Sub(m.trackStoppedAt) <= vinylTrackSlideDuration {
			targetSpeed = 0
		} else {
			m.stoppingForTrack = false
			m.trackStoppedAt = time.Time{}
			m.outgoingTrackSet = false
		}
	}
	m.setTarget(targetSpeed, now)
	return m.angle
}

func (m *vinylRotation) advance(now time.Time) {
	if !now.After(m.updated) {
		return
	}
	if !m.ramping {
		m.angle += m.speed * now.Sub(m.updated).Seconds()
	} else {
		rampEnd := m.rampStarted.Add(vinylSpinTransitionDuration)
		segmentEnd := now
		if segmentEnd.After(rampEnd) {
			segmentEnd = rampEnd
		}
		duration := vinylSpinTransitionDuration.Seconds()
		startProgress := clampUnit(m.updated.Sub(m.rampStarted).Seconds() / duration)
		endProgress := clampUnit(segmentEnd.Sub(m.rampStarted).Seconds() / duration)
		m.angle += m.rampFrom*duration*(endProgress-startProgress) +
			(m.rampTo-m.rampFrom)*duration*
				(smootherstepIntegral(endProgress)-smootherstepIntegral(startProgress))
		if now.After(rampEnd) {
			m.angle += m.rampTo * now.Sub(rampEnd).Seconds()
		}
		if !now.Before(rampEnd) {
			m.speed = m.rampTo
			m.ramping = false
		} else {
			m.speed = m.rampFrom + (m.rampTo-m.rampFrom)*smootherstep(endProgress)
		}
	}
	m.angle = math.Mod(m.angle, 2*math.Pi)
	m.updated = now
}

func (m *vinylRotation) setTarget(speed float64, now time.Time) {
	if speed == m.targetSpeed {
		return
	}
	m.targetSpeed = speed
	m.rampFrom = m.speed
	m.rampTo = speed
	m.rampStarted = now
	m.ramping = m.speed != speed
	if !m.ramping {
		m.speed = speed
	}
}

func (m *vinylRotation) rotating() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.speed > 0 || m.targetSpeed > 0 || m.ramping
}

func (m *vinylRotation) animating() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.speed > 0 || m.targetSpeed > 0 || m.ramping || m.stoppingForTrack
}

func (m *vinylRotation) stoppingForTrackChange() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.stoppingForTrack
}

func (m *vinylRotation) trackTransition(now time.Time) vinylTrackTransition {
	m.mu.Lock()
	defer m.mu.Unlock()
	transition := vinylTrackTransition{
		outgoingTrack: m.outgoingTrack,
		active:        m.stoppingForTrack && m.outgoingTrackSet,
	}
	if !transition.active || m.trackStoppedAt.IsZero() {
		return transition
	}
	transition.sliding = true
	progress := now.Sub(m.trackStoppedAt).Seconds() / vinylTrackSlideDuration.Seconds()
	transition.progress = clampUnit(progress)
	return transition
}

func clampUnit(value float64) float64 { return max(0, min(1, value)) }

func smootherstep(value float64) float64 {
	value = clampUnit(value)
	return value * value * value * (value*(value*6-15) + 10)
}

func smootherstepIntegral(value float64) float64 {
	value = clampUnit(value)
	square := value * value
	fourth := square * square
	fifth := fourth * value
	sixth := fifth * value
	return sixth - 3*fifth + 2.5*fourth
}

func (m *tonearmMotion) update(onRecord, animate, explicitTarget bool, now time.Time) float64 {
	m.mu.Lock()
	defer m.mu.Unlock()

	target := 0.0
	if onRecord {
		target = 1
	}
	if !m.initialized {
		m.initialized = true
		if !animate || !explicitTarget {
			m.progress, m.from, m.to = target, target, target
			return target
		}
		m.progress, m.from, m.to = 1-target, 1-target, target
		m.started = now
		m.active = m.from != m.to
		return m.progress
	}

	m.advance(now)
	if !animate {
		m.active = false
		m.progress, m.from, m.to = target, target, target
		return target
	}
	if target != m.to {
		m.from, m.to = m.progress, target
		m.started = now
		m.active = m.from != m.to
	}
	return m.advance(now)
}

func (m *tonearmMotion) animating(now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.advance(now)
	return m.active || m.tracking
}

func (m *tonearmMotion) playbackProgress(s app.AppState, animate bool, now time.Time) float64 {
	m.mu.Lock()
	defer m.mu.Unlock()

	duration := s.Player.Track.Duration
	trackChanged := !m.positionInitialized || m.trackID != s.Player.Track.ID
	currentProgress := 0.0
	if !trackChanged {
		currentProgress = m.visualProgress(duration, now)
	}

	status := s.Player.Status
	position := s.Player.Position
	if status == app.StatusStarting {
		position = 0
	}
	if trackChanged {
		m.positionInitialized = true
		m.trackID = s.Player.Track.ID
		m.position = position
		m.positionAt = now
		m.seekActive = false
	} else {
		currentPosition := m.position
		if m.playing {
			currentPosition += now.Sub(m.positionAt)
		}
		switch {
		case position != m.position:
			m.position = position
			m.positionAt = now
		case m.playing && status != app.StatusPlaying:
			m.position = currentPosition
			m.positionAt = now
		case !m.playing && status == app.StatusPlaying:
			m.position = position
			m.positionAt = now
		}
	}
	if s.TonearmSeek.Sequence != m.seekSequence {
		m.seekSequence = s.TonearmSeek.Sequence
		if s.TonearmSeek.Sequence != 0 && s.TonearmSeek.TrackID == s.Player.Track.ID && duration > 0 {
			target := math.Max(0, math.Min(1, float64(s.TonearmSeek.Position)/float64(duration)))
			m.seekFrom, m.seekTo = currentProgress, target
			m.seekStarted = now
			m.seekActive = animate && currentProgress != target
			if !animate {
				m.position = s.TonearmSeek.Position
				m.positionAt = now
			}
		}
	}
	m.playing = status == app.StatusPlaying
	m.tracking = animate && (m.playing || m.seekActive)

	if m.seekActive {
		elapsed := now.Sub(m.seekStarted)
		fraction := float64(elapsed) / float64(app.TonearmTransitionDuration)
		if fraction < 1 {
			fraction = math.Max(0, fraction)
			eased := fraction * fraction * (3 - 2*fraction)
			return m.seekFrom + (m.seekTo-m.seekFrom)*eased
		}
		m.seekActive = false
		m.tracking = animate && m.playing
	}
	return m.visualProgress(duration, now)
}

func (m *tonearmMotion) visualProgress(duration time.Duration, now time.Time) float64 {
	if duration <= 0 {
		return 0
	}
	if m.seekActive {
		fraction := math.Max(0, math.Min(1,
			float64(now.Sub(m.seekStarted))/float64(app.TonearmTransitionDuration)))
		eased := fraction * fraction * (3 - 2*fraction)
		return m.seekFrom + (m.seekTo-m.seekFrom)*eased
	}
	position := m.position
	if m.playing {
		position += now.Sub(m.positionAt)
	}
	progress := float64(position) / float64(duration)
	return math.Max(0, math.Min(1, progress))
}

func (m *tonearmMotion) advance(now time.Time) float64 {
	if !m.active {
		return m.progress
	}
	fraction := float64(now.Sub(m.started)) / float64(app.TonearmTransitionDuration)
	fraction = math.Max(0, math.Min(1, fraction))
	eased := fraction * fraction * (3 - 2*fraction)
	m.progress = m.from + (m.to-m.from)*eased
	if fraction >= 1 {
		m.progress = m.to
		m.active = false
	}
	return m.progress
}

// Animating reports whether a visual transition still needs frames.
func (d *Display) Animating() bool {
	return d.tonearm.animating(time.Now()) || d.vinylMotion.animating() ||
		d.titleMarquee.animating() || d.artistMarquee.animating() || d.cassette.motion.animating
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
	return d.RenderPixelsInto(nil, state, logicalSize, pixelSize)
}

// RenderPixelsInto overwrites a caller-owned buffer when its bounds match
// pixelSize. The caller must be the sole reader and writer during rendering.
func (d *Display) RenderPixelsInto(dst *image.RGBA, state app.AppState, logicalSize, pixelSize image.Point) *image.RGBA {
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
			return renderer.renderPixels(dst, state, logicalSize, pixelSize, scaleX, scaleY, faces)
		}
	}
	faces := d.facesForScale(scale, [3]int{19, 13, 10})
	return d.renderPixels(dst, state, logicalSize, pixelSize, scaleX, scaleY, faces)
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

func (d *Display) renderPixels(img *image.RGBA, state app.AppState, logicalSize, pixelSize image.Point, scaleX, scaleY float64, faces *displayFaces) *image.RGBA {
	renderer := *d
	renderer.scaleX = scaleX
	renderer.scaleY = scaleY
	renderer.canvasSize = logicalSize
	renderer.scaledFaces = faces
	d = &renderer
	if !time.Now().Before(d.transport.until) {
		*d.transport = transportFeedback{}
	}
	if state.Screen != app.ScreenNowPlaying && state.Screen != app.ScreenHome {
		d.vinylMotion.update(false, state.Player.Track, false, time.Now())
		d.syncTonearm(state)
		d.titleMarquee.stop()
		d.artistMarquee.stop()
	}

	layout := layoutForSize(state, logicalSize.Y)
	if state.Screen != app.ScreenTracks {
		*d.scrollbar = trackScrollbarAnimation{}
	}
	if bounds := (image.Rectangle{Max: pixelSize}); img == nil || img.Bounds() != bounds {
		img = image.NewRGBA(bounds)
	}
	content := img
	if logicalSize.X != ScreenWidth {
		draw.Draw(img, img.Bounds(), image.NewUniform(d.themeColor(colorBackground)), image.Point{}, draw.Src)
		contentBounds := scaleRect(image.Rect(0, 0, ScreenWidth, logicalSize.Y), scaleX, scaleY)
		content = image.NewRGBA(contentBounds)
	}
	d.drawBackground(content, layout, activeTheme(state).NowPlaying.Artwork == "cassette")

	popupOpen := state.Screen == app.ScreenNowPlaying && state.TrackOptions != app.TrackOptionsClosed
	if state.Screen == app.ScreenHome || popupOpen {
		d.ResetBackHover()
	}
	if state.Screen != app.ScreenHome && !layout.positioned {
		d.renderBackHeader(content, layout.back, time.Now())
	}

	if state.Screen != app.ScreenHome && state.Screen != app.ScreenNowPlaying ||
		activeTheme(state).NowPlaying.Artwork != "cassette" {
		d.cassette.motion.animating = false
	}
	switch state.Screen {
	case app.ScreenHome:
		d.renderHome(content, state, layout)
	case app.ScreenTracks:
		d.renderTrackHeading(content, layout.back, layout.trackSearch)
		d.renderTracks(content, state, layout)
	case app.ScreenSearch:
		if state.Search.CatalogEnabled {
			label, button := "Search", "ONLINE"
			if state.Search.Online {
				label, button = "Online", "LOCAL"
			} else if state.Search.Busy() {
				button = "WAIT"
			}
			d.drawText(content, d.bodyFace, label, layout.back.Max.X+8, 25, colorText)
			d.drawButton(content, layout.trackSearch, button, colorText)
		} else {
			d.renderScreenHeading(content, layout.back, "Search")
		}
		d.renderSearch(content, state, layout)
	case app.ScreenNowPlaying:
		if !layout.positioned {
			d.renderScreenHeading(content, layout.back, "OpeniPod")
		}
		d.renderNowPlaying(content, state, layout)
		if layout.positioned {
			// A user may deliberately layer navigation over the artwork.
			d.renderBackHeader(content, layout.back, time.Now())
		}
	case app.ScreenSettings:
		d.renderScreenHeading(content, layout.back, "Settings")
		d.renderSettings(content, state, layout)
	case app.ScreenArtists, app.ScreenAlbums, app.ScreenAlbumTracks:
		d.renderScreenHeading(content, layout.back, screenTitle(state.Screen))
		d.renderBrowse(content, state, layout)
	case app.ScreenFavorites:
		d.renderScreenHeading(content, layout.back, "Favorites")
		d.renderFavorites(content, state, layout)
	case app.ScreenQueue:
		d.renderScreenHeading(content, layout.back, "Queue")
		d.renderQueue(content, state, layout)
	}

	errorMessage := state.Error
	if errorMessage == "" {
		errorMessage = state.Player.OutputError
	}
	if errorMessage != "" && state.Screen == app.ScreenSearch && state.Search.Editing {
		d.drawText(content, d.smallFace, d.truncate("ERROR: "+errorMessage, contentRight-margin, d.smallFace), margin, 81, colorError)
	} else if errorMessage != "" {
		d.renderError(content, errorMessage, layout)
	}
	if state.Screen != app.ScreenSearch || !state.Search.Editing {
		d.renderGlobalControls(content, state, layout)
	}
	d.renderStatusFooter(content, state, layout.statusFooter)
	if popupOpen {
		d.renderTrackPopup(content, state, layout)
	}
	if content != img {
		contentX := (logicalSize.X - ScreenWidth) / 2
		contentRect := scaleRect(image.Rect(contentX, 0, contentX+ScreenWidth, logicalSize.Y), scaleX, scaleY)
		draw.Draw(img, contentRect, content, image.Point{}, draw.Src)
	}
	return img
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
			favorite := trackFavoriteBounds(row)
			durationX := favorite.Min.X - 5 - durationWidth
			textX := artBounds.Max.X + 8
			textWidth := max(0, durationX-textX-8)
			d.drawText(img, d.bodyFace, d.fitText(title, textWidth, d.bodyFace),
				textX, row.Min.Y+14, colorText)
			d.drawText(img, d.smallFace, d.fitText(artist, textWidth, d.smallFace),
				textX, row.Min.Y+28, colorMuted)
			d.drawText(img, d.smallFace, duration, durationX, row.Min.Y+21, colorMuted)
			d.renderFavoriteHeart(img, favorite, state.IsLiked(track.ID))
			d.renderQueueButton(img, trackQueueBounds(row), queuedTrackCount(state.Queue.TrackIDs, track.ID))
		}
	}

	d.renderTrackScrollbar(img, layout, len(tracks), time.Now())
}

func (d *Display) renderScreenHeading(img *image.RGBA, back image.Rectangle, title string) {
	metrics := d.bodyFace.Metrics()
	baseline := (back.Min.Y + back.Max.Y + metrics.Ascent.Ceil() - metrics.Descent.Ceil()) / 2
	d.drawText(img, d.bodyFace, title, contentRight-measure(d.bodyFace, title), baseline, colorText)
}

func (d *Display) renderTrackHeading(img *image.RGBA, back, search image.Rectangle) {
	metrics := d.bodyFace.Metrics()
	baseline := (back.Min.Y + back.Max.Y + metrics.Ascent.Ceil() - metrics.Descent.Ceil()) / 2
	d.drawText(img, d.bodyFace, "Tracks", back.Max.X+8, baseline, colorText)
	d.drawButton(img, search, "SEARCH", colorText)
}

func (d *Display) renderSearch(img *image.RGBA, state app.AppState, layout screenLayout) {
	d.drawClickableRow(img, layout.searchQuery, state.Search.Editing)
	d.fillRect(img, image.Rect(layout.searchQuery.Min.X, layout.searchQuery.Max.Y-2,
		layout.searchQuery.Max.X, layout.searchQuery.Max.Y), colorAccent)
	metrics := d.bodyFace.Metrics()
	queryBaseline := (layout.searchQuery.Min.Y + layout.searchQuery.Max.Y + metrics.Ascent.Ceil() - metrics.Descent.Ceil()) / 2
	if state.Search.Query == "" {
		d.drawText(img, d.smallFace, "Search music...", layout.searchQuery.Min.X+7, queryBaseline, colorMuted)
	} else {
		query := fittingSuffix(state.Search.Query, layout.searchQuery.Dx()-14, d.bodyFace)
		d.drawText(img, d.bodyFace, query, layout.searchQuery.Min.X+7, queryBaseline, colorText)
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
	inlineError := state.Search.Editing && (state.Error != "" || state.Player.OutputError != "")
	drawCount := func(label string) {
		if state.Search.Message != "" {
			label = state.Search.Message
		}
		right := contentRight
		if state.Library.Refreshing {
			updating := "Updating..."
			x := contentRight - measure(d.smallFace, updating)
			d.drawText(img, d.smallFace, updating, x, countY, colorAccent)
			right = x - 4
		}
		if !inlineError {
			d.drawText(img, d.smallFace, d.fitText(label, right-margin, d.smallFace), margin, countY, colorMuted)
		}
	}

	if state.Search.Online && len(state.Search.Results) == 0 {
		drawCount("")
	} else if len(state.Library.Tracks) == 0 && !state.Search.Online {
		label := "0 results"
		if state.Search.Editing {
			label = "0 results · No tracks in library"
		}
		drawCount(label)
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
		drawCount(label)
		if !state.Search.Editing {
			d.drawText(img, d.bodyFace, "No matches", margin, countY+35, colorText)
		}
	} else {
		selected := clamp(state.Search.Index, 0, len(state.Search.Results)-1)
		pageSize := max(1, layout.searchPageRows)
		start := selected / pageSize * pageSize
		end := min(start+layout.searchPageRows, len(state.Search.Results))
		drawCount(fmt.Sprintf("%d results", len(state.Search.Results)))
		for _, region := range layout.searchRows {
			i, row := region.Index, region.Bounds
			track := state.Search.Results[i]
			d.drawTransparentRow(img, row, i == selected, i < len(state.Search.Results)-1)
			if state.Search.Online {
				button := downloadButton(row)
				w := button.Min.X - row.Min.X - 10
				d.drawText(img, d.bodyFace, d.fitText(track.Title, w, d.bodyFace), row.Min.X+4, row.Min.Y+14, colorText)
				d.drawText(img, d.smallFace, d.fitText(track.Artist, w, d.smallFace), row.Min.X+4, row.Min.Y+28, colorMuted)
				if track.MetadataOnly {
					d.drawText(img, d.smallFace, "Info only", button.Min.X+5, row.Min.Y+20, colorMuted)
					continue
				}
				c := colorText
				if state.Search.Busy() || state.Library.Refreshing {
					c = colorMuted
				}
				d.drawButton(img, button, "Download", c)
				continue
			}
			cover := state.Library.Artwork[track.ID]
			if cover == nil && state.Player.HasTrack && state.Player.Track.ID == track.ID {
				cover = state.Artwork
			}
			artSize := min(27, row.Dy()-4)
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
	labels := []string{
		"Update Library",
		fmt.Sprintf("Volume: %d%%", state.Settings.Volume),
	}
	if state.ThemesEnabled {
		name := theme.Default().Name
		if t := state.SelectedTheme(); t != nil {
			name = t.Name
		}
		labels = append(labels, "Themes: "+name)
	}
	if state.WiFiAvailable {
		labels = append(labels, "Wi-Fi")
	}
	if state.Library.Refreshing {
		labels[app.SettingsUpdateLibrary] = "Updating Library..."
	}
	for i, region := range layout.settingsRows {
		d.drawTransparentRow(img, region.Bounds, region.Index == selected, i < len(layout.settingsRows)-1)
		textWidth := region.Bounds.Dx() - 22
		if region.Index == app.SettingsVolume {
			textWidth = layout.settingsVolumeDown.Min.X - region.Bounds.Min.X - 14
		}
		d.drawText(img, d.bodyFace, d.truncate(labels[region.Index], textWidth, d.bodyFace), region.Bounds.Min.X+11, region.Bounds.Min.Y+min(20, region.Bounds.Dy()-5), colorText)
	}
	d.drawButton(img, layout.settingsVolumeDown, "−", colorText)
	d.drawButton(img, layout.settingsVolumeUp, "+", colorText)
	hints := []string{
		"Scan music folder for changes",
		"Enter: +10; use − / + to adjust",
	}
	if state.ThemesEnabled {
		hints = append(hints, "Cycle installed JSON themes")
	}
	if state.WiFiAvailable {
		hints = append(hints, "Choose a wireless network")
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
	if state.Screen == app.ScreenHome {
		return
	}
	if layout.modern {
		d.renderModernControls(img, state, layout)
		return
	}
	d.renderMiniPlayer(img, state, layout)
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

	d.drawSkipIcon(img, d.transportBounds(layout.miniPrevious, app.PreviousPressed{}), false)
	if state.Player.Status == app.StatusPlaying {
		d.drawPauseIcon(img, d.transportBounds(layout.miniPlayPause, app.PlayPausePressed{}))
	} else {
		d.drawPlayIcon(img, d.transportBounds(layout.miniPlayPause, app.PlayPausePressed{}))
	}
	d.drawSkipIcon(img, d.transportBounds(layout.miniNext, app.NextPressed{}), true)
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
		d.thumbnails.draw(img, scaleRect(rect, d.scaleX, d.scaleY), artwork, source)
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
	d.roundedRect(img, bounds, 4, colorPanel)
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
	case app.ScreenArtists:
		return "Artists"
	case app.ScreenAlbums:
		return "Albums"
	case app.ScreenAlbumTracks:
		return "Album tracks"
	case app.ScreenFavorites:
		return "Favorites"
	case app.ScreenQueue:
		return "Queue"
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
	d.drawRoundedRect(img, rect, radius, d.themeColor(c), draw.Src)
}

func (d *Display) drawRoundedRect(img *image.RGBA, rect image.Rectangle, radius int, c color.Color, op draw.Op) {
	if d.scaleX != 0 && d.scaleY != 0 {
		rect = scaleRect(rect, d.scaleX, d.scaleY)
		radius = int(math.Round(float64(radius) * math.Sqrt(d.scaleX*d.scaleY)))
	}
	radius = min(radius, rect.Dx()/2, rect.Dy()/2)
	fill := image.NewUniform(c)
	for y := 0; y < rect.Dy(); y++ {
		edge := max(radius-y-1, y-(rect.Dy()-radius), 0)
		inset := radius - int(math.Sqrt(float64(radius*radius-edge*edge)))
		row := image.Rect(rect.Min.X+inset, rect.Min.Y+y, rect.Max.X-inset, rect.Min.Y+y+1)
		draw.Draw(img, row, fill, image.Point{}, op)
	}
}
