package ui

import (
	"image"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/theme"
)

// Placement gives the editor the same logical rectangles that the player
// draws and hit-tests. A control may move to stay clear of another control
// on a different screen or when a system message needs space.
type Placement struct {
	ID       string `json:"id"`
	X        int    `json:"x"`
	Y        int    `json:"y"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	Adjusted bool   `json:"adjusted,omitempty"`
}

type element struct {
	id   string
	rect *image.Rectangle
}

// Wide elements are resolved before small ones. Artwork is a background
// layer, so a layout can deliberately place buttons over a record or cover.
func elements(l *screenLayout) [11]element {
	return [...]element{
		{"artwork", &l.artwork}, {"progress", &l.progressHit},
		{"title", &l.titleText}, {"artist", &l.artistText},
		{"options", &l.trackOptions}, {"play_pause", &l.playPause},
		{"previous", &l.previous}, {"next", &l.next},
		{"repeat", &l.repeatButton}, {"shuffle", &l.shuffleButton},
		{"back", &l.back},
	}
}

// NowPlayingElements reports the final layout on a ScreenWidth-wide canvas.
func NowPlayingElements(state app.AppState, height int) []Placement {
	height = max(ScreenHeight, height)
	state.Screen = app.ScreenNowPlaying
	visual := activeTheme(state)
	l := layoutForTheme(state, height, visual)
	positions := visual.NowPlaying.Positions
	original := l
	if len(positions) > 0 {
		visual.NowPlaying.Positions = nil
		original = layoutForTheme(state, height, visual)
	}
	defaults := elements(&original)
	var result []Placement
	for i, e := range elements(&l) {
		r := *e.rect
		if r.Empty() {
			continue
		}
		p := Placement{ID: e.id, X: r.Min.X, Y: r.Min.Y, Width: r.Dx(), Height: r.Dy()}
		p.Adjusted = *defaults[i].rect != r
		for _, want := range positions {
			if want.ID == e.id {
				p.Adjusted = anchoredRect(want, r.Size(), height) != r
			}
		}
		result = append(result, p)
	}
	return result
}

func anchoredRect(p theme.Position, size image.Point, height int) image.Rectangle {
	offset := func(fraction, travel int) int {
		return int((int64(fraction)*int64(travel) + theme.PositionScale/2) / theme.PositionScale)
	}
	topLeft := image.Pt(offset(p.X, ScreenWidth-size.X), offset(p.Y, height-size.Y))
	return image.Rectangle{Min: topLeft, Max: topLeft.Add(size)}
}

func applyPositions(l *screenLayout, state app.AppState, height int, n theme.NowPlaying) {
	right := l.trackOptions.Min.X - 3
	l.titleText = image.Rect(l.metadata.Min.X, l.metadata.Min.Y, right, l.metadata.Min.Y+23)
	if n.ShowArtist && state.Player.HasTrack {
		l.artistText = image.Rect(l.metadata.Min.X, l.metadata.Max.Y-17, right, l.metadata.Max.Y)
	}
	if len(n.Positions) == 0 {
		return
	}
	// Always have a safe fallback layout, including for very small screens.
	moved := *l
	items := elements(&moved)
	var placed [len(items)]bool
	var occupied [len(items) + 2]image.Rectangle
	count := 0
	if state.Library.Refreshing || state.SleepTimer.Duration > 0 {
		occupied[count] = l.statusFooter
		count++
	}
	if state.Error != "" || state.Player.OutputError != "" {
		occupied[count] = image.Rect(0, l.errorTop, ScreenWidth, l.errorBottom)
		count++
	}
	place := func(i int, r image.Rectangle) bool {
		placed[i] = true
		if r.Empty() {
			return true
		}
		if items[i].id != "artwork" {
			r = closestFree(r, height, occupied[:count])
			if r.Empty() {
				return false
			}
			occupied[count] = r
			count++
		}
		*items[i].rect = r
		return true
	}
	// The most recently placed item wins. Other items can move if necessary,
	// but their saved positions are never rewritten as a side effect.
	for j := len(n.Positions) - 1; j >= 0; j-- {
		p := n.Positions[j]
		for i, e := range items {
			if e.id == p.ID && !placed[i] && !place(i, anchoredRect(p, e.rect.Size(), height)) {
				return
			}
		}
	}
	for i, e := range items {
		if !placed[i] && !place(i, *e.rect) {
			return
		}
	}
	delta := moved.progressHit.Min.Sub(l.progressHit.Min)
	moved.progress = l.progress.Add(delta)
	moved.positionText += delta.Y
	moved.durationText += delta.Y
	moved.positioned = true
	*l = moved
}

// A nearest non-overlapping rectangle either keeps an original coordinate
// or touches an obstacle edge. Check those candidates, not every screen pixel.
func closestFree(want image.Rectangle, height int, occupied []image.Rectangle) image.Rectangle {
	fits := func(r image.Rectangle) bool {
		if !r.In(image.Rect(0, 0, ScreenWidth, height)) {
			return false
		}
		for _, other := range occupied {
			if r.Overlaps(other) {
				return false
			}
		}
		return true
	}
	if fits(want) {
		return want
	}
	xs, ys := []int{want.Min.X}, []int{want.Min.Y}
	for _, r := range occupied {
		xs = append(xs, r.Min.X-want.Dx(), r.Max.X)
		ys = append(ys, r.Min.Y-want.Dy(), r.Max.Y)
	}
	var best image.Rectangle
	bestDistance := int64(1<<63 - 1)
	for _, y := range ys {
		for _, x := range xs {
			dx, dy := int64(x-want.Min.X), int64(y-want.Min.Y)
			distance := dx*dx + dy*dy
			if distance >= bestDistance {
				continue
			}
			r := image.Rect(x, y, x+want.Dx(), y+want.Dy())
			if fits(r) {
				best, bestDistance = r, distance
			}
		}
	}
	return best
}
