package ui

import (
	"fmt"
	"image"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"golang.org/x/image/vector"
)

const (
	favoriteFirstY      = 51
	favoritePageLimit   = 12
	favoriteHeartSize   = 26
	trackActionSlotSize = 26
)

func layoutFavoriteRows(layout *screenLayout, state app.AppState) {
	tracks := state.LikedTracks()
	if len(tracks) == 0 {
		return
	}
	t := activeTheme(state)
	rowHeight := t.TrackRowHeight
	rowStep := max(1, rowHeight+t.TrackGap)
	pageRows := max(1, 1+(layout.contentBottom-25-favoriteFirstY-rowHeight)/rowStep)
	pageRows = min(pageRows, favoritePageLimit)
	selected := clamp(state.Navigation.FavoriteIndex, 0, len(tracks)-1)
	start := selected / pageRows * pageRows
	end := min(start+pageRows, len(tracks))
	for i := start; i < end; i++ {
		y := favoriteFirstY + (i-start)*rowStep
		layout.favoriteRows = append(layout.favoriteRows, itemRegion{
			Bounds: image.Rect(t.Margin, y, ScreenWidth-t.Margin, y+rowHeight),
			Index:  i,
		})
	}
	layout.favoritePageRows = pageRows
	layout.favoritePrevious = image.Rect(margin, layout.contentBottom-25, 82, layout.contentBottom)
	layout.favoriteNext = image.Rect(158, layout.contentBottom-25, contentRight, layout.contentBottom)
	layout.favoriteCanPageUp = start > 0
	layout.favoriteCanPageDown = end < len(tracks)
}

func trackFavoriteBounds(row image.Rectangle) image.Rectangle {
	centerY := (row.Min.Y + row.Max.Y) / 2
	left := row.Max.X - 5 - 2*trackActionSlotSize
	return image.Rect(left, centerY-favoriteHeartSize/2,
		left+favoriteHeartSize, centerY+(favoriteHeartSize+1)/2)
}

func trackActivationBounds(row image.Rectangle) image.Rectangle {
	bounds := row
	bounds.Max.X = trackFavoriteBounds(row).Min.X
	return bounds
}

func favoriteHeartBounds(row image.Rectangle) image.Rectangle {
	centerY := (row.Min.Y + row.Max.Y) / 2
	return image.Rect(row.Max.X-5-favoriteHeartSize, centerY-favoriteHeartSize/2,
		row.Max.X-5, centerY+(favoriteHeartSize+1)/2)
}

func (d *Display) renderFavorites(img *image.RGBA, state app.AppState, layout screenLayout) {
	tracks := state.LikedTracks()
	if len(tracks) == 0 {
		d.drawText(img, d.bodyFace, "No favorites yet", margin, 78, colorText)
		d.drawWrapped(img,
			"Tap a heart beside a library track or in Now Playing to save it here.",
			d.smallFace, margin, 101, contentRight-margin, 3, colorMuted, 14)
		return
	}

	selected := clamp(state.Navigation.FavoriteIndex, 0, len(tracks)-1)
	for _, region := range layout.favoriteRows {
		track := tracks[region.Index]
		row := region.Bounds
		d.drawClickableRow(img, row, region.Index == selected)
		cover := state.Library.Artwork[track.ID]
		if cover == nil && state.Player.HasTrack && state.Player.Track.ID == track.ID {
			cover = state.Artwork
		}
		artSize := min(32, row.Dy()-4)
		artBounds := image.Rect(row.Min.X+5, row.Min.Y+(row.Dy()-artSize)/2,
			row.Min.X+5+artSize, row.Min.Y+(row.Dy()+artSize)/2)
		d.drawTrackArtwork(img, artBounds, cover)

		textX := artBounds.Max.X + 8
		textRight := favoriteHeartBounds(row).Min.X - 8
		textWidth := max(0, textRight-textX)
		title := track.Title
		if title == "" {
			title = "Unknown title"
		}
		artist := track.Artist
		if artist == "" {
			artist = "Unknown artist"
		}
		d.drawText(img, d.bodyFace, d.fitText(title, textWidth, d.bodyFace),
			textX, row.Min.Y+14, colorText)
		d.drawText(img, d.smallFace, d.fitText(artist, textWidth, d.smallFace),
			textX, row.Min.Y+28, colorMuted)
		d.renderFavoriteHeart(img, favoriteHeartBounds(row), true)
	}

	if layout.favoriteCanPageUp {
		d.drawButton(img, layout.favoritePrevious, "UP", colorText)
	} else {
		d.drawButton(img, layout.favoritePrevious, "UP", colorMuted)
	}
	if layout.favoriteCanPageDown {
		d.drawButton(img, layout.favoriteNext, "DOWN", colorText)
	} else {
		d.drawButton(img, layout.favoriteNext, "DOWN", colorMuted)
	}
	start := selected / layout.favoritePageRows * layout.favoritePageRows
	end := min(start+layout.favoritePageRows, len(tracks))
	d.drawText(img, d.smallFace, fmt.Sprintf("%d–%d / %d", start+1, end, len(tracks)),
		94, layout.contentBottom-9, colorMuted)
}

func (d *Display) renderFavoriteHeart(img *image.RGBA, bounds image.Rectangle, liked bool) {
	if !liked {
		d.drawHomeMenuIcon(img, bounds, app.HomeFavorites)
		return
	}
	d.drawTintedVectorIcon(img, bounds, colorAccent, func(path *vector.Rasterizer, size float32) {
		path.MoveTo(size*.5, size*.91)
		path.CubeTo(size*.42, size*.84, size*.07, size*.57, size*.07, size*.31)
		path.CubeTo(size*.07, size*.08, size*.35, size*.05, size*.5, size*.27)
		path.CubeTo(size*.65, size*.05, size*.93, size*.08, size*.93, size*.31)
		path.CubeTo(size*.93, size*.57, size*.58, size*.84, size*.5, size*.91)
		path.ClosePath()
	})
}
