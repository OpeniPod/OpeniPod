package app

import (
	"reflect"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/music"
)

func TestSleepEditorAppliesCustomDurationAndBackKeepsActiveTimer(t *testing.T) {
	state := AppState{Screen: ScreenNowPlaying, TrackOptions: TrackOptionsMenu}
	state, _ = Reduce(state, SleepEditorOpened{})
	for part, fraction := range []int{5000, 2500, 7500} {
		state, _ = Reduce(state, SleepEditorAdjusted{Part: part, Fraction: fraction})
	}
	want := 12*time.Hour + 15*time.Minute + 44*time.Second
	state, commands := Reduce(state, SleepEditorApplied{})
	if state.SleepEditor.Open || state.Screen != ScreenNowPlaying ||
		!reflect.DeepEqual(commands, []command{setSleepTimer{want}}) {
		t.Fatalf("apply: editor=%+v commands=%v", state.SleepEditor, commands)
	}
	state, _ = Reduce(state, sleepTimerSet{duration: want, now: time.Now()})
	active := state.SleepTimer
	state, _ = Reduce(state, SleepEditorOpened{})
	state, _ = Reduce(state, SleepEditorAdjusted{Part: 0})
	state, commands = Reduce(state, BackPressed{})
	if state.Screen != ScreenNowPlaying || state.SleepEditor.Open || state.SleepTimer != active || len(commands) != 0 {
		t.Fatal("Back committed the timer draft or left Now Playing")
	}
}

func TestSleepTimerTicksAcrossPlaybackStates(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	for status, name := range []string{"stopped", "starting", "playing", "paused"} {
		t.Run(name, func(t *testing.T) {
			state := AppState{Player: PlayerState{
				HasTrack: true, Track: music.Track{ID: "track"}, Status: PlaybackStatus(status), Position: 25 * time.Second,
			}}
			state, _ = Reduce(state, sleepTimerSet{duration: 15 * time.Minute, now: now})
			state, commands := Reduce(state, sleepTimerTick{now: now.Add(14 * time.Minute)})
			if state.SleepTimer.Remaining != time.Minute || len(commands) != 0 {
				t.Fatalf("early tick = %+v, commands=%#v", state.SleepTimer, commands)
			}
			player := state.Player
			state, commands = Reduce(state, sleepTimerTick{now: now.Add(15 * time.Minute)})
			if state.SleepTimer != (SleepTimerState{}) || !state.sleepExpired || state.Player != player {
				t.Fatalf("expiry changed track/position or retained timer: %+v", state)
			}
			want := []command(nil)
			if PlaybackStatus(status) == StatusPlaying {
				want = []command{pausePlayback{}}
			}
			if !reflect.DeepEqual(commands, want) {
				t.Fatalf("status %v expiry commands=%#v, want %#v", status, commands, want)
			}
			state, commands = Reduce(state, sleepTimerTick{now: now.Add(time.Hour)})
			if len(commands) != 0 {
				t.Fatalf("expired timer sent another pause: %#v", commands)
			}
		})
	}
}

func TestSleepTimerRearmAndInvalidIntervals(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	state, _ := Reduce(AppState{}, sleepTimerSet{duration: 15 * time.Minute, now: now})
	for _, duration := range []time.Duration{-time.Minute, time.Millisecond, 24 * time.Hour} {
		got, commands := Reduce(state, sleepTimerSet{duration: duration, now: now})
		if !reflect.DeepEqual(got, state) || len(commands) != 0 {
			t.Fatalf("invalid interval %v changed state", duration)
		}
	}
	later := now.Add(10 * time.Minute)
	state, _ = Reduce(state, sleepTimerSet{duration: 30 * time.Minute, now: later})
	state, commands := Reduce(state, sleepTimerTick{now: now.Add(15 * time.Minute)})
	if state.SleepTimer.Duration != 30*time.Minute || state.SleepTimer.Remaining != 25*time.Minute || len(commands) != 0 {
		t.Fatalf("old deadline affected rearmed timer: %+v %#v", state.SleepTimer, commands)
	}
}

func TestSleepTimerRetainsDeadlineAcrossOtherActions(t *testing.T) {
	now := time.Now()
	track := music.Track{ID: "first", Title: "First"}
	state := AppState{
		Screen:  ScreenNowPlaying,
		Player:  PlayerState{HasTrack: true, Track: track, Status: StatusPlaying},
		Library: LibraryState{Tracks: []music.Track{track, {ID: "second"}}},
	}
	state, _ = Reduce(state, sleepTimerSet{duration: 15 * time.Minute, now: now})
	want := state.SleepTimer
	for _, event := range []Event{BackPressed{}, Scroll{Delta: 1}, VolumeChanged{Delta: 10}, NextPressed{}, PlaybackStarted{Track: music.Track{ID: "second"}}, PlayPausePressed{}, PlaybackPaused{}} {
		state, _ = Reduce(state, event)
		if state.SleepTimer != want {
			t.Fatalf("%T changed timer: %+v, want %+v", event, state.SleepTimer, want)
		}
	}
}

