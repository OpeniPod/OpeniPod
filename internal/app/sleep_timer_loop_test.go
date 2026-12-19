package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/music"
)

type controlledSleepClock struct {
	mu     sync.Mutex
	now    time.Time
	timers []*controlledSleepWake
}

type controlledSleepWake struct {
	clock    *controlledSleepClock
	deadline time.Time
	ch       chan time.Time
	active   bool
}

func newControlledSleepClock() *controlledSleepClock {
	return &controlledSleepClock{now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
}

func (c *controlledSleepClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *controlledSleepClock) NewTimer(d time.Duration) sleepWakeup {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := &controlledSleepWake{clock: c, deadline: c.now.Add(d), ch: make(chan time.Time, 1), active: true}
	c.timers = append(c.timers, t)
	return t
}

func (t *controlledSleepWake) C() <-chan time.Time { return t.ch }

func (t *controlledSleepWake) Stop() bool {
	t.clock.mu.Lock()
	defer t.clock.mu.Unlock()
	wasActive := t.active
	t.active = false
	return wasActive
}

func (c *controlledSleepClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	for _, timer := range c.timers {
		if timer.active && !timer.deadline.After(c.now) {
			timer.active = false
			timer.ch <- c.now
		}
	}
	c.mu.Unlock()
}

func (c *controlledSleepClock) Timer(index int) *controlledSleepWake {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.timers[index]
}

func (t *controlledSleepWake) FireStale() {
	t.ch <- time.Time{}
}

type sleepLoopPlayer struct {
	events   chan Event
	mu       sync.Mutex
	pauses   int
	plays    int
	resumes  int
	pauseErr error
}

func newSleepLoopPlayer() *sleepLoopPlayer      { return &sleepLoopPlayer{events: make(chan Event, 8)} }
func (p *sleepLoopPlayer) Events() <-chan Event { return p.events }
func (p *sleepLoopPlayer) Play(context.Context, music.Track) error {
	p.mu.Lock()
	p.plays++
	p.mu.Unlock()
	return nil
}
func (p *sleepLoopPlayer) RestorePaused(context.Context, music.Track, time.Duration) (music.Track, time.Duration, error) {
	return music.Track{}, 0, nil
}
func (p *sleepLoopPlayer) Pause(context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.pauses++
	return p.pauseErr
}
func (p *sleepLoopPlayer) Resume(context.Context) error {
	p.mu.Lock()
	p.resumes++
	p.mu.Unlock()
	return nil
}
func (p *sleepLoopPlayer) Seek(context.Context, time.Duration) error                  { return nil }
func (p *sleepLoopPlayer) SeekTo(context.Context, music.TrackID, time.Duration) error { return nil }
func (p *sleepLoopPlayer) SetVolume(context.Context, int) error                       { return nil }
func (p *sleepLoopPlayer) SetEqualizer(context.Context, EqualizerPreset) error        { return nil }
func (p *sleepLoopPlayer) Close() error                                               { return nil }

func (p *sleepLoopPlayer) pauseCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.pauses
}

func (p *sleepLoopPlayer) playCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.plays
}

func (p *sleepLoopPlayer) resumeCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.resumes
}

type sleepLoopPositionPlayer struct {
	*sleepLoopPlayer
	trackID  music.TrackID
	position time.Duration
}

func (p *sleepLoopPositionPlayer) Pause(ctx context.Context) error {
	if err := p.sleepLoopPlayer.Pause(ctx); err != nil {
		return err
	}
	p.events <- PlaybackPositionChanged{TrackID: p.trackID, Position: p.position}
	p.events <- PlaybackPaused{}
	return nil
}

type sleepLoopLibrary struct{}

func (sleepLoopLibrary) Load(context.Context) ([]music.Track, error)    { return nil, nil }
func (sleepLoopLibrary) Refresh(context.Context) ([]music.Track, error) { return nil, nil }

type sleepLoopStorage struct {
	mu    sync.Mutex
	state SettingsState
	saves []SettingsState
}

func (s *sleepLoopStorage) LoadSettings(context.Context) (SettingsState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Equal(SettingsState{}) {
		return DefaultSettings(), nil
	}
	return s.state, nil
}

func (s *sleepLoopStorage) SaveSettings(_ context.Context, state SettingsState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saves = append(s.saves, state)
	return nil
}

func (s *sleepLoopStorage) saveCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.saves)
}

