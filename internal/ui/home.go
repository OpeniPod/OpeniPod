package ui

import (
	"fmt"
	"image"
	"math"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"golang.org/x/image/vector"
)

func applyHomeLayout(l *screenLayout, s app.AppState, height int) {
	extra := max(0, height-ScreenHeight)
	top := 59 + min(12, extra/12)
	heroHeight := 128 + min(32, extra/5)
	innerTop := top + (heroHeight-128)/2
	l.homeArtwork = image.Rect(margin, top+(heroHeight-112)/2, margin+112, top+(heroHeight+112)/2)
	visual := activeTheme(s)
	if visual.NowPlaying.Artwork == "vinyl" {
		l.homeArtwork = l.homeArtwork.Sub(image.Pt(6, 0))
	}
	l.homeDetails = image.Rect(136, innerTop, contentRight, innerTop+66)
	l.homeProgress = image.Rect(136, innerTop+70, contentRight, innerTop+73)
	l.homeProgressHit = image.Rect(132, innerTop+66, contentRight+3, innerTop+92)
	l.homePrevious = image.Rect(135, innerTop+97, 161, innerTop+127)
	l.homePlayPause = image.Rect(164, innerTop+94, 198, innerTop+128)
	l.homeNext = image.Rect(201, innerTop+97, 227, innerTop+127)
	rowHeight := 34
	gap := 4
	menuTop := top + heroHeight + 12
	bottom := height - 8
	if s.Error != "" || s.Player.OutputError != "" {
		l.errorTop, l.errorBottom = height-31, height-2
		menuTop = top + heroHeight + 3
		bottom = l.errorTop - 4
		gap = 2
		rowHeight = min(28, rowHeight)
	}
	l.homeTitleY = 46
	l.homeRowStride = rowHeight + gap
	visibleRows := max(1, 1+(bottom-menuTop-rowHeight)/l.homeRowStride)
	visibleRows = min(visibleRows, app.HomeSectionCount)
	start := clamp(s.Navigation.HomeScrollOffset, 0, max(0, app.HomeSectionCount-visibleRows))
	if s.Navigation.HomeIndex < app.HomeSectionCount {
		if s.Navigation.HomeIndex < start {
			start = s.Navigation.HomeIndex
		} else if s.Navigation.HomeIndex >= start+visibleRows {
			start = s.Navigation.HomeIndex - visibleRows + 1
		}
	}
	end := min(start+visibleRows, app.HomeSectionCount)
	for i := start; i < end; i++ {
		y := menuTop + (i-start)*l.homeRowStride
		l.homeRows = append(l.homeRows, itemRegion{Bounds: image.Rect(margin, y, contentRight, y+rowHeight), Index: i})
	}
	if visibleRows < app.HomeSectionCount {
		l.homeScrollbar = image.Rect(contentRight, menuTop, ScreenWidth, bottom)
		l.homeScrollbarVisual = image.Rect(ScreenWidth-7, menuTop, ScreenWidth-3, bottom)
		l.homeThumb = TrackScrollbarThumb(l.homeScrollbarVisual, start, visibleRows, app.HomeSectionCount)
	}
	l.artwork = l.homeArtwork
}

// SetHomeThumbTop tracks the drag between row boundaries. Zero snaps to the selected viewport.
func (d *Display) SetHomeThumbTop(y int) { d.homeThumbTop = y }

