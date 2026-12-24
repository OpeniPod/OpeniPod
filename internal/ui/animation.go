package ui

import (
	"image"
	"image/draw"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/theme"
)

// RedrawAnimation advances the last RenderPixelsInto frame in place. The
// caller must pass the same snapshot, canvas and buffer. State changes,
// resizes and separately scheduled controls always get a full render.
func (d *Display) RedrawAnimation(frame *image.RGBA, state app.AppState, canvas image.Point) image.Rectangle {
	full := frame.Bounds()
	t := activeTheme(state)
	if canvas.X == ScreenWidth && canvas.Y >= ScreenHeight && state.Player.HasTrack &&
		(state.Screen == app.ScreenHome || state.Screen == app.ScreenNowPlaying) &&
		(t.NowPlaying.Artwork == "vinyl" || t.NowPlaying.Artwork == "cassette") &&
		d.background.image != nil && d.background.image.Bounds() == full &&
		state.TrackOptions == app.TrackOptionsClosed && d.NextFrameDeadline().IsZero() &&
		!d.titleMarquee.animating() && !d.artistMarquee.animating() &&
		!d.vinylMotion.stoppingForTrackChange() {
		layout := layoutForSize(state, canvas.Y)
		// In a free layout a button or label may overlap the artwork.
		if !layout.positioned && !layout.artwork.Empty() {
			renderer := *d
			renderer.canvasSize = canvas
			renderer.scaleX = float64(full.Dx()) / float64(canvas.X)
			renderer.scaleY = float64(full.Dy()) / float64(canvas.Y)
			renderer.palette = &t.Colors
			rect := artworkBounds(state.Screen, layout, t)
			clip := scaleRect(rect, renderer.scaleX, renderer.scaleY).Intersect(full)
			if !clip.Empty() {
				if t.NowPlaying.Artwork == "cassette" && d.cassette.motion.reelsOnly {
					return renderer.renderCassette(frame, state, layout.artwork, t, true)
				}
				draw.Draw(frame, clip, d.background.image, clip.Min, draw.Src)
				renderer.renderThemeArtwork(frame.SubImage(clip).(*image.RGBA), state, layout.artwork, t)
				return clip
			}
		}
	}
	d.RenderPixelsInto(frame, state, canvas, full.Size())
	return full
}

// The needle can park to the right of the record. Home puts its track
// details there, while Now Playing can use the whole row for the animation.
func artworkBounds(screen app.Screen, l screenLayout, t theme.Theme) image.Rectangle {
	rect := l.artwork
	if screen == app.ScreenHome {
		if t.NowPlaying.Artwork == "vinyl" && t.NowPlaying.ShowNeedle {
			rect.Max.X = l.homeDetails.Min.X
		}
	} else if t.NowPlaying.Artwork == "vinyl" {
		rect.Min.X, rect.Max.X = 0, ScreenWidth
	}
	return rect
}
