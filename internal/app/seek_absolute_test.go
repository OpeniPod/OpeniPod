package app

import (
	"context"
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
		func(s *AppState) { s.Screen = ScreenSettings },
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
func TestDefaultCoverArtworkLoading(t *testing.T) {
	cover := image.NewRGBA(image.Rect(0, 0, 2, 2))
	calls := 0
	a := &App{state: AppState{ThemesEnabled: true, Player: PlayerState{HasTrack: true, Track: music.Track{ID: "one"}}}, loadArtwork: func(context.Context, music.Track) image.Image { calls++; return cover }}
	a.updateArtwork(context.Background())
	a.updateArtwork(context.Background())
	if calls != 1 || a.state.Artwork != cover {
		t.Fatalf("default artwork calls=%d image=%v", calls, a.state.Artwork)
	}
	a.state.Player.Track.ID = "two"
	a.updateArtwork(context.Background())
	if calls != 2 {
		t.Fatalf("new track calls=%d", calls)
	}
	vinyl := theme.Default()
	vinyl.NowPlaying.Artwork = "vinyl"
	a.state.Themes = []theme.Entry{{ID: "vinyl", Theme: vinyl}}
	a.state.Settings.ThemeID = "vinyl"
	a.updateArtwork(context.Background())
	if a.state.Artwork != nil || calls != 2 {
		t.Fatal("vinyl loaded cover")
	}
	a.state.Settings.ThemeID = ""
	a.updateArtwork(context.Background())
	if a.state.Artwork != cover || calls != 3 {
		t.Fatal("return to default did not reload cover")
	}
	a.state.ThemesEnabled = false
	a.updateArtwork(context.Background())
	if a.state.Artwork != cover || calls != 3 {
		t.Fatal("default cover lost when catalog disabled")
	}
}

func TestTrackArtworkIncludesScrolledViewport(t *testing.T) {
	tracks := make([]music.Track, 53)
	for i := range tracks {
		tracks[i] = music.Track{ID: music.TrackID(fmt.Sprint(i))}
	}
	a := &App{
		state: AppState{Screen: ScreenTracks, Library: LibraryState{Tracks: tracks},
			Navigation: NavigationState{TrackIndex: 20, TrackScrollOffset: 20}},
		workerResults: make(chan Event, 16),
		loadArtwork:   func(context.Context, music.Track) image.Image { return image.NewRGBA(image.Rect(0, 0, 2, 2)) },
	}
	a.requestTrackArtwork(context.Background())
	a.backgroundWorkers.Wait()
	loaded := make(map[music.TrackID]bool)
	for len(a.workerResults) > 0 {
		if event, ok := (<-a.workerResults).(TrackArtworkLoaded); ok {
			loaded[event.TrackID] = true
		}
	}
	for _, track := range tracks[20:32] {
		if !loaded[track.ID] {
			t.Fatalf("visible track %s had no thumbnail request", track.ID)
		}
	}
	if len(loaded) > 14 {
		t.Fatal("scrolling removed thumbnail cache bound")
	}
}
