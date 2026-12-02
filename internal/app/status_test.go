package app

import "testing"

func TestStatusShadeBackPreservesCurrentScreen(t *testing.T) {
	state := AppState{Screen: ScreenNowPlaying}
	state, commands := Reduce(state, OpenStatusShade{})
	if !state.StatusShadeOpen || state.Screen != ScreenNowPlaying || len(commands) != 0 {
		t.Fatalf("open shade changed playback screen or ran commands: %+v, %v", state, commands)
	}
	state, commands = Reduce(state, BackPressed{})
	if state.StatusShadeOpen || state.Screen != ScreenNowPlaying || len(commands) != 0 {
		t.Fatalf("back from shade changed playback screen or ran commands: %+v, %v", state, commands)
	}
}