func TestSleepExpiryOverridesRepeatAndShuffle(t *testing.T) {
	for _, repeat := range []RepeatMode{RepeatOff, RepeatAll, RepeatOne} {
		for _, shuffle := range []bool{false, true} {
			state := AppState{
				Player:       PlayerState{Track: music.Track{ID: "first"}, HasTrack: true, Status: StatusPlaying},
				Library:      LibraryState{Tracks: []music.Track{{ID: "first"}, {ID: "second"}}},
				Settings:     SettingsState{Repeat: repeat, Shuffle: shuffle},
				sleepExpired: true,
			}
			got, commands := Reduce(state, TrackFinished{})
			if len(commands) != 0 || got.Player.Status != StatusStopped {
				t.Fatalf("repeat=%v shuffle=%v restarted after expiry: %#v", repeat, shuffle, commands)
			}
		}
	}
}

func TestSleepExpiryPausesStartingTrackAndAllowsManualResume(t *testing.T) {
	track := music.Track{ID: "first"}
	now := time.Now()
	state := AppState{Player: PlayerState{HasTrack: true, Track: track, Status: StatusStarting}}
	state, _ = Reduce(state, sleepTimerSet{duration: 15 * time.Minute, now: now})
	state, commands := Reduce(state, sleepTimerTick{now: now.Add(15 * time.Minute)})
	if len(commands) != 0 {
		t.Fatalf("paused before Play confirmed: %#v", commands)
	}
	state, commands = Reduce(state, PlaybackStarted{Track: track})
	if !reflect.DeepEqual(commands, []command{pausePlayback{}}) {
		t.Fatalf("late start not paused: %#v", commands)
	}
	state, _ = Reduce(state, PlaybackPaused{})
	state, commands = Reduce(state, PlaybackResumed{})
	if state.Player.Status != StatusPaused || len(commands) != 0 {
		t.Fatal("late resume confirmation changed sleep pause")
	}
	state, commands = Reduce(state, PlayPausePressed{})
	if state.sleepExpired || !reflect.DeepEqual(commands, []command{resumePlayback{}}) {
		t.Fatalf("manual resume blocked: %+v %#v", state, commands)
	}
	state, _ = Reduce(state, PlaybackResumed{})
	if state.Player.Status != StatusPlaying {
		t.Fatal("manual resume confirmation ignored")
	}
}

func TestSleepCountdownLabels(t *testing.T) {
	for _, test := range []struct {
		remaining time.Duration
		want      string
	}{
		{15 * time.Minute, "15:00"},
		{time.Hour + 32*time.Second, "1:00:32"},
		{14*time.Minute + time.Second + time.Millisecond, "14:02"},
		{time.Millisecond, "00:01"},
		{0, "00:00"},
	} {
		state := SleepTimerState{Duration: 15 * time.Minute, Remaining: test.remaining}
		if state.Countdown() != test.want {
			t.Fatalf("countdown = %q", state.Countdown())
		}
	}
}

func TestSleepExpiryPausesResumeBeforeItsConfirmation(t *testing.T) {
	now := time.Now()
	state := AppState{Player: PlayerState{HasTrack: true, Track: music.Track{ID: "track"}, Status: StatusPaused}}
	state, _ = Reduce(state, sleepTimerSet{duration: 15 * time.Minute, now: now})
	state, _ = Reduce(state, PlayPausePressed{})
	if !state.resumePending {
		t.Fatal("resume request not retained until player confirmation")
	}
	// An older pause confirmation can still be queued ahead of the resume.
	state, _ = Reduce(state, PlaybackPaused{})
	if !state.resumePending {
		t.Fatal("stale pause confirmation discarded the pending resume")
	}
	state, commands := Reduce(state, sleepTimerTick{now: now.Add(15 * time.Minute)})
	if !reflect.DeepEqual(commands, []command{pausePlayback{}}) {
		t.Fatalf("pending resume not paused at deadline: %#v", commands)
	}
	state, commands = Reduce(state, PlaybackResumed{})
	if state.Player.Status != StatusPaused || state.resumePending || len(commands) != 0 {
		t.Fatalf("late resume confirmation defeated expiry: %+v %#v", state, commands)
	}
}
