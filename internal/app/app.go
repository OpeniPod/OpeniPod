package app

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/music"
	"github.com/OpeniPod/OpeniPod/internal/theme"
)

type Player interface {
	Events() <-chan Event
	Play(context.Context, music.Track) error
	RestorePaused(context.Context, music.Track, time.Duration) (music.Track, time.Duration, error)
	Pause(context.Context) error
	Resume(context.Context) error
	Seek(context.Context, time.Duration) error
	SeekTo(context.Context, music.TrackID, time.Duration) error
	SetVolume(context.Context, int) error
	SetEqualizer(context.Context, EqualizerPreset) error
	Close() error
}

type Library interface {
	Load(context.Context) ([]music.Track, error)
	Refresh(context.Context) ([]music.Track, error)
}

// ErrInvalidSettings distinguishes malformed content from I/O failures.
var ErrInvalidSettings = errors.New("invalid settings")

type Storage interface {
	LoadSettings(context.Context) (SettingsState, error)
	SaveSettings(context.Context, SettingsState) error
}

type Input interface {
	Run(context.Context, chan<- Event) error
}

type Renderer interface {
	Render(AppState) error
}

type App struct {
	state               AppState
	player              Player
	library             Library
	storage             Storage
	input               Input
	ui                  Renderer
	settingsTimer       *time.Timer
	settingsSavePending bool
	sleepClock          sleepClock
	sleepWake           sleepWakeup
	savedSettings       SettingsState
	logger              *slog.Logger
	systemVolume        func(context.Context, int) error
	refreshResults      chan Event
	refreshWorker       sync.WaitGroup
	loadThemes          func() ([]theme.Entry, error)
	loadArtwork         func(context.Context, music.Track) image.Image
	artworkTrack        music.TrackID
	artworkLoaded       bool
}

type Option func(*App)

// WithLogger injects diagnostics without changing the reducer or adapters.
func WithLogger(logger *slog.Logger) Option {
	return func(a *App) {
		if logger != nil {
			a.logger = logger
		}
	}
}

func WithSystemVolume(change func(context.Context, int) error) Option {
	return func(a *App) { a.systemVolume = change }
}

func WithArtworkLoader(load func(context.Context, music.Track) image.Image) Option {
	return func(a *App) { a.loadArtwork = load }
}

func WithThemeLoader(load func() ([]theme.Entry, error)) Option {
	return func(a *App) { a.loadThemes = load; a.state.ThemesEnabled = load != nil }
}

func New(player Player, library Library, storage Storage, input Input, ui Renderer, options ...Option) *App {
	a := &App{
		state:      AppState{Screen: ScreenHome, Settings: DefaultSettings(), shuffleSeed: rand.Uint64()},
		player:     player,
		library:    library,
		storage:    storage,
		input:      input,
		ui:         ui,
		logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		sleepClock: realSleepClock{},
	}
	for _, option := range options {
		option(a)
	}
	return a
}

