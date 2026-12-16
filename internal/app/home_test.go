package app

import (
	"reflect"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/music"
)

func TestHomeNavigationPreservesPlayback(t *testing.T) {
	base := AppState{Screen: ScreenHome, Settings: DefaultSettings(),
		Player: PlayerState{HasTrack: true, Status: StatusPlaying, Position: 15 * time.Second,
			Track: music.Track{ID: "current"}}}
	for _, tc := range []struct {
		index int
		want  Screen
	}{{HomeLibrary, ScreenTracks}, {HomeArtists, ScreenArtists}, {HomeAlbums, ScreenAlbums},
		{HomeFavorites, ScreenFavorites}, {HomeSettings, ScreenSettings}} {
		s, cmd := Reduce(base, ItemActivated{Screen: ScreenHome, Index: tc.index})
		if s.Screen != tc.want || s.Player != base.Player || !s.Settings.Equal(base.Settings) || len(cmd) != 0 {
			t.Fatalf("Home row %d: state=%+v commands=%v", tc.index, s, cmd)
		}
		s, cmd = Reduce(s, BackPressed{})
		if s.Screen != ScreenHome || s.Player != base.Player || len(cmd) != 0 {
			t.Fatal("Back from Home destination interrupted playback")
		}
	}
}

func TestHomeHeroOpensLibraryCurrentTrackOrContinues(t *testing.T) {
	if got, _ := Reduce(AppState{Screen: ScreenHome}, HomeHeroActivated{}); got.Screen != ScreenTracks {
		t.Fatalf("empty Home hero led to %v, want Tracks", got.Screen)
	}
	track := music.Track{ID: "current"}
	playing := AppState{Screen: ScreenHome, Player: PlayerState{Track: track, HasTrack: true, Status: StatusPlaying}}
	if got, _ := Reduce(playing, HomeHeroActivated{TrackID: track.ID}); got.Screen != ScreenNowPlaying || got.nowPlayingReturn != ScreenHome {
		t.Fatalf("active Home hero did not open Now Playing: %+v", got)
	}
	continued, _ := Reduce(AppState{Screen: ScreenHome, Library: LibraryState{Tracks: []music.Track{track}}}, PlaybackRestored{Track: track})
	got, commands := Reduce(continued, HomeHeroActivated{TrackID: track.ID})
	if got.Screen != ScreenNowPlaying || got.Player.Status != StatusPaused || !got.resumePending || !reflect.DeepEqual(commands, []command{resumePlayback{}}) {
		t.Fatalf("restored Home hero did not resume: state=%+v commands=%v", got, commands)
	}
}

func TestHomeTransportStaysOnHome(t *testing.T) {
	tracks := []music.Track{{ID: "first", Duration: time.Minute}, {ID: "second", Duration: time.Minute}}
	for _, shuffle := range []bool{false, true} {
		s := AppState{Screen: ScreenHome, Library: LibraryState{Tracks: tracks}, Settings: SettingsState{Shuffle: shuffle}}
		s, commands := Reduce(s, PlayPausePressed{})
		if s.Screen != ScreenHome || len(commands) != 1 || !s.Player.HasTrack {
			t.Fatalf("Home play failed: %+v, commands=%v", s, commands)
		}
		first := s.Player.Track
		s, _ = Reduce(s, PlaybackStarted{Track: first})
		s, commands = Reduce(s, PlayPausePressed{})
		if s.Screen != ScreenHome || !reflect.DeepEqual(commands, []command{pausePlayback{}}) {
			t.Fatal("Home pause did not use Player command")
		}
		s, _ = Reduce(s, PlaybackPaused{})
		_, commands = Reduce(s, PlayPausePressed{})
		if !reflect.DeepEqual(commands, []command{resumePlayback{}}) {
			t.Fatal("Home resume did not use Player command")
		}
		_, commands = Reduce(s, SeekTo{TrackID: first.ID, Fraction: 5000})
		if !reflect.DeepEqual(commands, []command{seekAbsolute{trackID: first.ID, position: 30 * time.Second}}) {
			t.Fatalf("Home seek commands = %v", commands)
		}
		s, commands = Reduce(s, NextPressed{})
		if s.Screen != ScreenHome || s.Player.Track.ID == first.ID || len(commands) != 1 {
			t.Fatal("Home Next failed or navigated away")
		}
		s, commands = Reduce(s, PreviousPressed{})
		if s.Screen != ScreenHome || s.Player.Track.ID != first.ID || len(commands) != 1 {
			t.Fatal("Home Previous failed or navigated away")
		}
	}
	if s, cmd := Reduce(AppState{Screen: ScreenHome}, PlayPausePressed{}); s.Player.HasTrack || len(cmd) != 0 {
		t.Fatal("empty Home tried to play a nonexistent track")
	}
}
