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

func TestBrightnessCommandsRequireAnOpenShadeAndBacklight(t *testing.T) {
	state := AppState{Brightness: BrightnessState{Known: true, Percent: 35}}
	event := SetBrightness{Percent: 0}
	if _, commands := Reduce(state, event); len(commands) != 0 {
		t.Fatalf("closed shade accepted a brightness change: %v", commands)
	}

	state.StatusShadeOpen = true
	next, commands := Reduce(state, event)
	if next.Brightness.Percent != 35 || len(commands) != 1 || commands[0] != (setBrightness{percent: 1}) {
		t.Fatalf("brightness state = %+v, commands = %v", next.Brightness, commands)
	}
}