// Run owns all state mutations. Input collection and explicit library refreshes
// run in separate, cancellable workers.
func (a *App) Run(ctx context.Context) (runErr error) {
	defer a.stopSleepWake()
	a.logger.Info("application started", "component", "app", "operation", "start")
	stopReason := "input_eof"
	defer func() {
		if ctx.Err() != nil {
			stopReason = "cancelled"
		}
		if runErr != nil {
			// Fatal errors propagate without being logged at each layer.
			attrs := []any{"component", "app", "operation", "run", "error", runErr}
			var failure *operationError
			if errors.As(runErr, &failure) {
				attrs = append([]any{"component", failure.component, "operation", failure.operation, "error", failure.err}, failure.attrs...)
			}
			a.logger.Error("operation failed", attrs...)
			stopReason = "error"
		}
		a.logger.Info("application stopped", "component", "app", "operation", "stop", "reason", stopReason)
	}()
	runCtx, cancel := context.WithCancel(ctx)
	a.refreshResults = make(chan Event, 1)
	var inputWorker sync.WaitGroup
	defer func() {
		cancel()
		inputWorker.Wait()
		a.refreshWorker.Wait()
		if err := a.player.Close(); err != nil {
			runErr = errors.Join(runErr, fmt.Errorf("close player: %w", err))
		}
	}()

	if err := a.render(); err != nil {
		return err
	}
	settings, err := a.storage.LoadSettings(runCtx)
	if err != nil {
		if runCtx.Err() != nil {
			stopReason = "cancelled"
			return nil
		}
		if !errors.Is(err, ErrInvalidSettings) {
			return failed("storage", "load_settings", err)
		}
		a.logger.Warn("invalid settings; using defaults", "component", "storage", "operation", "load_settings", "error", err)
		settings = DefaultSettings()
	}
	a.logger.Debug("settings loaded", "component", "storage", "operation", "load_settings", "volume", settings.Volume)
	if err := a.apply(runCtx, SettingsLoaded{Settings: settings}); err != nil {
		return err
	}
	a.savedSettings = a.state.Settings
	a.settingsTimer = time.NewTimer(time.Hour)
	a.settingsTimer.Stop()
	a.settingsSavePending = false
	defer func() {
		cancel()
		a.settingsTimer.Stop()
		// Flush the current state even if executing its player command failed.
		// The run context may already be cancelled when shutdown starts.
		flushCtx, flushCancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer flushCancel()
		runErr = errors.Join(runErr, a.flushSettings(flushCtx))
	}()
	if a.loadThemes != nil {
		if err := a.reloadThemes(runCtx, false); err != nil {
			return err
		}
	}
	if err := a.player.SetVolume(runCtx, a.state.Settings.Volume); err != nil {
		if runCtx.Err() != nil {
			stopReason = "cancelled"
			return nil
		}
		return failed("player", "set_volume", err, "volume", a.state.Settings.Volume)
	}
	if err := a.player.SetEqualizer(runCtx, a.state.Settings.Equalizer); err != nil {
		if runCtx.Err() != nil {
			return nil
		}
		return failed("player", "set_equalizer", fmt.Errorf("set initial equalizer: %w", err), "preset", a.state.Settings.Equalizer)
	}
	a.logger.Debug("loading library", "component", "library", "operation", "load")
	tracks, err := a.library.Load(runCtx)
	if err != nil {
		if runCtx.Err() != nil {
			stopReason = "cancelled"
			return nil
		}
		err = a.apply(runCtx, LibraryLoadFailed{Err: fmt.Errorf("load library: %w", err)})
	} else {
		err = a.apply(runCtx, LibraryLoaded{Tracks: tracks})
	}
	if err != nil {
		return err
	}
	if a.state.Error == "" {
		if err := a.restoreLastTrack(runCtx); err != nil {
			return err
		}
	}
	if runCtx.Err() != nil {
		stopReason = "cancelled"
		return nil
	}

	inputEvents := make(chan Event, 16)
	inputResult := make(chan error, 1)
	inputWorker.Add(1)
	go func() {
		defer inputWorker.Done()
		err := a.input.Run(runCtx, inputEvents)
		close(inputEvents)
		inputResult <- err
	}()

	playerEvents := a.player.Events()
	var inputEventStream <-chan Event = inputEvents
	var inputResultStream <-chan error = inputResult
	for {
		// EOF drains buffered events and an in-flight explicit refresh.
		// Quit or cancellation can still stop the worker.
		if inputEventStream == nil && inputResultStream == nil && !a.state.Library.Refreshing {
			select {
			case event, ok := <-playerEvents:
				if !ok {
					return failed("player", "events", fmt.Errorf("player event stream closed"))
				}
				if err := a.apply(runCtx, event); err != nil {
					return err
				}
			default:
				return nil
			}
			continue
		}
		select {
		case <-runCtx.Done():
			stopReason = "cancelled"
			return nil
		case <-a.sleepWakeChannel():
			a.stopSleepWake()
			if err := a.apply(runCtx, sleepTimerTick{}); err != nil {
				return err
			}
		case event := <-a.refreshResults:
			if runCtx.Err() != nil {
				stopReason = "cancelled"
				return nil
			}
			if err := a.apply(runCtx, event); err != nil {
				return err
			}
		case <-a.settingsTimer.C:
			a.settingsSavePending = false
			if err := a.flushSettings(runCtx); err != nil {
				if runCtx.Err() != nil {
					return nil
				}
				return err
			}
		case err := <-inputResultStream:
			inputResultStream = nil
			if err != nil && runCtx.Err() == nil {
				return failed("input", "read", err)
			}
		case event, ok := <-inputEventStream:
			if !ok {
				inputEventStream = nil
				continue
			}
			if _, quit := event.(QuitRequested); quit {
				stopReason = "quit"
				return nil
			}
			if err := a.apply(runCtx, event); err != nil {
				return err
			}
		case event, ok := <-playerEvents:
			if !ok {
				return failed("player", "events", fmt.Errorf("player event stream closed"))
			}
			if err := a.apply(runCtx, event); err != nil {
				return err
			}
		}
	}
}

