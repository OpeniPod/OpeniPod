package ui

import (
	"image"
	"image/color"
	"image/draw"

	"github.com/OpeniPod/OpeniPod/internal/app"
)

var equalizerPresets = [...]app.EqualizerPreset{app.EqualizerOff, app.EqualizerBassBoost, app.EqualizerVocal}

func trackPopupBounds(state app.AppState, anchor image.Rectangle, height int) image.Rectangle {
	w, h := 170, 148
	if state.SleepEditor.Open {
		w, h = 206, 216
	} else if state.TrackOptions == app.TrackOptionsEqualizer {
		w, h = 170, 138
	}
	top := anchor.Max.Y + 4
	if top+h > height-8 {
		top = anchor.Min.Y - h - 4
	}
	top = clamp(top, 8, height-h-8)
	left := clamp(anchor.Max.X-w, 4, ScreenWidth-w-4)
	return image.Rect(left, top, left+w, top+h)
}

func trackPopupRows(panel image.Rectangle, first, count int) []image.Rectangle {
	rows := make([]image.Rectangle, 0, count)
	for i := 0; i < count; i++ {
		y := panel.Min.Y + first + 34*i
		rows = append(rows, image.Rect(panel.Min.X+8, y, panel.Max.X-8, y+34))
	}
	return rows
}

func trackPopupControls(state app.AppState, layout screenLayout, size image.Point) []Control {
	panel := trackPopupBounds(state, layout.trackOptions, size.Y)
	offset := image.Pt((size.X-ScreenWidth)/2, 0)
	var controls []Control
	add := func(bounds image.Rectangle, event app.Event) {
		controls = append(controls, Control{Bounds: bounds.Add(offset), Event: event})
	}
	if state.SleepEditor.Open || state.TrackOptions == app.TrackOptionsEqualizer {
		add(image.Rect(panel.Min.X+6, panel.Min.Y+3, panel.Max.X-6, panel.Min.Y+30), app.BackPressed{})
	}
	switch {
	case state.SleepEditor.Open:
		editor := layoutSleepEditor(panel)
		for part, bounds := range editor.sliders {
			add(bounds, app.SleepEditorAdjusted{Part: part})
		}
		_, action := sleepEditorAction(state)
		add(editor.action, action)
	case state.TrackOptions == app.TrackOptionsEqualizer:
		for i, row := range trackPopupRows(panel, 31, len(equalizerPresets)) {
			add(row, app.EqualizerSelected{Preset: equalizerPresets[i]})
		}
	default:
		rows := trackPopupRows(panel, 6, 4)
		add(rows[0], app.SleepEditorOpened{})
		add(rows[1], app.TrackOptionsChanged{Page: app.TrackOptionsEqualizer})
		if state.Player.HasTrack {
			add(rows[2], app.TrackLikeChanged{
				TrackID: state.Player.Track.ID,
				Liked:   !state.IsLiked(state.Player.Track.ID),
			})
			if !state.Queue.Contains(state.Player.Track.ID) {
				add(rows[3], app.TrackQueued{TrackID: state.Player.Track.ID})
			}
		}
	}
	// Dismiss on the backdrop; the menu's own controls take precedence.
	controls = append(controls, Control{Bounds: image.Rectangle{Max: size}, Event: app.TrackOptionsChanged{}})
	return controls
}

func (d *Display) renderTrackOptionsButton(img *image.RGBA, bounds image.Rectangle, active bool) {
	if bounds.Empty() {
		return
	}
	center := bounds.Min.Add(bounds.Size().Div(2))
	fill := colorPanel
	if active {
		fill = colorSelected
	}
	d.modernCircle(img, center.X, center.Y, 12, fill)
	for _, dx := range []int{-5, 0, 5} {
		d.modernCircle(img, center.X+dx, center.Y, 1, colorText)
	}
}

func (d *Display) renderTrackPopup(img *image.RGBA, state app.AppState, layout screenLayout) {
	panel := trackPopupBounds(state, layout.trackOptions, d.canvasSize.Y)
	d.roundedRect(img, panel.Inset(-1), 11, colorProgress)
	d.roundedRect(img, panel, 10, colorPanel)
	rowLabel := func(bounds image.Rectangle, label, detail string) {
		x, right := bounds.Min.X+6, bounds.Max.X-6
		y := bounds.Min.Y + 21
		room := right - x
		if detail != "" {
			room -= measure(d.smallFace, detail) + 6
			d.drawText(img, d.smallFace, detail, right-measure(d.smallFace, detail), y, colorMuted)
		}
		d.drawText(img, d.bodyFace, d.truncate(label, room, d.bodyFace), x, y, colorText)
	}
	separator := func(y int, opacity uint8) {
		tint := color.NRGBAModel.Convert(d.themeColor(colorProgress)).(color.NRGBA)
		tint.A = opacity
		d.drawRoundedRect(img, image.Rect(panel.Min.X+12, y, panel.Max.X-12, y+1), 0, tint, draw.Over)
	}
	if state.SleepEditor.Open || state.TrackOptions == app.TrackOptionsEqualizer {
		title := "Equalizer"
		if state.SleepEditor.Open {
			title = "Sleep Timer"
		}
		d.drawText(img, d.bodyFace, "‹", panel.Min.X+13, panel.Min.Y+21, colorMuted)
		d.drawText(img, d.bodyFace, title, panel.Min.X+31, panel.Min.Y+21, colorText)
		separator(panel.Min.Y+30, 255)
	}
	switch {
	case state.SleepEditor.Open:
		d.renderSleepEditor(img, state, layoutSleepEditor(panel))
	case state.TrackOptions == app.TrackOptionsEqualizer:
		for i, row := range trackPopupRows(panel, 31, len(equalizerPresets)) {
			preset := equalizerPresets[i]
			rowLabel(row, preset.String(), "")
			if state.Settings.Equalizer == preset {
				d.modernCircle(img, row.Max.X-10, row.Min.Y+17, 3, colorAccent)
			}
			if i+1 < len(equalizerPresets) {
				separator(row.Max.Y, 180)
			}
		}
	default:
		rows := trackPopupRows(panel, 6, 4)
		countdown := "›"
		if state.SleepTimer.Duration > 0 {
			countdown = state.SleepTimer.Countdown() + "  ›"
		}
		rowLabel(rows[0], "Sleep Timer", countdown)
		separator(rows[0].Max.Y, 255)
		rowLabel(rows[1], "Equalizer", state.Settings.Equalizer.String()+"  ›")
		separator(rows[1].Max.Y, 255)
		likeLabel := "Add to Favorites"
		likeColor := colorText
		if !state.Player.HasTrack {
			likeLabel, likeColor = "No track selected", colorMuted
		} else if state.IsLiked(state.Player.Track.ID) {
			likeLabel = "Remove from Favorites"
		}
		d.drawText(img, d.bodyFace, d.truncate(likeLabel, rows[2].Dx()-12, d.bodyFace),
			rows[2].Min.X+6, rows[2].Min.Y+21, likeColor)
		separator(rows[2].Max.Y, 255)
		queueLabel := "Add to Queue"
		queueColor := colorText
		if !state.Player.HasTrack {
			queueLabel, queueColor = "No track selected", colorMuted
		} else if state.Queue.Contains(state.Player.Track.ID) {
			queueLabel, queueColor = "Already queued", colorMuted
		}
		d.drawText(img, d.bodyFace, d.truncate(queueLabel, rows[3].Dx()-12, d.bodyFace),
			rows[3].Min.X+6, rows[3].Min.Y+21, queueColor)
	}
}
