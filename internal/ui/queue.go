package ui

import (
	"fmt"
	"image"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/music"
)

const queueFirstY = 51

func layoutQueueRows(layout *screenLayout, state app.AppState) {
	layout.queueEntries = state.QueueEntries()
	entries := layout.queueEntries
	if len(entries) == 0 {
		return
	}
	t := activeTheme(state)
	rowHeight := t.TrackRowHeight
	rowStep := max(1, rowHeight+t.TrackGap)
	pageRows := max(1, 1+(layout.contentBottom-25-queueFirstY-rowHeight)/rowStep)
	pageRows = min(pageRows, 12)
	selected := clamp(state.Navigation.QueueIndex, 0, len(entries)-1)
	start := selected / pageRows * pageRows
	end := min(start+pageRows, len(entries))
	for i := start; i < end; i++ {
		y := queueFirstY + (i-start)*rowStep
		layout.queueRows = append(layout.queueRows, itemRegion{
			Bounds: image.Rect(t.Margin, y, ScreenWidth-t.Margin, y+rowHeight),
			Index:  i,
		})
	}
	layout.queuePageRows = pageRows
	layout.queuePrevious = image.Rect(margin, layout.contentBottom-25, 82, layout.contentBottom)
	layout.queueNext = image.Rect(158, layout.contentBottom-25, contentRight, layout.contentBottom)
	layout.queueCanPageUp = start > 0
	layout.queueCanPageDown = end < len(entries)
}

func (d *Display) renderQueue(img *image.RGBA, state app.AppState, layout screenLayout) {
	entries := layout.queueEntries
	if len(entries) == 0 {
		d.drawText(img, d.bodyFace, "Queue is empty", margin, 78, colorText)
		d.drawWrapped(img,
			"Add tracks from Library or Now Playing to see them here.",
			d.smallFace, margin, 101, contentRight-margin, 3, colorMuted, 14)
		return
	}

	selected := clamp(state.Navigation.QueueIndex, 0, len(entries)-1)
	for _, region := range layout.queueRows {
		entry := entries[region.Index]
		row := region.Bounds
		d.drawClickableRow(img, row, region.Index == selected)
		title := entry.Track.Title
		if title == "" {
			title = "Unknown title"
		}
		artist := entry.Track.Artist
		if artist == "" {
			artist = "Unknown artist"
		}
		kind := "Automatic preview"
		if entry.Manual {
			kind = "Manual request"
		}
		textX := row.Min.X + 10
		textWidth := row.Dx() - 20
		d.drawText(img, d.bodyFace, d.truncate(title, textWidth, d.bodyFace),
			textX, row.Min.Y+14, colorText)
		d.drawText(img, d.smallFace, d.truncate(kind+" · "+artist, textWidth, d.smallFace),
			textX, row.Min.Y+28, colorMuted)
	}

	if layout.queueCanPageUp {
		d.drawButton(img, layout.queuePrevious, "UP", colorText)
	} else {
		d.drawButton(img, layout.queuePrevious, "UP", colorMuted)
	}
	if layout.queueCanPageDown {
		d.drawButton(img, layout.queueNext, "DOWN", colorText)
	} else {
		d.drawButton(img, layout.queueNext, "DOWN", colorMuted)
	}
	start := selected / layout.queuePageRows * layout.queuePageRows
	end := min(start+layout.queuePageRows, len(entries))
	d.drawText(img, d.smallFace, fmt.Sprintf("%d–%d / %d", start+1, end, len(entries)),
		94, layout.contentBottom-9, colorMuted)
}

func trackQueueBounds(row image.Rectangle) image.Rectangle {
	centerY := (row.Min.Y + row.Max.Y) / 2
	return image.Rect(row.Max.X-5-trackActionSlotSize, centerY-favoriteHeartSize/2,
		row.Max.X-5, centerY+(favoriteHeartSize+1)/2)
}

func queuedTrackCount(ids []music.TrackID, id music.TrackID) int {
	count := 0
	for _, queued := range ids {
		if queued == id {
			count++
		}
	}
	return count
}

func (d *Display) renderQueueButton(img *image.RGBA, bounds image.Rectangle, count int) {
	if count > 0 {
		d.modernCircle(img, (bounds.Min.X+bounds.Max.X)/2, (bounds.Min.Y+bounds.Max.Y)/2,
			10, colorAccent)
		label := fmt.Sprint(count)
		if count > 9 {
			label = "9+"
		}
		d.drawText(img, d.smallFace, label,
			(bounds.Min.X+bounds.Max.X-measure(d.smallFace, label))/2,
			(bounds.Min.Y+bounds.Max.Y+d.smallFace.Metrics().Ascent.Ceil()-d.smallFace.Metrics().Descent.Ceil())/2,
			colorBackground)
		return
	}
	center := image.Pt((bounds.Min.X+bounds.Max.X)/2, (bounds.Min.Y+bounds.Max.Y)/2)
	d.modernCircle(img, center.X, center.Y, 10, colorPanel)
	d.fillRect(img, image.Rect(center.X-5, center.Y-1, center.X+6, center.Y+1), colorMuted)
	d.fillRect(img, image.Rect(center.X-1, center.Y-5, center.X+1, center.Y+6), colorMuted)
}
