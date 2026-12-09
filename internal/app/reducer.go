package app

import (
	"time"

	"github.com/OpeniPod/OpeniPod/internal/music"
)

type command interface{ isCommand() }

type playTrack struct{ track music.Track }
type pausePlayback struct{}
type resumePlayback struct{}
type seekPlayback struct{ delta time.Duration }
type seekAbsolute struct {
	trackID  music.TrackID
	position time.Duration
}
type setVolume struct{ volume int }
type setEqualizer struct{ preset EqualizerPreset }
type saveSettings struct{}
type refreshLibrary struct{}
type cycleTheme struct{}

func (playTrack) isCommand()      {}
func (pausePlayback) isCommand()  {}
func (resumePlayback) isCommand() {}
func (seekAbsolute) isCommand()   {}
func (seekPlayback) isCommand()   {}
func (setVolume) isCommand()      {}
func (setEqualizer) isCommand()   {}
func (saveSettings) isCommand()   {}
func (cycleTheme) isCommand()     {}
func (refreshLibrary) isCommand() {}

// Reduce computes a state transition and its side effects without performing I/O.
func Reduce(state AppState, event Event) (AppState, []command) {
	switch e := event.(type) {
	case SearchOpened:
		if state.Screen != ScreenTracks && state.Screen != ScreenSearch {
			break
		}
		state.Screen = ScreenSearch
		state.Search.Editing = true
		return refreshSearch(state, true), nil
	case SearchFocused:
		if state.Screen == ScreenSearch {
			state.Search.Editing = true
		}
	case SearchEditingFinished:
		if state.Screen == ScreenSearch {
			state.Search.Editing = false
		}
	case SearchKeyboardChanged:
		if state.Screen == ScreenSearch && state.Search.Editing && e.Keyboard <= SearchKeyboardSymbols {
			state.Search.Keyboard = e.Keyboard
		}
	case SearchCleared:
		if state.Screen == ScreenSearch {
			state.Search.Query = ""
			state.Search.Editing = true
			return refreshSearch(state, false), nil
		}
	case SearchBackspace:
		if state.Screen == ScreenSearch && state.Search.Editing {
			runes := []rune(state.Search.Query)
			if len(runes) > 0 {
				state.Search.Query = string(runes[:len(runes)-1])
				return refreshSearch(state, false), nil
			}
		}
	case TextEntered:
		if state.Screen == ScreenSearch && state.Search.Editing {
			query := appendSearchText(state.Search.Query, e.Text)
			if query != state.Search.Query {
				state.Search.Query = query
				return refreshSearch(state, false), nil
			}
		} else if e.Shortcut != nil {
			return Reduce(state, e.Shortcut)
		}
	case sleepTimerSet:
		if !validSleepDuration(e.duration) {
			break
		}
		state.SleepTimer = SleepTimerState{}
		if e.duration > 0 {
			state.SleepTimer = SleepTimerState{Duration: e.duration, Remaining: e.duration, Deadline: e.now.Add(e.duration)}
		}
	case sleepTimerTick:
		return tickSleepTimer(state, e.now)
	case Scroll:
		switch state.Screen {
		case ScreenHome:
			state.Navigation.HomeIndex = clamp(state.Navigation.HomeIndex+e.Delta, 0, state.HomeItemCount()-1)
		case ScreenTracks:
			state.Navigation.TrackIndex = clamp(state.Navigation.TrackIndex+e.Delta, 0, max(0, len(state.Library.Tracks)-1))
		case ScreenSearch:
			state.Search.Editing = false
			state.Search.Index = clamp(state.Search.Index+e.Delta, 0, max(0, len(state.Search.Results)-1))
		case ScreenSettings:
			state.Navigation.SettingsIndex = clamp(state.Navigation.SettingsIndex+e.Delta, 0, state.SettingsItemCount()-1)
		}
	case ItemActivated:
		if e.Screen != state.Screen {
			break
		}
		valid := false
		switch state.Screen {
		case ScreenHome:
			if e.Index < 0 || e.Index >= state.HomeItemCount() ||
				(e.Index == HomeContinueListening && e.TrackID != state.Player.Track.ID) {
				break
			}
			state.Navigation.HomeIndex = e.Index
			valid = true
		case ScreenTracks:
			if e.Index < 0 || e.Index >= len(state.Library.Tracks) ||
				state.Library.Tracks[e.Index].ID != e.TrackID {
				break
			}
			state.Navigation.TrackIndex = e.Index
			valid = true
		case ScreenSettings:
			if e.Index < 0 || e.Index >= state.SettingsItemCount() {
				break
			}
			state.Navigation.SettingsIndex = e.Index
			valid = true
		case ScreenSearch:
			if e.Index < 0 || e.Index >= len(state.Search.Results) || state.Search.Results[e.Index].ID != e.TrackID {
				break
			}
			state.Search.Index = e.Index
			state.Search.Editing = false
			valid = true
		}
		if !valid {
			break
		}
		return Reduce(state, SelectPressed{})
	case SelectPressed:
		switch state.Screen {
		case ScreenHome:
			switch state.Navigation.HomeIndex {
			case 0:
				state.Screen = ScreenTracks
			case 1:
				state.Screen = ScreenNowPlaying
			case 2:
				state.Screen = ScreenSettings
			case HomeContinueListening:
				if state.CanContinueListening() {
					state.sleepExpired = false
					state.resumePending = true
					state.Screen = ScreenNowPlaying
					return state, []command{resumePlayback{}}
				}
			}
		case ScreenSettings:
			switch state.Navigation.SettingsIndex {
			case SettingsUpdateLibrary:
				if state.Library.Refreshing {
					break
				}
				state.Library.Refreshing = true
				state.Error = ""
				return state, []command{refreshLibrary{}}
			case SettingsEqualizer:
				preset := EqualizerOff
				switch state.Settings.Equalizer {
				case EqualizerOff:
					preset = EqualizerBassBoost
				case EqualizerBassBoost:
					preset = EqualizerVocal
				}
				state.Settings.Equalizer = preset
				return state, []command{setEqualizer{preset}, saveSettings{}}
			case SettingsVolume:
				return Reduce(state, VolumeChanged{Delta: 10})
			case SettingsRepeat:
				return Reduce(state, RepeatChanged{Mode: nextRepeat(state.Settings.Repeat)})
			case SettingsShuffle:
				return Reduce(state, ShuffleChanged{Enabled: !state.Settings.Shuffle})
			case SettingsSleepTimer:
				return state, []command{setSleepTimer{nextSleepDuration(state.SleepTimer.Duration)}}
			case SettingsThemes:
				if state.ThemesEnabled {
					return state, []command{cycleTheme{}}
				}
			}
		case ScreenTracks:
			if len(state.Library.Tracks) > 0 {
				state.sleepExpired = false
				track := state.Library.Tracks[state.Navigation.TrackIndex]
				if state.Settings.Shuffle {
					state = rebuildOrder(state, track.ID, "")
				}
				return startTrack(state, track)
			}
		case ScreenSearch:
			if state.Search.Editing {
				state.Search.Editing = false
				break
			}
			if state.Search.Index >= 0 && state.Search.Index < len(state.Search.Results) {
				track := state.Search.Results[state.Search.Index]
				if index := trackIndex(state.Library.Tracks, track.ID); index >= 0 {
					state.Navigation.TrackIndex = index
					state.sleepExpired = false
					if state.Settings.Shuffle {
						state = rebuildOrder(state, track.ID, "")
					}
					return startTrack(state, track)
				}
			}
		}
	case BackPressed:
		if state.Screen == ScreenSearch {
			state.Screen = ScreenTracks
			state.Search.Editing = false
			return state, nil
		}
		state.Screen = ScreenHome
		state.Navigation.HomeIndex = clamp(state.Navigation.HomeIndex, 0, state.HomeItemCount()-1)
	case PlayPausePressed:
		state.sleepExpired = false
		switch state.Player.Status {
		case StatusPlaying:
			return state, []command{pausePlayback{}}
		case StatusPaused:
			state.resumePending = true
			return state, []command{resumePlayback{}}
		case StatusStopped:
			if state.Player.HasTrack {
				if state.Settings.Shuffle {
					state = rebuildOrder(state, state.Player.Track.ID, "")
				}
				return startTrack(state, state.Player.Track)
			}
		}
	case NextPressed:
		state.sleepExpired = false
		return stepTrack(state, 1)
	case PreviousPressed:
		state.sleepExpired = false
		return stepTrack(state, -1)
	case SeekTo:
		if state.Screen != ScreenNowPlaying ||
			!state.Player.HasTrack || e.TrackID == "" || e.TrackID != state.Player.Track.ID ||
			state.Player.Track.Duration <= 0 ||
			(state.Player.Status != StatusPlaying && state.Player.Status != StatusPaused) ||
			e.Fraction < 0 || e.Fraction > SeekFractionMax {
			break
		}
		// Split the multiplication to avoid overflowing time.Duration.
		d := state.Player.Track.Duration
		f := time.Duration(e.Fraction)
		target := (d/SeekFractionMax)*f + (d%SeekFractionMax)*f/SeekFractionMax
		return state, []command{seekAbsolute{trackID: e.TrackID, position: target}}
	case SeekBy:
		if state.Screen == ScreenSearch && state.Search.Editing {
			break
		}
		return seek(state, e.Delta)
	case VolumeChanged:
		volume := clamp(state.Settings.Volume+e.Delta, 0, 100)
		if volume != state.Settings.Volume {
			state.Settings.Volume = volume
			return state, []command{setVolume{volume}, saveSettings{}}
		}
	case RepeatChanged:
		if validRepeat(e.Mode) && e.Mode != state.Settings.Repeat {
			state.Settings.Repeat = e.Mode
			return state, []command{saveSettings{}}
		}
	case ShuffleChanged:
		if e.Enabled != state.Settings.Shuffle {
			state.Settings.Shuffle = e.Enabled
			state = rebuildOrder(state, currentTrackID(state), "")
			return state, []command{saveSettings{}}
		}
	case ThemesLoaded:
		state.Themes = append(state.Themes[:0:0], e.Entries...)
		previous := state.Settings.ThemeID
		index := -1
		for i, entry := range state.Themes {
			if entry.ID == previous {
				index = i
				break
			}
		}
		if e.Cycle {
			index++
		}
		state.Settings.ThemeID = ""
		if index >= 0 && index < len(state.Themes) {
			state.Settings.ThemeID = state.Themes[index].ID
		}
		if state.Settings.ThemeID != previous {
			return state, []command{saveSettings{}}
		}
	case SettingsLoaded:
		settings := e.Settings
		settings.Volume = clamp(settings.Volume, 0, 100)
		if !settings.Equalizer.Valid() {
			settings.Equalizer = EqualizerOff
		}
		if !validRepeat(settings.Repeat) {
			settings.Repeat = RepeatOff
		}
		if settings.LastTrackID == "" || settings.LastPosition < 0 {
			settings.LastPosition = 0
		}
		state.Settings = settings
		state = rebuildOrder(state, currentTrackID(state), "")
	case LibraryLoaded:
		if !state.Library.Refreshing {
			state.Error = ""
		}
		state.Library.Refreshing = false
		selectedID := music.TrackID("")
		if index := state.Navigation.TrackIndex; index >= 0 && index < len(state.Library.Tracks) {
			selectedID = state.Library.Tracks[index].ID
		}
		state.Library.Tracks = append([]music.Track(nil), e.Tracks...)
		state.Navigation.TrackIndex = clamp(state.Navigation.TrackIndex, 0, max(0, len(e.Tracks)-1))
		if selectedID != "" {
			if index := trackIndex(e.Tracks, selectedID); index >= 0 {
				state.Navigation.TrackIndex = index
			}
		}
		state = rebuildOrder(state, currentTrackID(state), "")
		if state.Search.Results != nil || state.Screen == ScreenSearch {
			state = refreshSearch(state, true)
		}
	case LibraryLoadFailed:
		state.Library.Refreshing = false
		state.Error = e.Err.Error()
	case PlaybackStarted:
		if state.Player.Status == StatusStarting && state.Player.HasTrack && state.Player.Track.ID != e.Track.ID {
			// A quick manual switch can leave the old confirmation queued.
			break
		}
		state.Player.Track = e.Track
		state.resumePending = false
		state.Player.HasTrack = true
		state.Player.Status = StatusPlaying
		state.Player.Position = 0
		state.Settings.LastTrackID = e.Track.ID
		state.Settings.LastPosition = 0
		state.Error = ""
		if state.sleepExpired {
			return state, []command{pausePlayback{}}
		}
	case PlaybackRestored:
		state.Player.Track = e.Track
		state.Player.HasTrack = true
		state.Player.Status = StatusPaused
		state.Player.Position = max(0, e.Position)
		state.Settings.LastTrackID = e.Track.ID
		state.Settings.LastPosition = state.Player.Position
		state.Screen = ScreenHome
		state.Navigation.HomeIndex = HomeContinueListening
		if index := trackIndex(state.Library.Tracks, e.Track.ID); index >= 0 {
			state.Navigation.TrackIndex = index
		}
		state = rebuildOrder(state, e.Track.ID, "")
		state.Error = ""
	case PlaybackRestoreFailed:
		state.Player = PlayerState{OutputError: state.Player.OutputError}
		state.Settings.LastTrackID = ""
		state.Settings.LastPosition = 0
		state.Error = e.Err.Error()
	case PlaybackPaused:
		if state.Player.Status == StatusStarting {
			break
		}
		state.Player.Status = StatusPaused
	case PlaybackResumed:
		if state.Player.Status == StatusStarting {
			break
		}
		state.resumePending = false
		if state.sleepExpired {
			return state, nil
		}
		state.Player.Status = StatusPlaying
	case PlaybackPositionChanged:
		if state.Player.Status == StatusStarting ||
			(e.TrackID != "" && (!state.Player.HasTrack || e.TrackID != state.Player.Track.ID)) {
			break
		}
		state.Player.Position = max(0, e.Position)
		if state.Player.HasTrack && state.Settings.LastTrackID != "" &&
			state.Player.Track.ID == state.Settings.LastTrackID &&
			(state.Player.Status == StatusPlaying || state.Player.Status == StatusPaused) {
			state.Settings.LastPosition = state.Player.Position
		}
	case TrackFinished:
		if state.sleepExpired {
			state.Player.Status = StatusStopped
			return state, nil
		}
		if state.Player.Status == StatusPlaying && state.Player.HasTrack &&
			state.Player.Track.ID == state.Settings.LastTrackID {
			// A completed track can be played again from its beginning.
			state.Settings.LastPosition = 0
		}
		return finishTrack(state)
	case PlaybackError:
		state.resumePending = false
		state.Player.Status = StatusStopped
		state.Error = e.Err.Error()
	case AudioOutputLost:
		state.Player.OutputError = e.Err.Error()
	case AudioOutputRestored:
		state.Player.OutputError = ""
	}
	state.Navigation.HomeIndex = clamp(state.Navigation.HomeIndex, 0, state.HomeItemCount()-1)
	return state, nil
}