func (a *App) apply(ctx context.Context, event Event) error {
	if err := a.update(ctx, event); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return nil
	}
	a.updateArtwork(ctx)
	return a.render()
}

// update applies an event and its commands without rendering intermediate states.
func (a *App) update(ctx context.Context, event Event) error {
	return a.updateSleep(ctx, event)
}

func (a *App) process(ctx context.Context, event Event) error {
	if volume, ok := event.(SystemVolumeChanged); ok {
		if a.systemVolume != nil {
			if err := a.systemVolume(ctx, volume.Delta); err != nil && ctx.Err() == nil {
				a.logger.Warn("system volume adjustment failed", "error", err)
			}
			return nil
		}
		event = VolumeChanged{Delta: volume.Delta}
	}
	a.logEvent(event)
	previous := a.state.Settings
	next, commands := Reduce(a.state, event)
	a.state = next
	if previous.LastTrackID != next.Settings.LastTrackID || previous.LastPosition != next.Settings.LastPosition {
		a.schedulePlaybackCheckpoint()
	}
	for _, command := range commands {
		if err := a.execute(ctx, command); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
	}
	return nil
}

func (a *App) execute(ctx context.Context, command command) error {
	switch c := command.(type) {
	case setSleepTimer:
		return a.update(ctx, SleepTimerChanged{Duration: c.duration})
	case playTrack:
		if err := a.player.Play(ctx, c.track); err != nil {
			return failed("player", "play", err, "track_id", c.track.ID)
		}
		a.logger.Info("play requested", "component", "player", "operation", "play", "track_id", c.track.ID)
	case pausePlayback:
		if err := a.player.Pause(ctx); err != nil {
			return failed("player", "pause", err, "track_id", a.state.Player.Track.ID)
		}
		a.logger.Info("pause requested", "component", "player", "operation", "pause", "track_id", a.state.Player.Track.ID)
	case resumePlayback:
		if err := a.player.Resume(ctx); err != nil {
			return failed("player", "resume", err, "track_id", a.state.Player.Track.ID)
		}
		a.logger.Info("resume requested", "component", "player", "operation", "resume", "track_id", a.state.Player.Track.ID)
	case seekAbsolute:
		if err := a.player.SeekTo(ctx, c.trackID, c.position); err != nil {
			return failed("player", "seek", err, "track_id", c.trackID, "position_ms", c.position.Milliseconds())
		}
	case seekPlayback:
		if err := a.player.Seek(ctx, c.delta); err != nil {
			return failed("player", "seek", err, "track_id", a.state.Player.Track.ID, "delta_ms", c.delta.Milliseconds())
		}
		a.logger.Debug("seek requested", "component", "player", "operation", "seek", "track_id", a.state.Player.Track.ID, "delta_ms", c.delta.Milliseconds())
	case setVolume:
		if err := a.player.SetVolume(ctx, c.volume); err != nil {
			return failed("player", "set_volume", err, "volume", c.volume)
		}
		a.logger.Info("volume changed", "component", "player", "operation", "set_volume", "volume", c.volume)
	case setEqualizer:
		if err := a.player.SetEqualizer(ctx, c.preset); err != nil {
			return failed("player", "set_equalizer", fmt.Errorf("set equalizer: %w", err), "preset", c.preset)
		}
	case saveSettings:
		a.settingsTimer.Stop()
		a.settingsSavePending = false
		if a.state.Settings != a.savedSettings {
			a.settingsTimer.Reset(500 * time.Millisecond)
			a.settingsSavePending = true
		}
	case cycleTheme:
		return a.reloadThemes(ctx, true)
	case refreshLibrary:
		a.logger.Debug("refreshing library", "component", "library", "operation", "refresh")
		a.refreshWorker.Add(1)
		go func() {
			defer a.refreshWorker.Done()
			tracks, err := a.library.Refresh(ctx)
			if ctx.Err() != nil {
				return
			}
			var result Event = LibraryLoaded{Tracks: tracks}
			if err != nil {
				result = LibraryLoadFailed{Err: fmt.Errorf("update library: %w", err)}
			}
			select {
			case a.refreshResults <- result:
			case <-ctx.Done():
			}
		}()
	}
	return nil
}

