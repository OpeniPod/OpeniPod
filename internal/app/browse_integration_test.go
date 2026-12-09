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

func TestArtistAlbumSelectionReachesPlayer(t *testing.T) {
	tracks := []music.Track{
		{ID: "outside", Title: "Outside", Artist: "Other", Album: "Other"},
		{ID: "second", Title: "Вторая", Artist: "Кино", Album: "Ночь", TrackNum: 2},
		{ID: "first", Title: "Первая", Artist: "Кино", Album: "Ночь", TrackNum: 1},
	}
	key := app.AlbumKey{Artist: "кино", Title: "ночь"}
	view := &recordingUI{}
	fake := player.NewFake()
	input := eventInput{events: []app.Event{
		app.ItemActivated{Screen: app.ScreenHome, Index: app.HomeArtists},
		app.BrowseItemActivated{Screen: app.ScreenArtists, Index: 1, ArtistKey: "кино"},
		app.BrowseItemActivated{Screen: app.ScreenAlbums, Index: 0, AlbumKey: key},
		app.BrowseItemActivated{Screen: app.ScreenAlbumTracks, Index: 0, AlbumKey: key, TrackID: "first"},
		app.NextPressed{}, app.NextPressed{}, app.BackPressed{},
	}}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	application := app.New(fake, &library.Fake{Tracks: tracks}, storage.NewMemory(50), input, view)
	if err := application.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() != nil || !fake.Playing || fake.Track.ID != "first" {
		t.Fatalf("album selection/navigation did not reach player: ctx=%v player=%+v", ctx.Err(), fake)
	}
	last := view.states[len(view.states)-1]
	if last.Screen != app.ScreenAlbumTracks || len(last.Library.Tracks) != len(tracks) {
		t.Fatalf("album playback changed source library or lost browsing: %+v", last)
	}
}

func TestBrowsingIsSessionOnlyAndDoesNotSaveSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	view := &recordingUI{}
	application := app.New(player.NewFake(), library.NewFake(), storage.NewFile(path), eventInput{events: []app.Event{
		app.ItemActivated{Screen: app.ScreenHome, Index: app.HomeArtists},
		app.SelectPressed{}, app.SelectPressed{}, app.Scroll{Delta: 1},
	}}, view)
	if err := application.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() != nil {
		t.Fatal("browsing did not finish before context deadline")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("browsing alone wrote settings: %v", err)
	}
	secondView := &recordingUI{}
	restarted := app.New(player.NewFake(), library.NewFake(), storage.NewFile(path), eventInput{}, secondView)
	if err := restarted.Run(ctx); err != nil {
		t.Fatal(err)
	}
	last := secondView.states[len(secondView.states)-1]
	if last.Screen != app.ScreenHome || last.Browse.FromArtist || last.Browse.ArtistKey != "" || last.Browse.AlbumKey != (app.AlbumKey{}) {
		t.Fatalf("browsing selection survived restart: %+v", last.Browse)
	}
}