func seek(state AppState, delta time.Duration) (AppState, []command) {
	if !state.Player.HasTrack ||
		(state.Player.Status != StatusPlaying && state.Player.Status != StatusPaused) || delta == 0 {
		return state, nil
	}
	return state, []command{seekPlayback{delta: delta}}
}

func startTrack(state AppState, track music.Track) (AppState, []command) {
	state.resumePending = false
	state.Screen = ScreenNowPlaying
	state.Player.Track = track
	state.Player.HasTrack = true
	state.Player.Status = StatusStarting
	state.Player.Position = 0
	state.Error = ""
	if index := trackIndex(state.Library.Tracks, track.ID); index >= 0 {
		state.Navigation.TrackIndex = index
	}
	return state, []command{playTrack{track}}
}

func stepTrack(state AppState, delta int) (AppState, []command) {
	if state.Settings.Shuffle {
		return stepShuffledTrack(state, delta)
	}
	tracks := state.Library.Tracks
	if len(tracks) == 0 {
		return state, nil
	}
	index := -1
	if state.Player.HasTrack {
		for i, track := range tracks {
			if track.ID == state.Player.Track.ID {
				index = i
				break
			}
		}
	}
	if index == -1 {
		index = 0
	} else {
		index = (index + delta + len(tracks)) % len(tracks)
	}
	state.Navigation.TrackIndex = index
	return startTrack(state, tracks[index])
}

func clamp(value, low, high int) int {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}