// restoreLastTrack runs once, after loading settings and the saved library.
// The adapter confirms the decoder's actual duration and position without
// starting playback. A stale index or unreadable track is recoverable.
// Load at most once per track while a cover theme is active; UI never reads files.
func (a *App) updateArtwork(ctx context.Context) {
	t := a.state.SelectedTheme()
	if t == nil {
		defaultTheme := theme.Default()
		t = &defaultTheme
	}
	if t.NowPlaying.Artwork != "cover" || !a.state.Player.HasTrack || a.loadArtwork == nil {
		a.state.Artwork = nil
		a.artworkLoaded = false
		return
	}
	track := a.state.Player.Track
	if a.artworkLoaded && a.artworkTrack == track.ID {
		return
	}
	a.state.Artwork = a.loadArtwork(ctx, track)
	a.artworkTrack = track.ID
	a.artworkLoaded = true
}

// requestTrackArtwork loads a bounded window asynchronously so list rendering
// never performs filesystem or metadata I/O.
func (a *App) requestTrackArtwork(ctx context.Context) {
	if a.state.Screen != ScreenTracks || a.loadArtwork == nil || a.workerResults == nil {
		return
	}
	tracks := a.state.Library.Tracks
	if len(tracks) == 0 {
		return
	}
	selected := clamp(a.state.Navigation.TrackIndex, 0, len(tracks)-1)
	start := max(0, selected-11)
	if offset := a.state.Navigation.TrackScrollOffset; offset >= 0 && offset <= selected && selected < offset+12 {
		start = offset
	}
	end := min(len(tracks), start+14)
	wanted := make(map[music.TrackID]bool, end-start)
	for _, track := range tracks[start:end] {
		wanted[track.ID] = true
	}
	if a.state.Player.HasTrack {
		for _, track := range tracks {
			if track.ID == a.state.Player.Track.ID {
				wanted[track.ID] = true
				break
			}
		}
	}

	artwork := make(map[music.TrackID]image.Image, len(wanted))
	for id, art := range a.state.Library.Artwork {
		if wanted[id] {
			artwork[id] = art
		}
	}
	a.state.Library.Artwork = artwork
	for id := range a.trackArtworkLoaded {
		if !wanted[id] {
			delete(a.trackArtworkLoaded, id)
		}
	}
	if a.trackArtworkRunning {
		return
	}

	var pending []music.Track
	for _, track := range tracks[start:end] {
		if a.trackArtworkLoaded[track.ID] || a.trackArtworkPending[track.ID] {
			continue
		}
		pending = append(pending, track)
	}
	if a.state.Player.HasTrack && wanted[a.state.Player.Track.ID] &&
		!a.trackArtworkLoaded[a.state.Player.Track.ID] && !a.trackArtworkPending[a.state.Player.Track.ID] {
		for _, track := range tracks {
			if track.ID == a.state.Player.Track.ID {
				pending = append(pending, track)
				break
			}
		}
	}
	if len(pending) == 0 {
		return
	}
	if a.trackArtworkPending == nil {
		a.trackArtworkPending = make(map[music.TrackID]bool)
	}
	for _, track := range pending {
		a.trackArtworkPending[track.ID] = true
	}
	a.trackArtworkRunning = true
	a.backgroundWorkers.Add(1)
	go func() {
		defer a.backgroundWorkers.Done()
		for _, track := range pending {
			if ctx.Err() != nil {
				return
			}
			event := TrackArtworkLoaded{TrackID: track.ID, Artwork: a.loadArtwork(ctx, track)}
			select {
			case a.workerResults <- event:
			case <-ctx.Done():
				return
			}
		}
		select {
		case a.workerResults <- TrackArtworkBatchFinished{}:
		case <-ctx.Done():
		}
	}()
}

func (a *App) wantsTrackArtwork(id music.TrackID) bool {
	if a.state.Screen != ScreenTracks || id == "" {
		return false
	}
	tracks := a.state.Library.Tracks
	if len(tracks) == 0 {
		return false
	}
	if a.state.Player.HasTrack && a.state.Player.Track.ID == id {
		return true
	}
	selected := clamp(a.state.Navigation.TrackIndex, 0, len(tracks)-1)
	start := max(0, selected-11)
	end := min(len(tracks), start+14)
	for _, track := range tracks[start:end] {
		if track.ID == id {
			return true
		}
	}
	return false
}

