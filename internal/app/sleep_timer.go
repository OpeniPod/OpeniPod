package app

import (
	"context"
	"fmt"
	"time"
)

// SleepTimerState belongs to this session and is never saved as a setting.
type SleepTimerState struct {
	Duration  time.Duration
	Remaining time.Duration
	Deadline  time.Time
}

func (s SleepTimerState) Countdown() string {
	seconds := max(0, int((s.Remaining+time.Second-1)/time.Second))
	if seconds >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
	}
	return fmt.Sprintf("%02d:%02d", seconds/60, seconds%60)
}

const MaxSleepHours = 23

type SleepEditorState struct {
	Open  bool
	Parts [3]int
}

type SleepEditorOpened struct{}
type SleepEditorApplied struct{}
type SleepEditorCleared struct{}
type SleepEditorAdjusted struct {
	Part     int
	Fraction int
}

func (SleepEditorOpened) isEvent()   {}
func (SleepEditorApplied) isEvent()  {}
func (SleepEditorCleared) isEvent()  {}
func (SleepEditorAdjusted) isEvent() {}

func SleepPartLimit(part int) int {
	if part == 0 {
		return MaxSleepHours
	}
	return 59
}

func sleepEditorFor(timer SleepTimerState) SleepEditorState {
	seconds := int(timer.Duration / time.Second)
	if seconds == 0 {
		seconds = 15 * 60
	}
	return SleepEditorState{Open: true, Parts: [3]int{seconds / 3600, seconds / 60 % 60, seconds % 60}}
}

func (s SleepEditorState) duration() time.Duration {
	return time.Duration(s.Parts[0]*3600+s.Parts[1]*60+s.Parts[2]) * time.Second
}

// SleepTimerChanged arms a supported interval, or cancels with Duration zero.
type SleepTimerChanged struct{ Duration time.Duration }

func (SleepTimerChanged) isEvent() {}

type sleepTimerSet struct {
	duration time.Duration
	now      time.Time
}
type sleepTimerTick struct{ now time.Time }
type setSleepTimer struct{ duration time.Duration }

func (sleepTimerSet) isEvent()   {}
func (sleepTimerTick) isEvent()  {}
func (setSleepTimer) isCommand() {}

func validSleepDuration(duration time.Duration) bool {
	return duration >= 0 && duration < (MaxSleepHours+1)*time.Hour && duration%time.Second == 0
}

func tickSleepTimer(state AppState, now time.Time) (AppState, []command) {
	if state.SleepTimer.Duration == 0 {
		return state, nil
	}
	state.SleepTimer.Remaining = max(0, state.SleepTimer.Deadline.Sub(now))
	if state.SleepTimer.Remaining > 0 {
		return state, nil
	}
	state.SleepTimer = SleepTimerState{}
	state.sleepExpired = true
	if state.Player.Status == StatusPlaying || state.resumePending {
		state.resumePending = false
		return state, []command{pausePlayback{}}
	}
	// An in-flight Play will be paused when PlaybackStarted confirms it.
	return state, nil
}

// Only the application loop owns the wakeup. Tests inject controlled time;
// neither the reducer nor UI reads the system clock or starts workers.
type sleepClock interface {
	Now() time.Time
	NewTimer(time.Duration) sleepWakeup
}

type sleepWakeup interface {
	C() <-chan time.Time
	Stop() bool
}

type realSleepClock struct{}
type realSleepWakeup struct{ *time.Timer }

func (realSleepClock) Now() time.Time { return time.Now() }
func (realSleepClock) NewTimer(d time.Duration) sleepWakeup {
	return realSleepWakeup{time.NewTimer(d)}
}
func (t realSleepWakeup) C() <-chan time.Time { return t.Timer.C }

func (a *App) sleepWakeChannel() <-chan time.Time {
	if a.sleepWake == nil {
		return nil
	}
	return a.sleepWake.C()
}

func (a *App) stopSleepWake() {
	if a.sleepWake != nil {
		a.sleepWake.Stop()
		a.sleepWake = nil
	}
}

func (a *App) scheduleSleepWake() {
	if a.state.SleepTimer.Duration == 0 {
		a.stopSleepWake()
		return
	}
	if a.sleepWake == nil {
		delay := min(time.Second, max(0, a.state.SleepTimer.Deadline.Sub(a.sleepClock.Now())))
		a.sleepWake = a.sleepClock.NewTimer(delay)
	}
}

func (a *App) updateSleep(ctx context.Context, event Event) error {
	if a.sleepClock == nil {
		a.sleepClock = realSleepClock{}
	}
	now := a.sleepClock.Now()
	// Check deadlines before player events, including TrackFinished, so repeat
	// and shuffle cannot win a select race against an already expired timer.
	if a.state.SleepTimer.Duration != 0 {
		if err := a.process(ctx, sleepTimerTick{now: now}); err != nil {
			return err
		}
	}
	if change, ok := event.(SleepTimerChanged); ok {
		if !validSleepDuration(change.Duration) {
			return nil
		}
		a.stopSleepWake()
		event = sleepTimerSet{duration: change.Duration, now: now}
	}
	if _, ok := event.(sleepTimerTick); !ok {
		if err := a.process(ctx, event); err != nil {
			return err
		}
	}
	a.scheduleSleepWake()
	return nil
}
