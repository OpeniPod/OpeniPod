package desktop

import (
	"context"
	"reflect"
	"testing"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"golang.org/x/mobile/event/key"
	"golang.org/x/mobile/event/lifecycle"
)

func TestTextKeyEventPreservesTextAndShortcut(t *testing.T) {
	tests := []struct {
		name  string
		event key.Event
		want  app.Event
	}{
		{name: "j text with down shortcut", event: key.Event{Code: key.CodeJ, Rune: 'j', Direction: key.DirPress}, want: app.TextEntered{Text: "j", Shortcut: app.Scroll{Delta: 1}}},
		{name: "k text with up shortcut", event: key.Event{Code: key.CodeK, Rune: 'k', Direction: key.DirPress}, want: app.TextEntered{Text: "k", Shortcut: app.Scroll{Delta: -1}}},
		{name: "q text with quit shortcut", event: key.Event{Code: key.CodeQ, Rune: 'q', Direction: key.DirPress}, want: app.TextEntered{Text: "q", Shortcut: app.QuitRequested{}}},
		{name: "space text with playback shortcut", event: key.Event{Code: key.CodeSpacebar, Rune: ' ', Direction: key.DirPress}, want: app.TextEntered{Text: " ", Shortcut: app.PlayPausePressed{}}},
		{name: "n text with next shortcut", event: key.Event{Code: key.CodeN, Rune: 'n', Direction: key.DirPress}, want: app.TextEntered{Text: "n", Shortcut: app.NextPressed{}}},
		{name: "plus text with volume shortcut", event: key.Event{Code: key.CodeEqualSign, Rune: '+', Direction: key.DirPress}, want: app.TextEntered{Text: "+", Shortcut: app.VolumeChanged{Delta: 10}}},
		{name: "Cyrillic text", event: key.Event{Code: key.CodeUnknown, Rune: 'я', Direction: key.DirPress}, want: app.TextEntered{Text: "я"}},
		{name: "shifted text", event: key.Event{Code: key.CodeJ, Rune: 'J', Modifiers: key.ModShift, Direction: key.DirPress}, want: app.TextEntered{Text: "J", Shortcut: app.Scroll{Delta: 1}}},
		{name: "slash opens search outside editing", event: key.Event{Code: key.CodeSlash, Rune: '/', Direction: key.DirPress}, want: app.TextEntered{Text: "/", Shortcut: app.SearchOpened{}}},
		{name: "shortcut only when no rune", event: key.Event{Code: key.CodeJ, Direction: key.DirPress}, want: app.Scroll{Delta: 1}},
		{name: "Ctrl+C still quits", event: key.Event{Code: key.CodeC, Modifiers: key.ModControl, Direction: key.DirPress}, want: app.QuitRequested{}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := textKeyEvent(tc.event)
			if !ok || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("textKeyEvent() = (%#v, %t), want (%#v, true)", got, ok, tc.want)
			}
		})
	}
}

func TestTextKeyEventIgnoresModifiedAndReleasedText(t *testing.T) {
	tests := []key.Event{
		{Code: key.CodeJ, Rune: 'j', Modifiers: key.ModControl, Direction: key.DirPress},
		{Code: key.CodeP, Rune: 'p', Modifiers: key.ModAlt, Direction: key.DirPress},
		{Code: key.CodeQ, Rune: 'q', Modifiers: key.ModMeta, Direction: key.DirPress},
		{Code: key.CodeJ, Rune: 'j', Direction: key.DirRelease},
	}
	for _, event := range tests {
		if got, ok := textKeyEvent(event); ok || got != nil {
			t.Fatalf("textKeyEvent(%#v) = (%#v, %t), want (nil, false)", event, got, ok)
		}
	}
}

func TestSearchOpeningThenTypingConsumesShortcutInEventOrder(t *testing.T) {
	state := app.AppState{Screen: app.ScreenTracks}
	open, ok := textKeyEvent(key.Event{Code: key.CodeSlash, Rune: '/', Direction: key.DirPress})
	if !ok {
		t.Fatal("slash was ignored")
	}
	state, _ = app.Reduce(state, open)

	quickType, ok := textKeyEvent(key.Event{Code: key.CodeJ, Rune: 'j', Direction: key.DirPress})
	if !ok {
		t.Fatal("printable key was ignored")
	}
	state, _ = app.Reduce(state, quickType)
	if state.Screen != app.ScreenSearch || state.Search.Query != "j" {
		t.Fatalf("search state after immediate typing = (%v, %q), want search screen with query j", state.Screen, state.Search.Query)
	}
}

func TestWindowRunForwardsTextWithoutRenderedFocusSnapshot(t *testing.T) {
	window, native := newTestWindow(t)
	native.Send(key.Event{Code: key.CodeSlash, Rune: '/', Direction: key.DirPress})
	native.Send(key.Event{Code: key.CodeJ, Rune: 'j', Direction: key.DirPress})
	native.Send(key.Event{Code: key.CodeQ, Rune: 'q', Direction: key.DirPress})
	native.Send(lifecycle.Event{To: lifecycle.StageDead})

	events := make(chan app.Event, 4)
	if err := window.Run(context.Background(), events); err != nil {
		t.Fatal(err)
	}
	want := []app.Event{
		app.TextEntered{Text: "/", Shortcut: app.SearchOpened{}},
		app.TextEntered{Text: "j", Shortcut: app.Scroll{Delta: 1}},
		app.TextEntered{Text: "q", Shortcut: app.QuitRequested{}},
		app.QuitRequested{},
	}
	for _, expected := range want {
		if got := receive(t, events); !reflect.DeepEqual(got, expected) {
			t.Fatalf("window input event = %#v, want %#v", got, expected)
		}
	}
}
