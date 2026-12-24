package desktop

import (
	"context"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/library"
	"github.com/OpeniPod/OpeniPod/internal/music"
	"github.com/OpeniPod/OpeniPod/internal/player"
	"github.com/OpeniPod/OpeniPod/internal/storage"
	"golang.org/x/mobile/event/lifecycle"
	"golang.org/x/mobile/event/mouse"
)

func TestTouchSearchKeyboardFindsAndPlaysCyrillicTrack(t *testing.T) {
	window, native := newTestWindow(t)
	tracks := []music.Track{
		{ID: "latin", Title: "Digital Love", Artist: "Daft Punk"},
		{ID: "cyrillic", Title: "Звезда по имени Солнце", Artist: "Кино"},
	}
	fake := player.NewFake()
	states := make(chan app.AppState, 64)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	application := app.New(fake, &library.Fake{Tracks: tracks}, storage.NewMemory(50), window,
		observingWindow{Window: window, states: states, canceled: ctx.Done()})
	done := make(chan error, 1)
	go func() { done <- application.Run(ctx) }()
	finished := false
	t.Cleanup(func() {
		cancel()
		if !finished {
			if err := receive(t, done); err != nil {
				t.Errorf("application: %v", err)
			}
		}
	})
	var state app.AppState
	waitFor := func(match func(app.AppState) bool) {
		t.Helper()
		for {
			state = receive(t, states)
			if match(state) {
				return
			}
		}
	}
	click := func(event app.Event) {
		t.Helper()
		sendClick(native, clickControl(t, state, event, window.size))
	}
	waitFor(func(s app.AppState) bool { return len(s.Library.Tracks) == 2 })
	click(app.ItemActivated{Screen: app.ScreenHome, Index: 0})
	waitFor(func(s app.AppState) bool { return s.Screen == app.ScreenTracks })
	click(app.SearchOpened{})
	waitFor(func(s app.AppState) bool { return s.Screen == app.ScreenSearch && s.Search.Editing })
	click(app.SearchKeyboardChanged{Keyboard: app.SearchKeyboardRussian})
	waitFor(func(s app.AppState) bool { return s.Search.Keyboard == app.SearchKeyboardRussian })
	query := ""
	for _, r := range "кино" {
		click(app.TextEntered{Text: string(r)})
		query += string(r)
		waitFor(func(s app.AppState) bool { return s.Search.Query == query })
	}
	if len(state.Search.Results) != 1 || state.Search.Results[0].ID != "cyrillic" {
		t.Fatalf("touch query results = %+v", state.Search.Results)
	}
	click(app.SearchEditingFinished{})
	waitFor(func(s app.AppState) bool { return !s.Search.Editing })
	click(app.ItemActivated{Screen: app.ScreenSearch, Index: 0, TrackID: "cyrillic"})
	waitFor(func(s app.AppState) bool {
		return s.Screen == app.ScreenNowPlaying && s.Player.Status == app.StatusPlaying
	})
	if state.Player.Track.ID != "cyrillic" || len(state.Library.Tracks) != 2 {
		t.Fatalf("touch selection changed library or played wrong track: %+v", state)
	}
	native.Send(lifecycle.Event{To: lifecycle.StageDead})
	if err := receive(t, done); err != nil {
		t.Fatal(err)
	}
	finished = true
	if fake.Track.ID != "cyrillic" || !fake.Playing {
		t.Fatalf("touch result did not reach player: %+v", fake)
	}
}

func TestOnlineTapWhileLastCharacterArrives(t *testing.T) {
	w, _ := newTestWindow(t)
	w.nativeKeyboard = true
	s := app.AppState{Screen: app.ScreenSearch, Search: app.SearchState{Editing: true, CatalogEnabled: true, Query: "mayot кли"}}
	if err := w.Render(s); err != nil {
		t.Fatal(err)
	}
	tap := clickControl(t, s, app.CatalogRequested{}, w.size)
	w.pointerEvent(tap)
	s, _ = app.Reduce(s, app.TextEntered{Text: "п"})
	if err := w.Render(s); err != nil {
		t.Fatal(err)
	}
	tap.Direction = mouse.DirRelease
	event := w.pointerEvent(tap)
	s, cmds := app.Reduce(s, event)
	if len(cmds) != 1 || !s.Search.Searching || !s.Search.Online || s.Search.Editing || s.Search.Query != "mayot клип" {
		t.Fatalf("ONLINE release = %#v, search = %+v", event, s.Search)
	}
}