type sleepLoopInput func(context.Context, chan<- Event) error

func (f sleepLoopInput) Run(ctx context.Context, events chan<- Event) error { return f(ctx, events) }

type sleepLoopRenderer func(AppState) error

func (f sleepLoopRenderer) Render(state AppState) error { return f(state) }

func sleepLoopSend(ctx context.Context, events chan<- Event, event Event) error {
	select {
	case events <- event:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func waitSleepLoopState(ctx context.Context, states <-chan AppState, match func(AppState) bool) (AppState, error) {
	for {
		select {
		case state := <-states:
			if match(state) {
				return state, nil
			}
		case <-ctx.Done():
			return AppState{}, ctx.Err()
		}
	}
}

func startSleepLoopApp(t *testing.T, input Input, player Player, storage *sleepLoopStorage, states chan AppState, clock *controlledSleepClock, setup func(*App)) (*App, context.CancelFunc, <-chan error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	a := New(player, sleepLoopLibrary{}, storage, input, sleepLoopRenderer(func(state AppState) error {
		states <- state
		return nil
	}))
	a.sleepClock = clock
	if setup != nil {
		setup(a)
	}
	errCh := make(chan error, 1)
	go func() { errCh <- a.Run(ctx) }()
	return a, cancel, errCh
}

func TestSleepTimerLoopWakesWhilePausedAndExpiresWithoutPlayerEvents(t *testing.T) {
	clock := newControlledSleepClock()
	player := newSleepLoopPlayer()
	storage := &sleepLoopStorage{}
	states := make(chan AppState, 32)
	input := sleepLoopInput(func(ctx context.Context, events chan<- Event) error {
		if err := sleepLoopSend(ctx, events, SleepTimerChanged{Duration: 15 * time.Minute}); err != nil {
			return err
		}
		if _, err := waitSleepLoopState(ctx, states, func(s AppState) bool { return s.SleepTimer.Remaining == 15*time.Minute }); err != nil {
			return err
		}
		clock.Advance(time.Second)
		if _, err := waitSleepLoopState(ctx, states, func(s AppState) bool { return s.SleepTimer.Remaining == 14*time.Minute+59*time.Second }); err != nil {
			return err
		}
		clock.Advance(15*time.Minute - time.Second)
		if _, err := waitSleepLoopState(ctx, states, func(s AppState) bool { return s.SleepTimer.Duration == 0 }); err != nil {
			return err
		}
		// Keep the app alive after expiry to prove the timer did not terminate Run.
		return sleepLoopSend(ctx, events, QuitRequested{})
	})
	track := music.Track{ID: "paused-track", Title: "Paused"}
	a, cancel, errCh := startSleepLoopApp(t, input, player, storage, states, clock, func(a *App) {
		a.state.Player = PlayerState{Track: track, HasTrack: true, Status: StatusPaused, Position: 42 * time.Second}
	})
	defer cancel()

	if err := <-errCh; err != nil {
		t.Fatal(err)
	}
	if a.state.Player.Status != StatusPaused || a.state.Player.Position != 42*time.Second {
		t.Fatalf("expiry changed paused playback: %+v", a.state.Player)
	}
	if player.pauseCount() != 0 {
		t.Fatalf("paused player was paused %d times, want 0", player.pauseCount())
	}
	if storage.saveCount() != 0 {
		t.Fatalf("session timer caused %d settings saves, want 0", storage.saveCount())
	}
}

func TestSleepTimerLoopRearmStopsOldWakeAndIgnoresStaleSignal(t *testing.T) {
	clock := newControlledSleepClock()
	player := newSleepLoopPlayer()
	states := make(chan AppState, 32)
	input := sleepLoopInput(func(ctx context.Context, events chan<- Event) error {
		if err := sleepLoopSend(ctx, events, SleepTimerChanged{Duration: 15 * time.Minute}); err != nil {
			return err
		}
		if _, err := waitSleepLoopState(ctx, states, func(s AppState) bool { return s.SleepTimer.Duration == 15*time.Minute }); err != nil {
			return err
		}
		if err := sleepLoopSend(ctx, events, SleepTimerChanged{Duration: 30 * time.Minute}); err != nil {
			return err
		}
		if _, err := waitSleepLoopState(ctx, states, func(s AppState) bool { return s.SleepTimer.Duration == 30*time.Minute }); err != nil {
			return err
		}
		clock.Timer(0).FireStale()
		// A later event confirms the stale wake did not expire or replace the timer.
		if err := sleepLoopSend(ctx, events, VolumeChanged{Delta: 1}); err != nil {
			return err
		}
		if _, err := waitSleepLoopState(ctx, states, func(s AppState) bool { return s.Settings.Volume == 51 }); err != nil {
			return err
		}
		return sleepLoopSend(ctx, events, QuitRequested{})
	})
	storage := &sleepLoopStorage{}
	_, cancel, errCh := startSleepLoopApp(t, input, player, storage, states, clock, nil)
	defer cancel()
	if err := <-errCh; err != nil {
		t.Fatal(err)
	}
	old := clock.Timer(0)
	if old.Stop() {
		t.Fatal("old wake remained active after rearm")
	}
	if len(clock.timers) != 2 {
		t.Fatalf("created %d timer wakeups, want 2", len(clock.timers))
	}
	if clock.Timer(1).active {
		t.Fatal("pending wake remained active after app quit")
	}
}

func TestSleepTimerLoopCancelIgnoresOldWakeAndDeadline(t *testing.T) {
	clock := newControlledSleepClock()
	player := newSleepLoopPlayer()
	storage := &sleepLoopStorage{}
	states := make(chan AppState, 32)
	input := sleepLoopInput(func(ctx context.Context, events chan<- Event) error {
		if err := sleepLoopSend(ctx, events, SleepTimerChanged{Duration: 15 * time.Minute}); err != nil {
			return err
		}
		if _, err := waitSleepLoopState(ctx, states, func(s AppState) bool { return s.SleepTimer.Duration == 15*time.Minute }); err != nil {
			return err
		}
		if err := sleepLoopSend(ctx, events, SleepTimerChanged{}); err != nil {
			return err
		}
		if _, err := waitSleepLoopState(ctx, states, func(s AppState) bool { return s.SleepTimer.Duration == 0 }); err != nil {
			return err
		}
		clock.Timer(0).FireStale()
		clock.Advance(16 * time.Minute)
		if err := sleepLoopSend(ctx, events, Scroll{Delta: 1}); err != nil {
			return err
		}
		if _, err := waitSleepLoopState(ctx, states, func(s AppState) bool { return s.Navigation.HomeIndex == 1 }); err != nil {
			return err
		}
		return sleepLoopSend(ctx, events, QuitRequested{})
	})
	_, cancel, errCh := startSleepLoopApp(t, input, player, storage, states, clock, nil)
	defer cancel()
	if err := <-errCh; err != nil {
		t.Fatal(err)
	}
	if clock.Timer(0).active {
		t.Fatal("cancelled timer wake remained active")
	}
	if player.pauseCount() != 0 {
		t.Fatalf("cancelled timer paused playback %d times", player.pauseCount())
	}
	if storage.saveCount() != 0 {
		t.Fatalf("cancelling timer changed persisted settings %d times", storage.saveCount())
	}
}

func TestSleepTimerLoopPausesPlayingTrackOnceAndAllowsManualResume(t *testing.T) {
	clock := newControlledSleepClock()
	basePlayer := newSleepLoopPlayer()
	track := music.Track{ID: "playing", Title: "Playing"}
	player := &sleepLoopPositionPlayer{sleepLoopPlayer: basePlayer, trackID: track.ID, position: 47 * time.Second}
	storage := &sleepLoopStorage{}
	states := make(chan AppState, 32)
	input := sleepLoopInput(func(ctx context.Context, events chan<- Event) error {
		player.events <- PlaybackStarted{Track: track}
		if _, err := waitSleepLoopState(ctx, states, func(s AppState) bool { return s.Player.Status == StatusPlaying }); err != nil {
			return err
		}
		if err := sleepLoopSend(ctx, events, SleepTimerChanged{Duration: 15 * time.Minute}); err != nil {
			return err
		}
		if _, err := waitSleepLoopState(ctx, states, func(s AppState) bool { return s.SleepTimer.Duration == 15*time.Minute }); err != nil {
			return err
		}
		clock.Advance(15 * time.Minute)
		if _, err := waitSleepLoopState(ctx, states, func(s AppState) bool {
			return s.SleepTimer.Duration == 0 && s.Player.Status == StatusPaused && s.Player.Position == player.position
		}); err != nil {
			return err
		}
		if err := sleepLoopSend(ctx, events, PlayPausePressed{}); err != nil {
			return err
		}
		if _, err := waitSleepLoopState(ctx, states, func(s AppState) bool { return s.resumePending }); err != nil {
			return err
		}
		return sleepLoopSend(ctx, events, QuitRequested{})
	})
	_, cancel, errCh := startSleepLoopApp(t, input, player, storage, states, clock, nil)
	defer cancel()
	if err := <-errCh; err != nil {
		t.Fatal(err)
	}
	if basePlayer.pauseCount() != 1 {
		t.Fatalf("active playback was paused %d times, want once", basePlayer.pauseCount())
	}
	if basePlayer.resumeCount() != 1 {
		t.Fatalf("manual resume calls = %d, want 1", basePlayer.resumeCount())
	}
	if basePlayer.playCount() != 0 {
		t.Fatalf("timer expiry unexpectedly started %d tracks", basePlayer.playCount())
	}
	if storage.saveCount() != 1 {
		t.Fatalf("position checkpoint caused %d settings saves, want 1", storage.saveCount())
	}
}

func TestSleepTimerLoopStopsWakeOnInputEOFAndKeepsTimerSessionOnly(t *testing.T) {
	clock := newControlledSleepClock()
	player := newSleepLoopPlayer()
	storage := &sleepLoopStorage{}
	states := make(chan AppState, 32)
	input := sleepLoopInput(func(ctx context.Context, events chan<- Event) error {
		if err := sleepLoopSend(ctx, events, SleepTimerChanged{Duration: 60 * time.Minute}); err != nil {
			return err
		}
		_, err := waitSleepLoopState(ctx, states, func(s AppState) bool { return s.SleepTimer.Duration == 60*time.Minute })
		return err // EOF ends Run with an armed timer.
	})
	_, cancel, errCh := startSleepLoopApp(t, input, player, storage, states, clock, nil)
	defer cancel()
	if err := <-errCh; err != nil {
		t.Fatal(err)
	}
	if clock.Timer(0).active {
		t.Fatal("pending wake remained active after input EOF")
	}
	if storage.saveCount() != 0 {
		t.Fatalf("session timer changed persisted settings %d times", storage.saveCount())
	}

	// A fresh app reads the same persisted settings and must start with the timer off.
	states2 := make(chan AppState, 16)
	ctx2, cancel2 := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel2()
	second := New(newSleepLoopPlayer(), sleepLoopLibrary{}, storage, sleepLoopInput(func(ctx context.Context, events chan<- Event) error {
		return sleepLoopSend(ctx, events, QuitRequested{})
	}), sleepLoopRenderer(func(state AppState) error { states2 <- state; return nil }))
	second.sleepClock = newControlledSleepClock()
	if err := second.Run(ctx2); err != nil {
		t.Fatal(err)
	}
	for _, state := range []AppState{<-states2} {
		if state.SleepTimer.Duration != 0 {
			t.Fatalf("fresh app restored session timer: %+v", state.SleepTimer)
		}
	}
}

func TestSleepTimerLoopStopsWakeOnContextCancellation(t *testing.T) {
	clock := newControlledSleepClock()
	player := newSleepLoopPlayer()
	states := make(chan AppState, 16)
	armed := make(chan struct{})
	input := sleepLoopInput(func(ctx context.Context, events chan<- Event) error {
		if err := sleepLoopSend(ctx, events, SleepTimerChanged{Duration: 30 * time.Minute}); err != nil {
			return err
		}
		if _, err := waitSleepLoopState(ctx, states, func(s AppState) bool { return s.SleepTimer.Duration == 30*time.Minute }); err != nil {
			return err
		}
		close(armed)
		<-ctx.Done()
		return ctx.Err()
	})
	storage := &sleepLoopStorage{}
	_, cancel, errCh := startSleepLoopApp(t, input, player, storage, states, clock, nil)
	select {
	case <-armed:
	case <-time.After(3 * time.Second):
		cancel()
		t.Fatal("timer was not armed before timeout")
	}
	cancel()
	if err := <-errCh; err != nil {
		t.Fatal(err)
	}
	if clock.Timer(0).active {
		t.Fatal("pending wake remained active after context cancellation")
	}
}

func TestSleepTimerExpiryPrecedesTrackFinishedAndAllowsLaterManualPlay(t *testing.T) {
	for _, mode := range []RepeatMode{RepeatOne, RepeatAll} {
		t.Run(string(mode), func(t *testing.T) {
			clock := newControlledSleepClock()
			player := newSleepLoopPlayer()
			track := music.Track{ID: "current", Title: "Current"}
			next := music.Track{ID: "next", Title: "Next"}
			a := New(player, sleepLoopLibrary{}, &sleepLoopStorage{}, sleepLoopInput(func(context.Context, chan<- Event) error { return nil }), sleepLoopRenderer(func(AppState) error { return nil }))
			a.sleepClock = clock
			a.state.Library.Tracks = []music.Track{track, next}
			a.state.Settings.Repeat = mode
			a.state.Settings.Shuffle = true
			a.state.Player = PlayerState{Track: track, HasTrack: true, Status: StatusPlaying, Position: 31 * time.Second}
			a.state.SleepTimer = SleepTimerState{Duration: 15 * time.Minute, Remaining: time.Second, Deadline: clock.Now()}
			if err := a.update(context.Background(), TrackFinished{}); err != nil {
				t.Fatal(err)
			}
			if player.playCount() != 0 {
				t.Fatalf("expiry allowed automatic play with repeat %q and shuffle", mode)
			}
			if player.pauseCount() != 1 {
				t.Fatalf("expiry pause count = %d, want 1", player.pauseCount())
			}
			if a.state.Player.Status != StatusStopped {
				t.Fatalf("track-finished status = %v, want stopped", a.state.Player.Status)
			}

			if err := a.update(context.Background(), PlayPausePressed{}); err != nil {
				t.Fatal(err)
			}
			if player.playCount() != 1 || a.state.Player.Status != StatusStarting {
				t.Fatalf("manual play after expiry: plays=%d status=%v", player.playCount(), a.state.Player.Status)
			}
		})
	}
}

func TestSleepTimerExpiryPausesLatePlaybackConfirmationOnce(t *testing.T) {
	clock := newControlledSleepClock()
	player := newSleepLoopPlayer()
	track := music.Track{ID: "starting", Title: "Starting"}
	a := New(player, sleepLoopLibrary{}, &sleepLoopStorage{}, sleepLoopInput(func(context.Context, chan<- Event) error { return nil }), sleepLoopRenderer(func(AppState) error { return nil }))
	a.sleepClock = clock
	a.state.Player = PlayerState{Track: track, HasTrack: true, Status: StatusStarting}
	a.state.SleepTimer = SleepTimerState{Duration: 15 * time.Minute, Remaining: time.Second, Deadline: clock.Now()}
	if err := a.update(context.Background(), PlaybackStarted{Track: track}); err != nil {
		t.Fatal(err)
	}
	if player.pauseCount() != 1 {
		t.Fatalf("late start confirmation triggered %d pauses, want 1", player.pauseCount())
	}
	if a.state.Player.Status != StatusPlaying {
		t.Fatalf("confirmation status = %v, want playing until pause is confirmed", a.state.Player.Status)
	}
	if err := a.update(context.Background(), PlaybackPaused{}); err != nil {
		t.Fatal(err)
	}
	if a.state.Player.Status != StatusPaused || player.pauseCount() != 1 {
		t.Fatalf("pause confirmation status=%v, pause calls=%d", a.state.Player.Status, player.pauseCount())
	}
}

func TestSleepTimerPauseFailureKeepsPlayerContext(t *testing.T) {
	clock := newControlledSleepClock()
	player := newSleepLoopPlayer()
	pauseErr := errors.New("device unavailable")
	player.pauseErr = pauseErr
	track := music.Track{ID: "playing", Title: "Playing"}
	a := New(player, sleepLoopLibrary{}, &sleepLoopStorage{}, sleepLoopInput(func(context.Context, chan<- Event) error { return nil }), sleepLoopRenderer(func(AppState) error { return nil }))
	a.sleepClock = clock
	a.state.Player = PlayerState{Track: track, HasTrack: true, Status: StatusPlaying}
	a.state.SleepTimer = SleepTimerState{Duration: 15 * time.Minute, Remaining: time.Second, Deadline: clock.Now()}
	err := a.update(context.Background(), VolumeChanged{Delta: 1})
	var operation *operationError
	if !errors.As(err, &operation) || operation.component != "player" || operation.operation != "pause" || !errors.Is(err, pauseErr) {
		t.Fatalf("expiry pause error = %v, want player pause wrapping %v", err, pauseErr)
	}
	if player.pauseCount() != 1 {
		t.Fatalf("pause calls = %d, want 1", player.pauseCount())
	}
}
