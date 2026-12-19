package app_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/library"
	"github.com/OpeniPod/OpeniPod/internal/music"
	"github.com/OpeniPod/OpeniPod/internal/player"
	"github.com/OpeniPod/OpeniPod/internal/storage"
)

func TestSearchInputAheadOfRenderingDoesNotRunShortcuts(t *testing.T) {
	tracks := []music.Track{
		{ID: "first", Title: "First"},
		{ID: "wanted", Title: "Wanted"},
	}
	lib := &library.Fake{Tracks: tracks}
	p := player.NewFake()
	view := &recordingUI{}
	events := []app.Event{
		app.SelectPressed{}, // Open Tracks from Home.
		app.SearchOpened{},
		app.TextEntered{Text: "j", Shortcut: app.Scroll{Delta: 1}},
		app.TextEntered{Text: "k", Shortcut: app.Scroll{Delta: -1}},
		app.TextEntered{Text: "q", Shortcut: app.QuitRequested{}},
		app.TextEntered{Text: " ", Shortcut: app.PlayPausePressed{}},
		app.SearchCleared{},
		app.TextEntered{Text: "wanted"},
		app.ItemActivated{Screen: app.ScreenSearch, Index: 0, TrackID: "wanted"},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	application := app.New(p, lib, storage.NewMemory(50), eventInput{events: events}, view)
	if err := application.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() != nil {
		t.Fatal("app did not finish before the context deadline")
	}
	if p.Track.ID != "wanted" || !p.HasTrack || !p.Playing {
		t.Fatalf("selected result did not reach player: %+v", p)
	}
	for _, state := range view.states {
		if state.Screen == app.ScreenSearch && state.Search.Query == "jkq " &&
			(state.Player.HasTrack || !state.Search.Editing) {
			t.Fatalf("typing a shortcut character changed app state: %+v", state)
		}
	}
}

func TestSearchRendererCannotMutateCoreResults(t *testing.T) {
	tracks := []music.Track{{ID: "wanted", Title: "Wanted"}}
	p := player.NewFake()
	var sawSearch bool
	view := renderFunc(func(state app.AppState) error {
		if state.Screen == app.ScreenSearch && len(state.Search.Results) == 1 {
			sawSearch = true
			state.Search.Results[0].ID = "renderer-corruption"
			state.Search.Results[0].Title = "Renderer Corruption"
		}
		return nil
	})
	events := []app.Event{
		app.SelectPressed{}, app.SearchOpened{}, app.TextEntered{Text: "wanted"},
		app.ItemActivated{Screen: app.ScreenSearch, Index: 0, TrackID: "wanted"},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	application := app.New(p, &library.Fake{Tracks: tracks}, storage.NewMemory(50), eventInput{events: events}, view)
	if err := application.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if !sawSearch || p.Track.ID != "wanted" {
		t.Fatalf("renderer mutation affected search activation: sawSearch=%t playerTrack=%q", sawSearch, p.Track.ID)
	}
}

func TestSearchCyrillicEditingClearAndNoMatch(t *testing.T) {
	p := player.NewFake()
	view := &recordingUI{}
	events := []app.Event{
		app.SelectPressed{}, app.SearchOpened{},
		app.TextEntered{Text: "Ёж"}, app.SearchBackspace{},
		app.SearchCleared{}, app.TextEntered{Text: "несуществующий"},
		app.SelectPressed{}, app.SelectPressed{}, app.BackPressed{},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	application := app.New(p, &library.Fake{Tracks: []music.Track{{ID: "one", Title: "Ёж"}}}, storage.NewMemory(50), eventInput{events: events}, view)
	if err := application.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() != nil {
		t.Fatal("app did not finish before the context deadline")
	}
	if p.HasTrack || p.Track.ID != "" {
		t.Fatalf("empty search result started playback: %+v", p)
	}
	wantQueries := []string{"", "Ёж", "Ё", "", "несуществующий"}
	var queries []string
	for _, state := range view.states {
		if state.Screen == app.ScreenSearch && (len(queries) == 0 || queries[len(queries)-1] != state.Search.Query) {
			queries = append(queries, state.Search.Query)
		}
	}
	if !reflect.DeepEqual(queries, wantQueries) {
		t.Fatalf("rendered search query transitions = %q, want %q", queries, wantQueries)
	}
	last := view.states[len(view.states)-1]
	if last.Screen != app.ScreenTracks || last.Search.Editing {
		t.Fatalf("Back did not leave search editing: %+v", last)
	}
}

func TestSearchQueryIsSessionOnlyAcrossAppRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	firstView := &recordingUI{}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	first := app.New(player.NewFake(), library.NewFake(), storage.NewFile(path), eventInput{events: []app.Event{
		app.SelectPressed{}, app.SearchOpened{}, app.TextEntered{Text: "temporary query"}, app.BackPressed{},
	}}, firstView)
	if err := first.Run(ctx); err != nil {
		t.Fatal(err)
	}
	saved, err := storage.NewFile(path).LoadSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !saved.Equal(app.DefaultSettings()) {
		t.Fatalf("session search changed persisted settings: %+v", saved)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("search-only session wrote settings to disk: stat error=%v", err)
	}

	secondView := &recordingUI{}
	second := app.New(player.NewFake(), library.NewFake(), storage.NewFile(path), eventInput{}, secondView)
	if err := second.Run(ctx); err != nil {
		t.Fatal(err)
	}
	for _, state := range secondView.states {
		if state.Search.Query != "" {
			t.Fatalf("search query survived an app restart: %q", state.Search.Query)
		}
	}
}

func TestPrintableQOutsideSearchStillQuits(t *testing.T) {
	view := &recordingUI{}
	p := player.NewFake()
	events := []app.Event{
		app.SelectPressed{},
		app.TextEntered{Text: "q", Shortcut: app.QuitRequested{}},
		app.VolumeChanged{Delta: 10},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	application := app.New(p, library.NewFake(), storage.NewMemory(50), eventInput{events: events}, view)
	if err := application.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if p.HasTrack || len(view.states) == 0 || view.states[len(view.states)-1].Settings.Volume != 50 {
		t.Fatalf("printable q outside search did not quit before later input: track=%+v states=%+v", p.Track, view.states)
	}
}
