package app_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/library"
	"github.com/OpeniPod/OpeniPod/internal/music"
	"github.com/OpeniPod/OpeniPod/internal/player"
	"github.com/OpeniPod/OpeniPod/internal/storage"
)

type scriptedInput struct {
	playing            <-chan struct{}
	eventsAfterPlaying []app.Event
}

func (s scriptedInput) Run(ctx context.Context, events chan<- app.Event) error {
	for _, event := range []app.Event{
		app.SelectPressed{},
		app.Scroll{Delta: 1},
		app.SelectPressed{},
	} {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case events <- event:
		}
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-s.playing:
	}
	for _, event := range s.eventsAfterPlaying {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case events <- event:
		}
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case events <- app.QuitRequested{}:
		return nil
	}
}

type observingUI struct {
	playing chan struct{}
	seen    bool
}

type waitingInput struct{ started chan<- struct{} }

func (w waitingInput) Run(ctx context.Context, _ chan<- app.Event) error {
	close(w.started)
	<-ctx.Done()
	return ctx.Err()
}

type closeTrackingPlayer struct {
	app.Player
	closeCalls int
}

func (p *closeTrackingPlayer) Close() error {
	p.closeCalls++
	return nil
}

type silentUI struct{}

func (silentUI) Render(app.AppState) error { return nil }

func TestSettingsPersistAcrossAppRestarts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	firstPlayer := player.NewFake()
	first := app.New(firstPlayer, library.NewFake(), storage.NewFile(path), eventInput{
		events: []app.Event{app.VolumeChanged{Delta: 20}, app.RepeatChanged{Mode: app.RepeatAll}, app.ShuffleChanged{Enabled: true}, app.QuitRequested{}},
	}, silentUI{})
	if err := first.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if firstPlayer.Volume != 70 {
		t.Fatalf("first volume = %d, want 70", firstPlayer.Volume)
	}
	secondPlayer := player.NewFake()
	view := &recordingUI{}
	second := app.New(secondPlayer, library.NewFake(), storage.NewFile(path), eventInput{
		events: []app.Event{app.QuitRequested{}},
	}, view)
	if err := second.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if secondPlayer.Volume != 70 {
		t.Fatalf("restored volume = %d, want 70", secondPlayer.Volume)
	}
	if got := view.states[len(view.states)-1].Settings; got.Repeat != app.RepeatAll || !got.Shuffle {
		t.Fatalf("restored modes = %+v", got)
	}
}

func (u *observingUI) Render(state app.AppState) error {
	if state.Screen == app.ScreenNowPlaying && state.Player.Status == app.StatusPlaying &&
		state.Player.Track.Title == "Digital Love" && !u.seen {
		u.seen = true
		close(u.playing)
	}
	return nil
}

func TestKeyboardStyleEventsReachPlayerAndUI(t *testing.T) {
	ui := &observingUI{playing: make(chan struct{})}
	fakePlayer := player.NewFake()
	application := app.New(fakePlayer, library.NewFake(), storage.NewMemory(50), scriptedInput{playing: ui.playing}, ui)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := application.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if !ui.seen || fakePlayer.Track.Title != "Digital Love" || !fakePlayer.Playing {
		t.Fatalf("flow incomplete: UI saw playing=%t, player track=%q, player playing=%t", ui.seen, fakePlayer.Track.Title, fakePlayer.Playing)
	}
}

func TestSeekEventReachesPlayer(t *testing.T) {
	ui := &observingUI{playing: make(chan struct{})}
	fakePlayer := player.NewFake()
	application := app.New(fakePlayer, library.NewFake(), storage.NewMemory(50), scriptedInput{
		playing:            ui.playing,
		eventsAfterPlaying: []app.Event{app.SeekBy{Delta: app.SeekStep}},
	}, ui)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := application.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if fakePlayer.Track.Title != "Digital Love" || fakePlayer.Position != app.SeekStep {
		t.Fatalf("seek result = track %q at %s, want Digital Love at %s",
			fakePlayer.Track.Title, fakePlayer.Position, app.SeekStep)
	}
}

func TestRunWaitsForInputShutdown(t *testing.T) {
	started := make(chan struct{})
	trackedPlayer := &closeTrackingPlayer{Player: player.NewFake()}
	application := app.New(trackedPlayer, library.NewFake(), storage.NewMemory(50), waitingInput{started}, silentUI{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- application.Run(ctx) }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("input did not start")
	}
	cancel()
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("App did not stop after cancellation")
	}
	if trackedPlayer.closeCalls != 1 {
		t.Fatalf("player Close called %d times, want once", trackedPlayer.closeCalls)
	}
}