func (d *Display) homeMenuViewport(img *image.RGBA, l screenLayout) (*image.RGBA, []itemRegion, image.Rectangle) {
	if d.homeThumbTop == 0 || l.homeThumb.Empty() {
		return img, l.homeRows, l.homeThumb
	}
	rail := l.homeScrollbar
	travel := rail.Dy() - l.homeThumb.Dy()
	if travel <= 0 {
		return img, l.homeRows, l.homeThumb
	}
	y := clamp(d.homeThumbTop-rail.Min.Y, 0, travel)
	thumb := l.homeThumb.Add(image.Pt(0, rail.Min.Y+y-l.homeThumb.Min.Y))
	first := l.homeRows[0].Bounds
	offset := (y*(app.HomeSectionCount-len(l.homeRows))*l.homeRowStride + travel/2) / travel
	viewport := image.Rect(0, rail.Min.Y, ScreenWidth, l.homeRows[len(l.homeRows)-1].Bounds.Max.Y+1)
	rows := make([]itemRegion, 0, len(l.homeRows)+1)
	for i := 0; i < app.HomeSectionCount; i++ {
		r := first.Add(image.Pt(0, i*l.homeRowStride-offset))
		if r.Overlaps(viewport) {
			rows = append(rows, itemRegion{Bounds: r, Index: i})
		}
	}
	return img.SubImage(scaleRect(viewport, d.scaleX, d.scaleY)).(*image.RGBA), rows, thumb
}

func (d *Display) renderHome(img *image.RGBA, s app.AppState, l screenLayout) {
	d.drawText(img, d.titleFace, "OpeniPod", margin, l.homeTitleY, colorText)
	t := activeTheme(s)
	art := s
	if !art.Player.HasTrack {
		t.NowPlaying.Animate = false
	}
	d.titleMarquee.stop()
	d.artistMarquee.stop()
	artworkClip := artworkBounds(app.ScreenHome, l, t)
	clip := scaleRect(artworkClip, d.scaleX, d.scaleY).Intersect(img.Bounds())
	if t.NowPlaying.Artwork != "vinyl" || clip.Empty() {
		d.vinylMotion.update(false, s.Player.Track, false, time.Now())
	}
	if !clip.Empty() {
		d.renderThemeArtwork(img.SubImage(clip).(*image.RGBA), art, l.homeArtwork, t)
	}
	if t.NowPlaying.Artwork != "vinyl" || !t.NowPlaying.ShowNeedle {
		d.syncTonearm(s)
	}
	x, y, width := l.homeDetails.Min.X, l.homeDetails.Min.Y, l.homeDetails.Dx()
	heading := "Now Playing"
	if s.CanContinueListening() {
		heading = "Continue listening"
	}
	d.drawText(img, d.smallFace, heading, x, y+10, colorMuted)
	title, artist := "Choose a track", "Open library"
	if s.Player.HasTrack {
		title, artist = s.Player.Track.Title, s.Player.Track.Artist
		if title == "" {
			title = "Unknown title"
		}
		if artist == "" {
			artist = "Unknown artist"
		}
	}
	lines := d.drawWrapped(img, title, d.bodyFace, x, y+29, width, 2, colorText, 16)
	d.drawText(img, d.smallFace, d.truncate(artist, width, d.smallFace), x, y+29+lines*16, colorMuted)
	d.renderHomeProgress(img, s, l)
	if s.CanContinueListening() && s.Navigation.HomeIndex == app.HomeContinueListening {
		button := l.homePlayPause
		x := (button.Min.X + button.Max.X) / 2
		d.fillRect(img, image.Rect(x-5, button.Max.Y-2, x+5, button.Max.Y-1), colorAccent)
	}
	d.drawSkipIcon(img, d.transportBounds(l.homePrevious, app.PreviousPressed{}), false)
	if s.Player.Status == app.StatusPlaying {
		d.drawPauseIcon(img, d.transportBounds(l.homePlayPause, app.PlayPausePressed{}))
	} else {
		d.drawPlayIcon(img, d.transportBounds(l.homePlayPause, app.PlayPausePressed{}))
	}
	d.drawSkipIcon(img, d.transportBounds(l.homeNext, app.NextPressed{}), true)
	labels := []string{"Library", "Artists", "Albums", "Favorites", "Queue", "Settings"}
	countLabel := fmt.Sprintf("%d tracks", len(s.Library.Tracks))
	if len(s.Library.Tracks) == 1 {
		countLabel = "1 track"
	}
	favoriteCount := len(s.LikedTracks())
	favoriteLabel := fmt.Sprintf("%d tracks", favoriteCount)
	if favoriteCount == 1 {
		favoriteLabel = "1 track"
	}
	queueCount := len(s.Queue.TrackIDs)
	queueLabel := fmt.Sprintf("%d pending tracks", queueCount)
	if queueCount == 1 {
		queueLabel = "1 pending track"
	}
	subtitles := []string{countLabel, "Browse by artist", "Browse by album", favoriteLabel, queueLabel, "Playback, library, themes"}
	if s.Library.Refreshing {
		subtitles[app.HomeLibrary] = "Updating..."
	}
	menu, rows, thumb := d.homeMenuViewport(img, l)
	for _, region := range rows {
		r := region.Bounds
		if s.Navigation.HomeIndex == region.Index {
			d.roundedRect(menu, r, 7, colorPanel)
		} else {
			d.fillRect(menu, image.Rect(r.Min.X+5, r.Max.Y, r.Max.X-5, r.Max.Y+1), colorPanel)
		}
		icon := image.Rect(r.Min.X+7, r.Min.Y+(r.Dy()-28)/2, r.Min.X+35, r.Min.Y+(r.Dy()+28)/2)
		d.drawHomeMenuIcon(menu, icon, region.Index)
		d.drawText(menu, d.bodyFace, labels[region.Index], r.Min.X+41, r.Min.Y+15, colorText)
		subtitleColor := colorMuted
		if region.Index == app.HomeLibrary && s.Library.Refreshing {
			subtitleColor = colorAccent
		}
		d.drawText(menu, d.smallFace, d.truncate(subtitles[region.Index], r.Dx()-57, d.smallFace), r.Min.X+41, r.Min.Y+min(29, r.Dy()-4), subtitleColor)
		cy := (r.Min.Y + r.Max.Y) / 2
		chevron := image.Rect(r.Max.X-18, cy-8, r.Max.X-2, cy+8)
		d.drawTintedVectorIcon(menu, chevron, colorMuted, func(path *vector.Rasterizer, size float32) {
			path.MoveTo(size*.30, 0)
			path.LineTo(size*.80, size*.50)
			path.LineTo(size*.30, size)
			path.LineTo(size*.17, size*.87)
			path.LineTo(size*.54, size*.50)
			path.LineTo(size*.17, size*.13)
			path.ClosePath()
		})
	}
	if !l.homeScrollbar.Empty() {
		d.roundedRect(img, l.homeScrollbarVisual, 2, colorPanel)
		d.roundedRect(img, thumb, 2, colorMuted)
	}
}

