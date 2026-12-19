package desktop

import (
	"unicode"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"golang.org/x/mobile/event/key"
)

// textKeyEvent preserves printable input alongside the normal shortcut. The
// app resolves the shortcut only when search is not editing, using its current
// event order rather than the window's potentially stale render snapshot.
func textKeyEvent(event key.Event) (app.Event, bool) {
	if event.Direction != key.DirPress && event.Direction != key.DirNone {
		return nil, false
	}
	if event.Rune != 0 && unicode.IsPrint(event.Rune) &&
		event.Modifiers&(key.ModControl|key.ModAlt|key.ModMeta) == 0 {
		shortcut, _ := keyEvent(event)
		return app.TextEntered{Text: string(event.Rune), Shortcut: shortcut}, true
	}
	return keyEvent(event)
}

func keyEvent(event key.Event) (app.Event, bool) {
	if event.Direction != key.DirPress && event.Direction != key.DirNone {
		return nil, false
	}
	if event.Modifiers&(key.ModAlt|key.ModMeta) != 0 {
		return nil, false
	}
	if event.Modifiers&key.ModControl != 0 {
		if event.Modifiers == key.ModControl && event.Code == key.CodeC {
			return app.QuitRequested{}, true
		}
		return nil, false
	}

	switch event.Code {
	case key.CodeJ, key.CodeDownArrow:
		return app.Scroll{Delta: 1}, true
	case key.CodeK, key.CodeUpArrow:
		return app.Scroll{Delta: -1}, true
	case key.CodeReturnEnter, key.CodeKeypadEnter:
		return app.SelectPressed{}, true
	case key.CodeSlash:
		return app.SearchOpened{}, true
	case key.CodeDeleteBackspace:
		return app.SearchBackspace{}, true
	case key.CodeB, key.CodeEscape:
		return app.BackPressed{}, true
	case key.CodeP, key.CodeSpacebar:
		return app.PlayPausePressed{}, true
	case key.CodeR:
		return app.RepeatPressed{}, true
	case key.CodeS:
		return app.ShufflePressed{}, true
	case key.CodeN:
		return app.NextPressed{}, true
	case key.CodeH:
		return app.PreviousPressed{}, true
	case key.CodeRightArrow:
		if event.Modifiers == key.ModShift {
			return app.NextPressed{}, true
		}
		if event.Modifiers == 0 {
			return app.SeekBy{Delta: app.SeekStep}, true
		}
	case key.CodeLeftArrow:
		if event.Modifiers == key.ModShift {
			return app.PreviousPressed{}, true
		}
		if event.Modifiers == 0 {
			return app.SeekBy{Delta: -app.SeekStep}, true
		}
	case key.CodeVolumeUp:
		return app.SystemVolumeChanged{Delta: 5}, true
	case key.CodeVolumeDown:
		return app.SystemVolumeChanged{Delta: -5}, true
	case key.CodeEqualSign, key.CodeKeypadPlusSign:
		return app.VolumeChanged{Delta: 10}, true
	case key.CodeHyphenMinus, key.CodeKeypadHyphenMinus:
		return app.VolumeChanged{Delta: -10}, true
	case key.CodeQ:
		return app.QuitRequested{}, true
	}
	return nil, false
}
