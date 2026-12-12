package app

import "testing"

func TestBackFromNowPlayingReturnsToOpeningScreen(t *testing.T) {
	for _, origin := range []Screen{ScreenHome, ScreenTracks, ScreenSettings} {
		state := AppState{Screen: origin, Player: PlayerState{HasTrack: true}}
		state, _ = Reduce(state, OpenNowPlaying{})
		state, _ = Reduce(state, OpenNowPlaying{})
		state, commands := Reduce(state, BackPressed{})
		if state.Screen != origin || len(commands) != 0 {
			t.Errorf("Back returned to %v, want %v without commands, got %v", state.Screen, origin, commands)
		}
	}
}

func TestBackFromNowPlayingRestoresTrackSelectionAndViewport(t *testing.T) {
	state := playbackState(53, false, RepeatOff)
	state.Navigation.TrackIndex = 20
	state.Navigation.TrackScrollOffset = 18
	navigation := state.Navigation
	state, commands := Reduce(state, SelectPressed{})
	state = confirmPlayback(t, state, commands)
	if state.Screen != ScreenNowPlaying {
		t.Fatal("track did not open Now Playing")
	}
	playing := state.Player
	state, commands = Reduce(state, BackPressed{})
	if state.Screen != ScreenTracks || state.Navigation != navigation || state.Player != playing || len(commands) != 0 {
		t.Fatalf("Back changed the track list or playback: screen=%v navigation=%+v player=%+v commands=%v", state.Screen, state.Navigation, state.Player, commands)
	}
	state, commands = Reduce(state, BackPressed{})
	if state.Screen != ScreenHome || state.Player != playing || len(commands) != 0 {
		t.Fatal("second Back did not return Home while preserving playback")
	}
}