func TestRunDrainsEventsWhenInputEnds(t *testing.T) {
	ui := &observingUI{playing: make(chan struct{})}
	fakePlayer := player.NewFake()
	application := app.New(fakePlayer, library.NewFake(), storage.NewMemory(50), eventInput{events: []app.Event{
		app.SelectPressed{}, app.Scroll{Delta: 1}, app.SelectPressed{},
	}}, ui)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := application.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if !ui.seen || fakePlayer.Track.Title != "Digital Love" {
		t.Fatalf("events were lost at input EOF: UI saw playing=%t, player track=%q", ui.seen, fakePlayer.Track.Title)
	}
}

type recordingUI struct{ states []app.AppState }

func (u *recordingUI) Render(state app.AppState) error {
	u.states = append(u.states, state)
	return nil
}

type refreshTestLibrary struct {
	load    func(context.Context) ([]music.Track, error)
	refresh func(context.Context) ([]music.Track, error)
}

func (l refreshTestLibrary) Load(ctx context.Context) ([]music.Track, error) {
	return l.load(ctx)
}

func (l refreshTestLibrary) Refresh(ctx context.Context) ([]music.Track, error) {
	return l.refresh(ctx)
}

func TestUpdateLibraryMenuRunsRefresh(t *testing.T) {
	for _, tc := range []struct {
		name       string
		loadErr    error
		refreshErr error
		tracks     []music.Track
		wantID     music.TrackID
		wantError  string
	}{
		{name: "success", tracks: []music.Track{{ID: "new"}}, wantID: "new"},
		{name: "empty library"},
		{name: "failure preserves tracks", refreshErr: errors.New("scan failed"), wantID: "old", wantError: "update library: scan failed"},
		{name: "recovers from startup failure", loadErr: errors.New("bad index"), tracks: []music.Track{{ID: "recovered"}}, wantID: "recovered"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ui := &recordingUI{}
			loads, refreshes := 0, 0
			lib := refreshTestLibrary{
				load: func(context.Context) ([]music.Track, error) {
					loads++
					if tc.loadErr != nil {
						return nil, tc.loadErr
					}
					return []music.Track{{ID: "old"}}, nil
				},
				refresh: func(context.Context) ([]music.Track, error) {
					refreshes++
					return tc.tracks, tc.refreshErr
				},
			}
			application := app.New(player.NewFake(), lib, storage.NewMemory(50), eventInput{events: []app.Event{
				app.Scroll{Delta: app.HomeSettings}, app.SelectPressed{}, app.SelectPressed{},
			}}, ui)
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if err := application.Run(ctx); err != nil {
				t.Fatal(err)
			}
			if loads != 1 || refreshes != 1 {
				t.Fatalf("load calls = %d, refresh calls = %d, want 1 each", loads, refreshes)
			}
			if ctx.Err() != nil {
				t.Fatal("timed out waiting for refresh")
			}
			seenBusy := false
			for _, state := range ui.states {
				seenBusy = seenBusy || state.Library.Refreshing
			}
			state := ui.states[len(ui.states)-1]
			if !seenBusy || state.Library.Refreshing {
				t.Fatalf("refresh status missing or not cleared: busy seen=%t, final=%t", seenBusy, state.Library.Refreshing)
			}
			if state.Error != tc.wantError {
				t.Fatalf("refresh result state = %+v", state)
			}
			if tc.wantID == "" {
				if len(state.Library.Tracks) != 0 {
					t.Fatalf("tracks = %+v, want empty library", state.Library.Tracks)
				}
			} else if len(state.Library.Tracks) != 1 || state.Library.Tracks[0].ID != tc.wantID {
				t.Fatalf("tracks = %+v, want track %q", state.Library.Tracks, tc.wantID)
			}
		})
	}
}

func TestUpdateLibraryCancellationStopsApp(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	refreshed := false
	lib := refreshTestLibrary{
		load: func(context.Context) ([]music.Track, error) { return nil, nil },
		refresh: func(refreshCtx context.Context) ([]music.Track, error) {
			refreshed = true
			cancel()
			return nil, refreshCtx.Err()
		},
	}
	ui := &recordingUI{}
	application := app.New(player.NewFake(), lib, storage.NewMemory(50), eventInput{events: []app.Event{
		app.Scroll{Delta: app.HomeSettings}, app.SelectPressed{}, app.SelectPressed{},
	}}, ui)
	if err := application.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if !refreshed {
		t.Fatal("refresh was not requested")
	}
	for _, state := range ui.states {
		if strings.Contains(state.Error, "context canceled") {
			t.Fatalf("cancellation shown as library error: %q", state.Error)
		}
	}
}