func (a *App) reloadThemes(ctx context.Context, cycle bool) error {
	if a.loadThemes == nil {
		return nil
	}
	entries, err := a.loadThemes()
	if err != nil {
		a.logger.Warn("load themes failed", "component", "theme", "error", err)
		entries = nil
	}
	return a.update(ctx, ThemesLoaded{Entries: entries, Cycle: cycle})
}

func (a *App) restoreLastTrack(ctx context.Context) error {
	settings := a.state.Settings
	if settings.LastTrackID == "" {
		return nil
	}
	index := trackIndex(a.state.Library.Tracks, settings.LastTrackID)
	if index < 0 {
		return a.apply(ctx, PlaybackRestoreFailed{Err: errors.New("saved track is no longer in the library")})
	}
	track, position, err := a.player.RestorePaused(ctx, a.state.Library.Tracks[index], settings.LastPosition)
	if ctx.Err() != nil {
		return nil
	}
	if err != nil {
		return a.apply(ctx, PlaybackRestoreFailed{Err: fmt.Errorf("restore last track: %w", err)})
	}
	return a.apply(ctx, PlaybackRestored{Track: track, Position: position})
}

// Progress events arrive four times per second. Schedule a bounded checkpoint
// without extending the deadline on each event. Settings changes still use
// their existing debounce, and shutdown flushes the latest known position.
func (a *App) schedulePlaybackCheckpoint() {
	if a.settingsTimer != nil && !a.settingsSavePending && a.state.Settings != a.savedSettings {
		a.settingsTimer.Reset(5 * time.Second)
		a.settingsSavePending = true
	}
}

func (a *App) flushSettings(ctx context.Context) error {
	settings := a.state.Settings
	if settings == a.savedSettings {
		return nil
	}
	if err := a.storage.SaveSettings(ctx, settings); err != nil {
		return failed("storage", "save_settings", err)
	}
	a.logger.Debug("settings saved", "component", "storage", "operation", "save_settings", "volume", settings.Volume)
	a.savedSettings = settings
	return nil
}

func (a *App) render() error {
	if err := a.ui.Render(a.state.clone()); err != nil {
		return failed("ui", "render", err)
	}
	return nil
}

func (a *App) logEvent(event Event) {
	switch e := event.(type) {
	case LibraryLoaded:
		a.logger.Info("library loaded", "component", "library", "operation", "load", "track_count", len(e.Tracks))
	case LibraryLoadFailed:
		a.logger.Warn("library load failed", "component", "library", "operation", "load", "error", e.Err)
	case PlaybackRestored:
		a.logger.Info("last track restored", "component", "player", "operation", "restore", "track_id", e.Track.ID, "position_ms", e.Position.Milliseconds())
	case PlaybackRestoreFailed:
		a.logger.Warn("last track restore failed", "component", "player", "operation", "restore", "error", e.Err)
	case PlaybackStarted:
		a.logger.Info("playback started", "component", "player", "operation", "started", "track_id", e.Track.ID)
	case PlaybackPaused:
		a.logger.Info("playback paused", "component", "player", "operation", "paused", "track_id", a.state.Player.Track.ID)
	case PlaybackResumed:
		a.logger.Info("playback resumed", "component", "player", "operation", "resumed", "track_id", a.state.Player.Track.ID)
	case TrackFinished:
		a.logger.Info("track finished", "component", "player", "operation", "finished", "track_id", a.state.Player.Track.ID)
	case NextPressed:
		a.logger.Info("next track requested", "component", "player", "operation", "next", "track_id", a.state.Player.Track.ID)
	case PreviousPressed:
		a.logger.Info("previous track requested", "component", "player", "operation", "previous", "track_id", a.state.Player.Track.ID)
	case PlaybackError:
		a.logger.Error("playback failed", "component", "player", "operation", "playback", "track_id", a.state.Player.Track.ID, "error", e.Err)
	case AudioOutputLost:
		a.logger.Warn("audio output lost", "component", "player", "operation", "output_lost", "error", e.Err)
	case AudioOutputRestored:
		a.logger.Info("audio output restored", "component", "player", "operation", "output_restored")
	}
}

type operationError struct {
	component string
	operation string
	err       error
	attrs     []any
}

func failed(component, operation string, err error, attrs ...any) error {
	return &operationError{component: component, operation: operation, err: err, attrs: attrs}
}

func (e *operationError) Error() string {
	return fmt.Sprintf("%s %s: %v", e.component, e.operation, e.err)
}

func (e *operationError) Unwrap() error { return e.err }
