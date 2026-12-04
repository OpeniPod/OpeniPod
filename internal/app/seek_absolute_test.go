package app

import (
	"context"
	"fmt"
	"image"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/music"
	"github.com/OpeniPod/OpeniPod/internal/theme"
)

func TestAbsoluteSeekReducer(t *testing.T) {
	for _, status := range []PlaybackStatus{StatusPlaying, StatusPaused} {
		for _, tc := range []struct {
			fraction       int
			duration, want time.Duration
		}{
			{0, 100 * time.Second, 0},
			{2500, 100 * time.Second, 25 * time.Second},
			{10000, 100 * time.Second, 100 * time.Second},
			{10000, time.Duration(1<<63 - 1), time.Duration(1<<63 - 1)},
			{5000, time.Duration(1<<63 - 1), time.Duration(1<<62 - 1)},
		} {
			s := AppState{Screen: ScreenNowPlaying, Player: PlayerState{Track: music.Track{ID: "current", Duration: tc.duration}, HasTrack: true, Status: status, Position: time.Second}}
			got, cmd := Reduce(s, SeekTo{TrackID: "current", Fraction: tc.fraction})
			if len(cmd) != 1 || cmd[0] != (seekAbsolute{trackID: "current", position: tc.want}) || got.Player != s.Player {
				t.Fatalf("status %v fraction %d duration %v: got %v commands %v", status, tc.fraction, tc.duration, got.Player, cmd)
			}
		}
	}
}
func TestAbsoluteSeekRejectsStaleAndInvalid(t *testing.T) {
	base := AppState{Screen: ScreenNowPlaying, Player: PlayerState{HasTrack: true, Status: StatusPlaying, Track: music.Track{ID: "current", Duration: time.Minute}}}
	for _, event := range []SeekTo{{TrackID: "old", Fraction: 5000}, {Fraction: 5000}, {TrackID: "current", Fraction: -1}, {TrackID: "current", Fraction: 10001}} {
		if _, cmd := Reduce(base, event); len(cmd) != 0 {
			t.Fatalf("accepted invalid event %+v", event)
		}
	}
	for _, mutate := range []func(*AppState){
		func(s *AppState) { s.Screen = ScreenHome },
		func(s *AppState) { s.Player.HasTrack = false },
		func(s *AppState) { s.Player.Status = StatusStarting },
		func(s *AppState) { s.Player.Status = StatusStopped },
		func(s *AppState) { s.Player.Track.Duration = 0 },
	} {
		s := base
		mutate(&s)
		if _, cmd := Reduce(s, SeekTo{TrackID: "current", Fraction: 5000}); len(cmd) != 0 {
			t.Fatalf("accepted invalid state %+v", s)
		}
	}
}
func TestCurrentArtworkLoadsForMiniPlayerAcrossThemes(t *testing.T) {
	cover := image.NewRGBA(image.Rect(0, 0, 2, 2))
	calls := 0
	a := &App{state: AppState{
		Player: PlayerState{HasTrack: true, Track: music.Track{ID: "one"}},
	}, loadArtwork: func(context.Context, music.Track) image.Image { calls++; return cover }}
	a.updateArtwork(context.Background())
	a.updateArtwork(context.Background())
	if calls != 0 || a.state.Artwork != nil {
		t.Fatal("vinyl theme loaded a Now Playing cover synchronously")
	}
	coverTheme := theme.Default()
	coverTheme.NowPlaying.Artwork = "cover"
	a.state.ThemesEnabled = true
	a.state.Themes = []theme.Entry{{ID: "cover", Theme: coverTheme}}
	a.state.Settings.ThemeID = "cover"
	a.updateArtwork(context.Background())
	a.updateArtwork(context.Background())
	if calls != 1 || a.state.Artwork != cover {
		t.Fatalf("cover-theme artwork calls=%d image=%v", calls, a.state.Artwork)
	}
	a.state.Player.Track.ID = "two"
	a.updateArtwork(context.Background())
	if calls != 2 {
		t.Fatalf("new track calls=%d", calls)
	}
}

func TestTrackArtworkLoadsAsynchronouslyForBoundedWindow(t *testing.T) {
	const trackCount = 20
	tracks := make([]music.Track, trackCount)
	for i := range tracks {
		tracks[i] = music.Track{ID: music.TrackID(fmt.Sprintf("track-%d", i))}
	}
	cover := image.NewRGBA(image.Rect(0, 0, 2, 2))
	a := &App{
		state:         AppState{Screen: ScreenTracks, Library: LibraryState{Tracks: tracks}},
		workerResults: make(chan Event, 16),
		loadArtwork: func(context.Context, music.Track) image.Image {
			return cover
		},
	}
	a.requestTrackArtwork(context.Background())
	for i := 0; i < 14; i++ {
		select {
		case event := <-a.workerResults:
			if err := a.update(context.Background(), event); err != nil {
				t.Fatal(err)
			}
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for track artwork")
		}
	}
	select {
	case event := <-a.workerResults:
		if _, ok := event.(TrackArtworkBatchFinished); !ok {
			t.Fatalf("batch completion event = %T, want TrackArtworkBatchFinished", event)
		}
		if err := a.update(context.Background(), event); err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for artwork batch completion")
	}
	a.backgroundWorkers.Wait()
	if a.trackArtworkRunning || len(a.trackArtworkPending) != 0 {
		t.Fatal("artwork worker remained pending after completion")
	}
	if len(a.state.Library.Artwork) != 14 {
		t.Fatalf("cached %d thumbnails, want the bounded 14-track window", len(a.state.Library.Artwork))
	}
	if a.state.Library.Artwork["track-13"] != cover || a.state.Library.Artwork["track-14"] != nil {
		t.Fatal("artwork cache does not match the requested window")
	}
}
