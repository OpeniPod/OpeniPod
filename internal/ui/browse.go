package ui

import (
	"fmt"
	"image"

	"github.com/OpeniPod/OpeniPod/internal/app"
)

const browseFirstY = 51

func layoutBrowseRows(layout *screenLayout, state app.AppState, height int) {
	count := browseItemCount(state)
	selected := browseSelectedIndex(state)
	theme := activeTheme(state)
	rowHeight := theme.TrackRowHeight
	rowStep := rowHeight + theme.TrackGap
	pageRows := max(1, 1+(layout.contentBottom-25-browseFirstY-rowHeight)/rowStep)
	pageRows = min(pageRows, 12)
	start := clamp(selected, 0, max(0, count-1)) / pageRows * pageRows
	end := min(start+pageRows, count)
	for i := start; i < end; i++ {
		y := browseFirstY + (i-start)*rowStep
		layout.browseRows = append(layout.browseRows, itemRegion{
			Bounds: image.Rect(theme.Margin, y, ScreenWidth-theme.Margin, y+rowHeight),
			Index:  i,
		})
	}
	layout.browsePageRows = pageRows
	layout.browsePrevious = image.Rect(margin, layout.contentBottom-25, 82, layout.contentBottom)
	layout.browseNext = image.Rect(158, layout.contentBottom-25, contentRight, layout.contentBottom)
	layout.browseCanPageUp = start > 0
	layout.browseCanPageDown = end < count
}

func browseItemCount(state app.AppState) int {
	switch state.Screen {
	case app.ScreenArtists:
		return len(state.Browse.Artists)
	case app.ScreenAlbums:
		return len(state.Browse.Albums)
	case app.ScreenAlbumTracks:
		return len(state.Browse.Tracks)
	default:
		return 0
	}
}

func browseSelectedIndex(state app.AppState) int {
	switch state.Screen {
	case app.ScreenArtists:
		return state.Browse.ArtistIndex
	case app.ScreenAlbums:
		return state.Browse.AlbumIndex
	case app.ScreenAlbumTracks:
		return state.Browse.TrackIndex
	default:
		return 0
	}
}

func browseActivation(state app.AppState, index int) app.BrowseItemActivated {
	event := app.BrowseItemActivated{Screen: state.Screen, Index: index}
	switch state.Screen {
	case app.ScreenArtists:
		event.ArtistKey = state.Browse.Artists[index].Key
	case app.ScreenAlbums:
		event.AlbumKey = state.Browse.Albums[index].Key
	case app.ScreenAlbumTracks:
		event.AlbumKey = state.Browse.AlbumKey
		event.TrackID = state.Browse.Tracks[index].ID
	}
	return event
}

func (d *Display) renderBrowse(img *image.RGBA, state app.AppState, layout screenLayout) {
	items := browseItemCount(state)
	if items == 0 {
		d.renderBrowseEmpty(img, state)
		return
	}
	context := browseContext(state)
	if context != "" {
		d.drawText(img, d.smallFace, d.truncate(context, contentRight-margin, d.smallFace), margin, 44, colorMuted)
	}
	selected := browseSelectedIndex(state)
	for _, region := range layout.browseRows {
		index, row := region.Index, region.Bounds
		d.drawClickableRow(img, row, index == selected)
		d.renderBrowseRow(img, state, index, row)
	}
	if layout.browseCanPageUp {
		d.drawButton(img, layout.browsePrevious, "UP", colorText)
	} else {
		d.drawButton(img, layout.browsePrevious, "UP", colorMuted)
	}
	if layout.browseCanPageDown {
		d.drawButton(img, layout.browseNext, "DOWN", colorText)
	} else {
		d.drawButton(img, layout.browseNext, "DOWN", colorMuted)
	}
	start := clamp(selected, 0, items-1) / layout.browsePageRows * layout.browsePageRows
	end := min(start+layout.browsePageRows, items)
	d.drawText(img, d.smallFace, fmt.Sprintf("%d–%d / %d", start+1, end, items), 94, layout.contentBottom-9, colorMuted)
}

func (d *Display) renderBrowseRow(img *image.RGBA, state app.AppState, index int, row image.Rectangle) {
	left := row.Min.X + 10
	titleWidth := row.Dx() - 20
	switch state.Screen {
	case app.ScreenArtists:
		artist := state.Browse.Artists[index]
		d.drawText(img, d.bodyFace, d.truncate(artist.Name, titleWidth, d.bodyFace), left, row.Min.Y+15, colorText)
		albums := pluralCount(artist.AlbumCount, "album")
		tracks := pluralCount(artist.TrackCount, "track")
		d.drawText(img, d.smallFace, fmt.Sprintf("%s · %s", albums, tracks), left, row.Min.Y+29, colorMuted)
	case app.ScreenAlbums:
		album := state.Browse.Albums[index]
		d.drawText(img, d.bodyFace, d.truncate(album.Title, titleWidth, d.bodyFace), left, row.Min.Y+15, colorText)
		d.drawText(img, d.smallFace, d.truncate(album.Artist, titleWidth, d.smallFace), left, row.Min.Y+29, colorMuted)
	case app.ScreenAlbumTracks:
		track := state.Browse.Tracks[index]
		metadata := ""
		if track.TrackNum > 0 {
			metadata = fmt.Sprintf("#%d", track.TrackNum)
		}
		metadataWidth := measure(d.smallFace, metadata)
		d.drawText(img, d.bodyFace, d.truncate(track.Title, titleWidth-metadataWidth-8, d.bodyFace), left, row.Min.Y+20, colorText)
		if metadata != "" {
			d.drawText(img, d.smallFace, metadata, row.Max.X-10-metadataWidth, row.Min.Y+20, colorMuted)
		}
	}
}

func (d *Display) renderBrowseEmpty(img *image.RGBA, state app.AppState) {
	message := "No artists in library"
	if state.Screen == app.ScreenAlbums {
		message = "No albums in library"
	} else if state.Screen == app.ScreenAlbumTracks {
		message = "No tracks on this album"
	}
	d.drawText(img, d.bodyFace, message, margin, 78, colorText)
	d.drawWrapped(img, "Add music, then update the library.", d.smallFace,
		margin, 101, contentRight-margin, 2, colorMuted, 14)
}

func browseContext(state app.AppState) string {
	switch state.Screen {
	case app.ScreenAlbums:
		if state.Browse.FromArtist && state.Browse.ArtistIndex >= 0 && state.Browse.ArtistIndex < len(state.Browse.Artists) {
			return state.Browse.Artists[state.Browse.ArtistIndex].Name
		}
	case app.ScreenAlbumTracks:
		if state.Browse.AlbumIndex >= 0 && state.Browse.AlbumIndex < len(state.Browse.Albums) {
			album := state.Browse.Albums[state.Browse.AlbumIndex]
			return album.Title + " · " + album.Artist
		}
	}
	return ""
}

func pluralCount(count int, singular string) string {
	if count == 1 {
		return fmt.Sprintf("1 %s", singular)
	}
	return fmt.Sprintf("%d %ss", count, singular)
}
