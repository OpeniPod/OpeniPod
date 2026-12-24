package ui

import (
	"image"

	"github.com/OpeniPod/OpeniPod/internal/app"
)

func searchKeyboardLayout(keyboard app.SearchKeyboard, top int) []searchKeyRegion {
	rows := [6]string{}
	switch keyboard {
	case app.SearchKeyboardRussian:
		rows = [6]string{"абвгде", "ёжзийк", "лмнопр", "стуфхц", "чшщъыь", "эюя"}
	case app.SearchKeyboardSymbols:
		rows = [6]string{"123456", "7890.,", "'\"-_()", "&!?/:+", "@#%[]{", "}<>*=;"}
	default:
		rows = [6]string{"abcdef", "ghijkl", "mnopqr", "stuvwx", "yz", ""}
	}
	const keyHeight, keyGap, commandGap, commandHeight = 24, 1, 5, 25
	left, width := 0, ScreenWidth
	keyWidth := width / 6
	keys := make([]searchKeyRegion, 0, 42)
	for row, line := range rows {
		for column, value := range []rune(line) {
			bounds := image.Rect(left+column*keyWidth, top+row*(keyHeight+keyGap),
				left+(column+1)*keyWidth-1, top+row*(keyHeight+keyGap)+keyHeight)
			keys = append(keys, searchKeyRegion{Bounds: bounds, Label: string(value), Event: app.TextEntered{Text: string(value)}})
		}
	}
	commandY := top + 6*(keyHeight+keyGap) + commandGap
	labels := []string{"EN", "RU", "123", "SPACE", "DEL", "DONE"}
	events := []app.Event{
		app.SearchKeyboardChanged{Keyboard: app.SearchKeyboardEnglish},
		app.SearchKeyboardChanged{Keyboard: app.SearchKeyboardRussian},
		app.SearchKeyboardChanged{Keyboard: app.SearchKeyboardSymbols},
		app.TextEntered{Text: " "}, app.SearchBackspace{}, app.SearchEditingFinished{},
	}
	for i, label := range labels {
		bounds := image.Rect(left+i*keyWidth, commandY,
			left+(i+1)*keyWidth-1, commandY+commandHeight)
		keys = append(keys, searchKeyRegion{Bounds: bounds, Label: label, Event: events[i]})
	}
	return keys
}

func downloadButton(row image.Rectangle) image.Rectangle {
	return image.Rect(row.Max.X-68, row.Min.Y+1, row.Max.X, row.Max.Y-1)
}