func (d *Display) renderHomeProgress(img *image.RGBA, s app.AppState, l screenLayout) {
	bar := l.homeProgress
	d.roundedRect(img, bar, 2, colorProgress)
	fraction := 0.0
	if s.Player.HasTrack && s.Player.Track.Duration > 0 {
		fraction = max(0, min(1, float64(s.Player.Position)/float64(s.Player.Track.Duration)))
	}
	x := bar.Min.X + int(fraction*float64(bar.Dx()-1))
	if x > bar.Min.X {
		d.roundedRect(img, image.Rect(bar.Min.X, bar.Min.Y, x+1, bar.Max.Y), 2, colorText)
	}
	d.modernCircle(img, x, (bar.Min.Y+bar.Max.Y)/2, 2, colorText)
	position, duration := "0:00", "0:00"
	if s.Player.HasTrack {
		position, duration = trackDuration(s.Player.Position), trackDuration(s.Player.Track.Duration)
	}
	d.drawText(img, d.smallFace, d.truncate(position+" / "+duration, bar.Dx(), d.smallFace), bar.Min.X, bar.Max.Y+14, colorMuted)
}

func (d *Display) drawHomeMenuIcon(img *image.RGBA, b image.Rectangle, index int) {
	d.drawVectorIcon(img, b, func(r *vector.Rasterizer, size float32) {
		u := size / 24
		if index == app.HomeLibrary {
			r.MoveTo(7*u, 5*u)
			r.LineTo(20*u, 2*u)
			r.LineTo(20*u, 17*u)
			r.CubeTo(20*u, 23*u, 11*u, 24*u, 12*u, 18*u)
			r.CubeTo(12*u, 15*u, 16*u, 14*u, 17*u, 15*u)
			r.LineTo(17*u, 7*u)
			r.LineTo(10*u, 9*u)
			r.LineTo(10*u, 20*u)
			r.CubeTo(10*u, 24*u, 1*u, 24*u, 2*u, 20*u)
			r.CubeTo(2*u, 17*u, 6*u, 16*u, 7*u, 17*u)
			r.ClosePath()
		} else if index == app.HomeArtists {
			r.MoveTo(12*u, 3*u)
			r.CubeTo(7*u, 3*u, 5*u, 8*u, 7*u, 11*u)
			r.CubeTo(10*u, 14*u, 14*u, 14*u, 17*u, 11*u)
			r.CubeTo(21*u, 8*u, 18*u, 3*u, 12*u, 3*u)
			r.ClosePath()
			r.MoveTo(3*u, 22*u)
			r.CubeTo(3*u, 17*u, 7*u, 15*u, 12*u, 15*u)
			r.CubeTo(17*u, 15*u, 21*u, 17*u, 21*u, 22*u)
			r.LineTo(3*u, 22*u)
			r.ClosePath()
		} else if index == app.HomeAlbums {
			for i, x := range []float32{2, 6, 10} {
				y := float32(3 + 5*i)
				r.MoveTo(x*u, y*u)
				r.LineTo((x+12)*u, y*u)
				r.LineTo((x+12)*u, (y+8)*u)
				r.LineTo(x*u, (y+8)*u)
				r.ClosePath()
			}
		} else if index == app.HomeFavorites {
			r.MoveTo(12*u, 21*u)
			r.CubeTo(10*u, 19*u, 2*u, 13*u, 2*u, 7*u)
			r.CubeTo(2*u, 1*u, 9*u, 0, 12*u, 5*u)
			r.CubeTo(15*u, 0, 22*u, 1*u, 22*u, 7*u)
			r.CubeTo(22*u, 13*u, 14*u, 19*u, 12*u, 21*u)
			r.ClosePath()
			r.MoveTo(12*u, 18.5*u)
			r.CubeTo(14*u, 16.5*u, 20*u, 12*u, 20*u, 7*u)
			r.CubeTo(20*u, 3*u, 15*u, 2*u, 12*u, 8*u)
			r.CubeTo(9*u, 2*u, 4*u, 3*u, 4*u, 7*u)
			r.CubeTo(4*u, 12*u, 10*u, 16.5*u, 12*u, 18.5*u)
			r.ClosePath()
		} else if index == app.HomeQueue {
			for i := 0; i < 3; i++ {
				y := float32(4 + i*7)
				r.MoveTo(3*u, y*u)
				r.LineTo(20*u, y*u)
				r.LineTo(20*u, (y+2)*u)
				r.LineTo(3*u, (y+2)*u)
				r.ClosePath()
			}
		} else {
			for i := 0; i < 32; i++ {
				a := float64(i) * 2 * math.Pi / 32
				radius := float64(size) * .36
				if i%4 == 1 || i%4 == 2 {
					radius = float64(size) * .49
				}
				x, y := float32(float64(size)/2+radius*math.Cos(a)), float32(float64(size)/2+radius*math.Sin(a))
				if i == 0 {
					r.MoveTo(x, y)
				} else {
					r.LineTo(x, y)
				}
			}
			r.ClosePath()
			for i := 0; i <= 32; i++ {
				a := -float64(i) * 2 * math.Pi / 32
				x, y := size/2+size*.17*float32(math.Cos(a)), size/2+size*.17*float32(math.Sin(a))
				if i == 0 {
					r.MoveTo(x, y)
				} else {
					r.LineTo(x, y)
				}
			}
			r.ClosePath()
		}
	})
}
