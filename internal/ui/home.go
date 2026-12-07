package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"golang.org/x/image/vector"
)

func applyHomeLayout(l *screenLayout, s app.AppState, height int) {
	extra := max(0, height-ScreenHeight)
	top := 59 + min(12, extra/12)
	heroHeight := 128 + min(32, extra/5)
	innerTop := top + (heroHeight-128)/2
	l.homeArtwork = image.Rect(margin, top+(heroHeight-112)/2, margin+112, top+(heroHeight+112)/2)
	l.homeDetails = image.Rect(136, innerTop, contentRight, innerTop+66)
	l.homeProgress = image.Rect(136, innerTop+70, contentRight, innerTop+73)
	l.homeProgressHit = image.Rect(132, innerTop+66, contentRight+3, innerTop+92)
	l.homePrevious = image.Rect(135, innerTop+97, 161, innerTop+127)
	l.homePlayPause = image.Rect(164, innerTop+94, 198, innerTop+128)
	l.homeNext = image.Rect(201, innerTop+97, 227, innerTop+127)
	rowHeight := 34 + min(14, extra/10)
	gap := 4 + min(4, extra/40)
	menuTop := top + heroHeight + 14
	if s.Error != "" || s.Player.OutputError != "" {
		l.errorTop, l.errorBottom = height-31, height-2
		menuTop = top + heroHeight + 3
		gap = 2
		rowHeight = min(rowHeight, (l.errorTop-4-menuTop-2*gap)/3)
	}
	for i := 0; i < 3; i++ {
		y := menuTop + i*(rowHeight+gap)
		l.homeRows = append(l.homeRows, itemRegion{Bounds: image.Rect(margin, y, contentRight, y+rowHeight), Index: i})
	}
	l.artwork = l.homeArtwork
}

func (d *Display) renderHome(img *image.RGBA, s app.AppState, l screenLayout) {
	d.drawText(img, d.titleFace, "OpeniPod", margin, 46, colorText)
	t := activeTheme(s)
	art := s
	if !art.Player.HasTrack {
		t.NowPlaying.Animate = false
	}
	clip := scaleRect(l.homeArtwork, d.scaleX, d.scaleY).Intersect(img.Bounds())
	if !clip.Empty() {
		d.renderThemeArtwork(img.SubImage(clip).(*image.RGBA), art, l.homeArtwork, t)
	}
	if t.NowPlaying.Artwork != "vinyl" || !t.NowPlaying.ShowNeedle {
		d.syncTonearm(s)
	}
	x, y, width := l.homeDetails.Min.X, l.homeDetails.Min.Y, l.homeDetails.Dx()
	d.drawText(img, d.smallFace, "Now Playing", x, y+10, colorMuted)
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
	for _, b := range []image.Rectangle{l.homePrevious, l.homePlayPause, l.homeNext} {
		d.drawHomeRing(img, b, colorMuted)
	}
	if s.CanContinueListening() && s.Navigation.HomeIndex == app.HomeContinueListening {
		d.drawHomeRing(img, l.homePlayPause, colorAccent)
	}
	d.drawSkipIcon(img, d.transportBounds(l.homePrevious, app.PreviousPressed{}), false)
	if s.Player.Status == app.StatusPlaying {
		d.drawPauseIcon(img, d.transportBounds(l.homePlayPause, app.PlayPausePressed{}))
	} else {
		d.drawPlayIcon(img, d.transportBounds(l.homePlayPause, app.PlayPausePressed{}))
	}
	d.drawSkipIcon(img, d.transportBounds(l.homeNext, app.NextPressed{}), true)
	labels := []string{"Music Library", "Favorites", "Settings"}
	countLabel := fmt.Sprintf("%d tracks", len(s.Library.Tracks))
	if len(s.Library.Tracks) == 1 {
		countLabel = "1 track"
	}
	subtitles := []string{countLabel, "Coming soon", "Playback, library, themes"}
	if s.Library.Refreshing {
		subtitles[app.HomeLibrary] = "Updating..."
	}
	for _, region := range l.homeRows {
		r := region.Bounds
		if s.Navigation.HomeIndex == region.Index {
			d.roundedRect(img, r, 7, colorPanel)
			d.fillRect(img, image.Rect(r.Min.X, r.Min.Y, r.Min.X+3, r.Max.Y), colorAccent)
		} else {
			d.fillRect(img, image.Rect(r.Min.X+5, r.Max.Y, r.Max.X-5, r.Max.Y+1), colorPanel)
		}
		icon := image.Rect(r.Min.X+7, r.Min.Y+(r.Dy()-28)/2, r.Min.X+35, r.Min.Y+(r.Dy()+28)/2)
		d.drawHomeMenuIcon(img, icon, region.Index)
		d.drawText(img, d.bodyFace, labels[region.Index], r.Min.X+41, r.Min.Y+15, colorText)
		subtitleColor := colorMuted
		if region.Index == app.HomeLibrary && s.Library.Refreshing {
			subtitleColor = colorAccent
		}
		d.drawText(img, d.smallFace, d.truncate(subtitles[region.Index], r.Dx()-57, d.smallFace), r.Min.X+41, r.Min.Y+min(29, r.Dy()-4), subtitleColor)
		cy := (r.Min.Y + r.Max.Y) / 2
		chevron := image.Rect(r.Max.X-18, cy-8, r.Max.X-2, cy+8)
		d.drawTintedVectorIcon(img, chevron, colorMuted, func(path *vector.Rasterizer, size float32) {
			path.MoveTo(size*.30, 0)
			path.LineTo(size*.80, size*.50)
			path.LineTo(size*.30, size)
			path.LineTo(size*.17, size*.87)
			path.LineTo(size*.54, size*.50)
			path.LineTo(size*.17, size*.13)
			path.ClosePath()
		})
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

func (d *Display) drawHomeRing(img *image.RGBA, b image.Rectangle, tint color.Color) {
	target := scaleRect(b, d.scaleX, d.scaleY).Intersect(img.Bounds())
	size := min(target.Dx(), target.Dy())
	if size < 3 {
		return
	}
	r := vector.NewRasterizer(size, size)
	c := float32(size) / 2
	for _, ring := range []struct{ radius, direction float32 }{{c - 1, 1}, {max(0, c-1-float32(d.scaleX)), -1}} {
		for i := 0; i <= 64; i++ {
			a := ring.direction * float32(i) * 2 * math.Pi / 64
			x, y := c+ring.radius*float32(math.Cos(float64(a))), c+ring.radius*float32(math.Sin(float64(a)))
			if i == 0 {
				r.MoveTo(x, y)
			} else {
				r.LineTo(x, y)
			}
		}
		r.ClosePath()
	}
	origin := image.Pt(target.Min.X+(target.Dx()-size)/2, target.Min.Y+(target.Dy()-size)/2)
	r.Draw(img, image.Rectangle{Min: origin, Max: origin.Add(image.Pt(size, size))}, image.NewUniform(d.themeColor(tint)), image.Point{})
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

func (d *Display) renderFavorites(img *image.RGBA) {
	b := image.Rect(90, 65, 150, 125)
	d.drawHomeMenuIcon(img, b, app.HomeFavorites)
	d.modernCenteredText(img, d.titleFace, "Favorites", image.Rect(margin, 0, contentRight, 0), 148, colorText)
	d.modernCenteredText(img, d.bodyFace, "Coming soon", image.Rect(margin, 0, contentRight, 0), 175, colorMuted)
	d.drawWrapped(img, "Favorite tracks are not available yet.", d.smallFace, margin, 198, contentRight-margin, 2, colorMuted, 14)
}
