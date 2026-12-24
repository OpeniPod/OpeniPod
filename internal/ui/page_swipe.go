package ui

import (
	"image"

	"github.com/OpeniPod/OpeniPod/internal/app"
)

// PageSwipe returns the centered list viewport and visible row count for
// screens that have more items than fit in one page.
func PageSwipe(state app.AppState, size image.Point) (area image.Rectangle, rows int) {
	switch state.Screen {
	case app.ScreenSearch, app.ScreenQueue, app.ScreenFavorites,
		app.ScreenArtists, app.ScreenAlbums, app.ScreenAlbumTracks:
	default:
		return image.Rectangle{}, 0
	}

	size.X = max(1, size.X)
	size.Y = layoutHeight(state, size.Y)
	contentOffset := (size.X - ScreenWidth) / 2
	layout := layoutForSize(state, size.Y)
	count := 0
	firstY := 0
	lastY := layout.contentBottom - 25
	rows = 0

	switch state.Screen {
	case app.ScreenSearch:
		count = len(state.Search.Results)
		rows = layout.searchPageRows
		firstY = layout.searchResultsStartY
		if state.Search.Editing && state.Search.NativeKeyboard {
			lastY = size.Y - 4
		} else if state.Search.Editing {
			lastY = layout.searchKeyboardTop
		}
	case app.ScreenQueue:
		count = len(layout.queueEntries)
		rows = layout.queuePageRows
		firstY = queueFirstY
	case app.ScreenFavorites:
		count = len(state.LikedTracks())
		rows = layout.favoritePageRows
		firstY = favoriteFirstY
	case app.ScreenArtists, app.ScreenAlbums, app.ScreenAlbumTracks:
		count = browseItemCount(state)
		rows = layout.browsePageRows
		firstY = browseFirstY
	}

	if rows <= 0 || count <= rows || lastY <= firstY {
		return image.Rectangle{}, 0
	}
	return image.Rect(contentOffset+margin, firstY, contentOffset+contentRight, lastY), rows
}
