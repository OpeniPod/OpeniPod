package app_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/library"
	"github.com/OpeniPod/OpeniPod/internal/player"
	"github.com/OpeniPod/OpeniPod/internal/storage"
)

func TestLikesPersistAndRestoreTheirPlaybackSource(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	lib := library.NewFake()
	store := storage.NewFile(filepath.Join(t.TempDir(), "settings.json"))
	first, second := lib.Tracks[0].ID, lib.Tracks[2].ID
	states := make(chan app.AppState, 16)
	view := renderFunc(func(s app.AppState) error { states <- s; return nil })
	input := inputFunc(func(ctx context.Context, out chan<- app.Event) error {
		events := eventInput{events: []app.Event{
			app.TrackLikeChanged{TrackID: first, Liked: true},
			app.TrackLikeChanged{TrackID: second, Liked: true},
			app.PlayLikes{TrackID: first},
		}}
		if err := events.Run(ctx, out); err != nil {
			return err
		}
		if err := waitForPlaybackState(ctx, states, func(s app.AppState) bool {
			return s.PlaybackSource == app.PlaybackLikes && s.Player.Status == app.StatusPlaying
		}); err != nil {
			return err
		}
		return (eventInput{events: []app.Event{app.QuitRequested{}}}).Run(ctx, out)
	})
	if err := app.New(player.NewFake(), lib, store, input, view).Run(ctx); err != nil {
		t.Fatal(err)
	}
	saved, err := store.LoadSettings(ctx)
	if err != nil || len(saved.LikedTrackIDs) != 2 || saved.LastPlaybackSource != app.PlaybackLikes || saved.LastTrackID != first {
		t.Fatalf("saved Likes settings = %+v, %v", saved, err)
	}

	queue := &recordingUI{}
	events := eventInput{events: []app.Event{app.NextPressed{}}}
	if err := app.New(player.NewFake(), lib, store, events, queue).Run(ctx); err != nil {
		t.Fatal(err)
	}
	restored, next := false, false
	for _, state := range queue.states {
		if state.PlaybackSource == app.PlaybackLikes && state.IsLiked(first) && state.IsLiked(second) {
			restored = restored || (state.Player.Status == app.StatusPaused && state.Player.Track.ID == first)
			next = next || (state.Player.Status == app.StatusPlaying && state.Player.Track.ID == second)
		}
	}
	if !restored || !next {
		t.Fatalf("Likes queue did not survive restart: restored=%v next=%v", restored, next)
	}

	events = eventInput{events: []app.Event{app.TrackLikeChanged{TrackID: second}, app.QuitRequested{}}}
	if err := app.New(player.NewFake(), lib, store, events, &recordingUI{}).Run(ctx); err != nil {
		t.Fatal(err)
	}
	saved, err = store.LoadSettings(ctx)
	if err != nil || len(saved.LikedTrackIDs) != 1 || saved.LikedTrackIDs[0] != first {
		t.Fatalf("like removal did not survive restart: %+v, %v", saved, err)
	}
}