func TestLibraryRefreshKeepsControlsResponsive(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	oldTrack := music.Track{ID: "old", Title: "Old"}
	newTrack := music.Track{ID: "new", Title: "New"}
	release := make(chan struct{})
	var refreshes atomic.Int32
	lib := refreshTestLibrary{
		load: func(context.Context) ([]music.Track, error) {
			return []music.Track{oldTrack}, nil
		},
		refresh: func(ctx context.Context) ([]music.Track, error) {
			refreshes.Add(1)
			select {
			case <-release:
				return []music.Track{newTrack}, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		},
	}
	states := make(chan app.AppState, 32)
	ui := renderFunc(func(s app.AppState) error {
		states <- s
		return nil
	})
	input := inputFunc(func(ctx context.Context, events chan<- app.Event) error {
		send := func(list ...app.Event) error {
			return (eventInput{events: list}).Run(ctx, events)
		}
		wait := func(match func(app.AppState) bool) (app.AppState, error) {
			for {
				select {
				case s := <-states:
					if match(s) {
						return s, nil
					}
				case <-ctx.Done():
					return app.AppState{}, ctx.Err()
				}
			}
		}
		if err := send(app.SelectPressed{}, app.SelectPressed{}); err != nil {
			return err
		}
		if _, err := wait(func(s app.AppState) bool { return s.Player.Status == app.StatusPlaying }); err != nil {
			return err
		}
		if err := send(app.BackPressed{}, app.BackPressed{}, app.Scroll{Delta: app.HomeSettings}, app.SelectPressed{}, app.SelectPressed{}); err != nil {
			return err
		}
		if _, err := wait(func(s app.AppState) bool { return s.Library.Refreshing }); err != nil {
			return err
		}
		// While the worker is blocked, repeat the refresh request and exercise
		// navigation, volume and playback. No scan result can arrive yet.
		if err := send(app.SelectPressed{}, app.BackPressed{}, app.VolumeChanged{Delta: 10}, app.PlayPausePressed{}); err != nil {
			return err
		}
		during, err := wait(func(s app.AppState) bool {
			return s.Library.Refreshing && s.Screen == app.ScreenHome &&
				s.Settings.Volume == 60 && s.Player.Status == app.StatusPaused
		})
		if err != nil {
			return err
		}
		if len(during.Library.Tracks) != 1 || during.Library.Tracks[0] != oldTrack {
			return errors.New("old library disappeared during refresh")
		}
		close(release)
		after, err := wait(func(s app.AppState) bool { return !s.Library.Refreshing })
		if err != nil {
			return err
		}
		if len(after.Library.Tracks) != 1 || after.Library.Tracks[0] != newTrack ||
			after.Player.Track != oldTrack || after.Player.Status != app.StatusPaused ||
			after.Screen != app.ScreenHome || after.Settings.Volume != 60 {
			return errors.New("refresh failed to replace library without changing playback or navigation")
		}
		return send(app.QuitRequested{})
	})
	audio := player.NewFake()
	application := app.New(audio, lib, storage.NewMemory(50), input, ui)
	if err := application.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() != nil || refreshes.Load() != 1 || !audio.Paused || audio.Volume != 60 {
		t.Fatalf("refresh/control flow incomplete: context=%v, scans=%d, paused=%t, volume=%d", ctx.Err(), refreshes.Load(), audio.Paused, audio.Volume)
	}
}

func TestQuitCancelsAndJoinsLibraryRefresh(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	started, stopped := make(chan struct{}), make(chan struct{})
	lib := refreshTestLibrary{
		load: func(context.Context) ([]music.Track, error) { return nil, nil },
		refresh: func(ctx context.Context) ([]music.Track, error) {
			close(started)
			<-ctx.Done()
			close(stopped)
			return nil, ctx.Err()
		},
	}
	input := inputFunc(func(ctx context.Context, events chan<- app.Event) error {
		if err := (eventInput{events: []app.Event{app.Scroll{Delta: app.HomeSettings}, app.SelectPressed{}, app.SelectPressed{}}}).Run(ctx, events); err != nil {
			return err
		}
		select {
		case <-started:
		case <-ctx.Done():
			return ctx.Err()
		}
		return (eventInput{events: []app.Event{app.QuitRequested{}}}).Run(ctx, events)
	})
	application := app.New(player.NewFake(), lib, storage.NewMemory(50), input, silentUI{})
	if err := application.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() != nil {
		t.Fatal("timed out quitting during refresh")
	}
	select {
	case <-stopped:
	default:
		t.Fatal("refresh worker still running after App.Run returned")
	}
}
