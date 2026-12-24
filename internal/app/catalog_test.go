package app

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/music"
)

type testCatalog struct{}

func (testCatalog) Search(_ context.Context, q string) ([]music.Track, error) {
	return []music.Track{{ID: "remote", Title: q}}, nil
}
func (testCatalog) Download(_ context.Context, t music.Track) error {
	if t.ID != "remote" {
		return os.ErrInvalid
	}
	return nil
}

func TestCatalogRequiresExplicitQueryAndDownload(t *testing.T) {
	a := &App{workerResults: make(chan Event, 1)}
	WithCatalog(testCatalog{})(a)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer a.backgroundWorkers.Wait()
	defer cancel()
	run := func(s AppState, cmds []command) (AppState, []command) {
		t.Helper()
		if len(cmds) != 1 {
			t.Fatalf("commands: %v", cmds)
		}
		if err := a.execute(ctx, cmds[0]); err != nil {
			t.Fatal(err)
		}
		select {
		case event := <-a.workerResults:
			return Reduce(s, event)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		return s, nil
	}
	s := a.state
	s.Screen = ScreenTracks
	s, _ = Reduce(s, SearchOpened{})
	s, cmds := Reduce(s, TextEntered{Text: "piano"})
	if len(cmds) != 0 {
		t.Fatal("typing sent a query")
	}
	if _, cmds = Reduce(s, CatalogRequested{Query: "old"}); len(cmds) != 0 {
		t.Fatal("stale query")
	}
	s, cmds = Reduce(s, CatalogRequested{Query: "piano"})
	if !s.Search.Busy() || s.Search.Editing {
		t.Fatal("missing search progress")
	}
	s, cmds = run(s, cmds)
	if len(cmds) != 0 || len(s.Search.Results) != 1 || s.Search.Results[0].Title != "piano" || s.Player.HasTrack {
		t.Fatalf("search: %+v", s.Search)
	}
	for _, e := range []Event{DownloadRequested{TrackID: "other"}, ItemActivated{Screen: ScreenSearch, TrackID: "remote"}} {
		if _, c := Reduce(s, e); len(c) != 0 {
			t.Fatal("stale or local activation downloaded music")
		}
	}
	s, cmds = Reduce(s, DownloadRequested{TrackID: "remote"})
	if _, c := Reduce(s, DownloadRequested{TrackID: "remote"}); len(c) != 0 {
		t.Fatal("duplicate download")
	}
	s, cmds = run(s, cmds)
	if !s.Library.Refreshing || len(cmds) != 1 || cmds[0] != (refreshLibrary{}) {
		t.Fatal("missing refresh")
	}
	s, _ = Reduce(s, LibraryLoaded{Tracks: []music.Track{{ID: "local", Title: "piano"}}})
	if s.Search.Results[0].ID != "remote" {
		t.Fatal("refresh replaced online results")
	}
	s, _ = Reduce(s, LocalRequested{})
	if s.Search.Online || len(s.Search.Results) != 1 || s.Search.Results[0].ID != "local" {
		t.Fatalf("local results: %+v", s.Search)
	}
}

func TestCatalogLateResponseAndFailedDownload(t *testing.T) {
	s := AppState{Screen: ScreenSearch, Search: SearchState{CatalogEnabled: true, Query: "first"}}
	s, cmds := Reduce(s, CatalogRequested{Query: "first"})
	s, _ = Reduce(s, SearchCleared{})
	s, _ = Reduce(s, catalogResult{job: cmds[0].(catalogJob), tracks: []music.Track{{ID: "old"}}})
	if s.Search.Busy() || s.Search.Online || len(s.Search.Results) > 0 {
		t.Fatal("accepted stale response")
	}
	s, cmds = Reduce(s, catalogResult{job: catalogJob{track: music.Track{ID: "song"}}, err: os.ErrExist})
	if len(cmds) != 0 || s.Search.Message != "Already downloaded" || s.Library.Refreshing {
		t.Fatal("duplicate started refresh")
	}
}

type waitingCatalog struct{ testCatalog }

func (waitingCatalog) Search(ctx context.Context, _ string) ([]music.Track, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestLeavingCatalogCancelsSearchWithoutBlockingRefresh(t *testing.T) {
	a := New(nil, nil, nil, nil, nil, WithCatalog(waitingCatalog{}))
	a.workerResults = make(chan Event, 1)
	a.state.Screen = ScreenSearch
	a.state.Search.Query = "piano"
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer a.backgroundWorkers.Wait()
	defer cancel()
	for _, e := range []Event{CatalogRequested{Query: "piano"}, BackPressed{}} {
		if err := a.process(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	s := a.state
	s.Screen = ScreenSettings
	s.Navigation.SettingsIndex = SettingsUpdateLibrary
	if next, _ := Reduce(s, SelectPressed{}); !next.Library.Refreshing {
		t.Fatal("cancelled search blocked local refresh")
	}
	select {
	case event := <-a.workerResults:
		if err := a.process(ctx, event); err != nil {
			t.Fatal(err)
		}
		if a.state.Search.Busy() || a.state.Search.Message != "" {
			t.Fatal("cancelled search changed local results")
		}
	case <-ctx.Done():
		t.Fatal("leaving online search did not cancel the request")
	}
}

func TestMetadataOnlyCannotDownload(t *testing.T) {
	s := AppState{Screen: ScreenSearch, Search: SearchState{Online: true,
		Results: []music.Track{{ID: "item", MetadataOnly: true}}}}
	for _, event := range []Event{SelectPressed{}, DownloadRequested{TrackID: "item"}} {
		if next, cmds := Reduce(s, event); next.Search.Busy() || len(cmds) != 0 {
			t.Fatal("metadata-only result triggered a download")
		}
	}
}
