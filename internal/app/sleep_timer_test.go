package app

import (
	"reflect"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/music"
)

func TestSleepTimerMenuCyclesIntervals(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	state := AppState{Screen: ScreenSettings, Navigation: NavigationState{SettingsIndex: SettingsSleepTimer}}
	for _, duration := range []time.Duration{15 * time.Minute, 30 * time.Minute, 60 * time.Minute, 0} {
		before := state.Settings
		next, commands := Reduce(state, SelectPressed{})
		if !reflect.DeepEqual(commands, []command{setSleepTimer{duration}}) || !next.Settings.Equal(before) {
			t.Fatalf("select: commands=%#v settings=%+v", commands, next.Settings)
		}
		state, commands = Reduce(next, sleepTimerSet{duration: duration, now: now})
		if state.SleepTimer.Duration != duration || state.SleepTimer.Remaining != duration || len(commands) != 0 {
			t.Fatalf("set %v: state=%+v commands=%#v", duration, state.SleepTimer, commands)
		}
		if duration > 0 && state.SleepTimer.Deadline != now.Add(duration) {
			t.Fatalf("deadline = %v, want %v", state.SleepTimer.Deadline, now.Add(duration))
		}
	}
	if state.SleepTimer != (SleepTimerState{}) {
		t.Fatalf("Off retained timer data: %+v", state.SleepTimer)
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
	for _, duration := range []time.Duration{-time.Minute, time.Minute, 24 * time.Hour} {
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
		{14*time.Minute + time.Second + time.Millisecond, "14:02"},
		{time.Millisecond, "00:01"},
		{0, "00:00"},
	} {
		state := SleepTimerState{Duration: 15 * time.Minute, Remaining: test.remaining}
		if state.Countdown() != test.want || state.Label() != "15m ("+test.want+")" {
			t.Fatalf("label = %q countdown = %q", state.Label(), state.Countdown())
		}
	}
	if (SleepTimerState{}).Label() != "Off" {
		t.Fatal("inactive timer is not Off")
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
