package app_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/library"
	"github.com/OpeniPod/OpeniPod/internal/music"
	"github.com/OpeniPod/OpeniPod/internal/player"
	"github.com/OpeniPod/OpeniPod/internal/storage"
)

func waitForPlaybackState(ctx context.Context, states <-chan app.AppState, match func(app.AppState) bool) error {
	for {
		select {
		case s := <-states:
			if match(s) {
				return nil
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func TestLastTrackAndPositionPersistAcrossRestarts(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	lib := library.NewFake()
	store := storage.NewFile(filepath.Join(t.TempDir(), "settings.json"))
	want := lib.Tracks[0]
	const position = 15 * time.Second
	states := make(chan app.AppState, 32)
	ui := renderFunc(func(s app.AppState) error { states <- s; return nil })
	input := inputFunc(func(ctx context.Context, out chan<- app.Event) error {
		if err := (eventInput{events: []app.Event{app.SelectPressed{}, app.SelectPressed{}}}).Run(ctx, out); err != nil {
			return err
		}
		if err := waitForPlaybackState(ctx, states, func(s app.AppState) bool {
			return s.Player.Status == app.StatusPlaying && s.Player.Track.ID == want.ID
		}); err != nil {
			return err
		}
		if err := (eventInput{events: []app.Event{app.SeekBy{Delta: position}}}).Run(ctx, out); err != nil {
			return err
		}
		if err := waitForPlaybackState(ctx, states, func(s app.AppState) bool {
			return s.Player.Position == position && s.Settings.LastPosition == position
		}); err != nil {
			return err
		}
		return (eventInput{events: []app.Event{app.QuitRequested{}}}).Run(ctx, out)
	})
	if err := app.New(player.NewFake(), lib, store, input, ui).Run(ctx); err != nil {
		t.Fatal(err)
	}
	saved, err := store.LoadSettings(ctx)
	if err != nil || saved.LastTrackID != want.ID || saved.LastPosition != position {
		t.Fatalf("saved = %+v, %v", saved, err)
	}

	restoredPlayer := player.NewFake()
	view := &recordingUI{}
	if err := app.New(restoredPlayer, lib, store, eventInput{}, view).Run(ctx); err != nil {
		t.Fatal(err)
	}
	if !restoredPlayer.Paused || restoredPlayer.Playing || restoredPlayer.Track.ID != want.ID || restoredPlayer.Position != position {
		t.Fatalf("restored player = %+v", restoredPlayer)
	}
	s := view.states[len(view.states)-1]
	if s.Screen != app.ScreenHome || s.Navigation.HomeIndex != app.HomeContinueListening || !s.CanContinueListening() || !s.Player.HasTrack || s.Player.Status != app.StatusPaused || s.Player.Position != position {
		t.Fatalf("restored state = %+v", s)
	}

	// A user action, not startup, resumes at the restored position.
	resumedPlayer := player.NewFake()
	resumedView := &recordingUI{}
	if err := app.New(resumedPlayer, lib, store, eventInput{events: []app.Event{app.SelectPressed{}}}, resumedView).Run(ctx); err != nil {
		t.Fatal(err)
	}
	if !resumedPlayer.Playing || resumedPlayer.Position != position || resumedView.states[len(resumedView.states)-1].Screen != app.ScreenNowPlaying {
		t.Fatalf("resumed player = %+v", resumedPlayer)
	}
}

type missingRestorePlayer struct{ *player.Fake }

func (p missingRestorePlayer) RestorePaused(context.Context, music.Track, time.Duration) (music.Track, time.Duration, error) {
	return music.Track{}, 0, os.ErrNotExist
}

func TestMissingSavedTrackDoesNotPreventPlayback(t *testing.T) {
	for _, staleIndex := range []bool{false, true} {
		name := "removed from library"
		if staleIndex {
			name = "missing file in cached index"
		}
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			lib := library.NewFake()
			store := storage.NewMemory(50)
			settings := app.DefaultSettings()
			settings.LastTrackID = "removed-track"
			settings.LastPosition = 15 * time.Second
			var adapter app.Player = player.NewFake()
			if staleIndex {
				settings.LastTrackID = lib.Tracks[1].ID
				adapter = missingRestorePlayer{player.NewFake()}
			}
			if err := store.SaveSettings(ctx, settings); err != nil {
				t.Fatal(err)
			}
			view := &recordingUI{}
			if err := app.New(adapter, lib, store, eventInput{}, view).Run(ctx); err != nil {
				t.Fatal(err)
			}
			s := view.states[len(view.states)-1]
			if s.Screen != app.ScreenHome || s.CanContinueListening() || s.Player.HasTrack || s.Error == "" || s.Settings.LastTrackID != "" || s.Settings.LastPosition != 0 {
				t.Fatalf("invalid restore state = %+v", s)
			}
			saved, err := store.LoadSettings(ctx)
			if err != nil || saved.LastTrackID != "" || saved.LastPosition != 0 {
				t.Fatalf("stale playback record persisted: %+v, %v", saved, err)
			}
			next := player.NewFake()
			if err := app.New(next, lib, store, eventInput{events: []app.Event{app.SelectPressed{}, app.SelectPressed{}}}, silentUI{}).Run(ctx); err != nil {
				t.Fatal(err)
			}
			if !next.Playing || next.Track.ID != lib.Tracks[0].ID {
				t.Fatalf("could not select another track: %+v", next)
			}
		})
	}
}
