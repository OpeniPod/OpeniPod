package app

import (
	"image"
	"slices"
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
type openWiFi struct{}

func (openWiFi) isCommand() {}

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
	case TrackQueued:
		return enqueueTrack(state, e.TrackID), nil
	case TrackLikeChanged:
		return changeTrackLike(state, e)
	case PlayLikes:
		return playLikes(state, e.TrackID)
	case BrowseItemActivated:
		return activateBrowseItem(state, e)
	case CatalogRequested:
		return beginCatalog(state)
	case DownloadRequested:
		return beginDownload(state, e.TrackID)
	case LocalRequested:
		if state.Screen == ScreenSearch && state.Search.Online {
			return refreshSearch(state, false), nil
		}
	case catalogResult:
		return finishCatalog(state, e)
	case SearchOpened:
		if state.Screen != ScreenTracks && state.Screen != ScreenSearch {
			break
		}
		state.Screen = ScreenSearch
		state.Search.Editing = true
		return refreshSearch(state, true), nil
	case SearchFocused:
		if state.Screen == ScreenSearch {
			if state.Search.Online {
				state = refreshSearch(state, false)
			}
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
				state.Search.Query = string(runes[:max(0, len(runes)-max(1, e.Count))])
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
	case TrackListScrolled:
		return scrollTrackViewport(state, state.Navigation.TrackScrollOffset+e.Delta, e.VisibleRows), nil
	case TrackListScrolledTo:
		if e.TrackCount == len(state.Library.Tracks) {
			return scrollTrackViewport(state, e.Offset, e.VisibleRows), nil
		}
	case HomeListScrolledTo:
		if e.ItemCount == HomeSectionCount {
			return scrollHomeViewport(state, e.Offset, e.VisibleRows), nil
		}
	case TrackOptionsChanged:
		if state.Screen == ScreenNowPlaying && e.Page <= TrackOptionsEqualizer &&
			(e.Page != TrackOptionsEqualizer || state.TrackOptions == TrackOptionsMenu) {
			state.TrackOptions = e.Page
			state.SleepEditor = SleepEditorState{}
		}
	case EqualizerSelected:
		if state.Screen == ScreenNowPlaying && state.TrackOptions == TrackOptionsEqualizer && e.Preset.Valid() {
			state.TrackOptions = TrackOptionsMenu
			if e.Preset != state.Settings.Equalizer {
				state.Settings.Equalizer = e.Preset
				return state, []command{setEqualizer{e.Preset}, saveSettings{}}
			}
		}
	case SleepEditorOpened:
		if state.Screen == ScreenNowPlaying && state.TrackOptions == TrackOptionsMenu && !state.SleepEditor.Open {
			state.SleepEditor = sleepEditorFor(state.SleepTimer)
		}
	case SleepEditorAdjusted:
		if state.Screen == ScreenNowPlaying && state.SleepEditor.Open &&
			e.Part >= 0 && e.Part < len(state.SleepEditor.Parts) && e.Fraction >= 0 && e.Fraction <= SeekFractionMax {
			state.SleepEditor.Parts[e.Part] = (e.Fraction*SleepPartLimit(e.Part) + SeekFractionMax/2) / SeekFractionMax
		}
	case SleepEditorApplied, SleepEditorCleared:
		if state.Screen == ScreenNowPlaying && state.SleepEditor.Open {
			duration := state.SleepEditor.duration()
			if _, clear := event.(SleepEditorCleared); clear {
				duration = 0
			}
			state.SleepEditor = SleepEditorState{}
			return state, []command{setSleepTimer{duration}}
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
			selected := clamp(state.Navigation.HomeIndex+e.Delta, 0, state.HomeItemCount()-1)
			if e.VisibleRows > 0 && selected < HomeSectionCount {
				offset := clamp(state.Navigation.HomeScrollOffset, 0, max(0, HomeSectionCount-e.VisibleRows))
				if selected < offset {
					offset = selected
				} else if selected >= offset+e.VisibleRows {
					offset = selected - e.VisibleRows + 1
				}
				state.Navigation.HomeScrollOffset = clamp(offset, 0, max(0, HomeSectionCount-e.VisibleRows))
			}
			state.Navigation.HomeIndex = selected
		case ScreenTracks:
			trackCount := len(state.Library.Tracks)
			selected := clamp(state.Navigation.TrackIndex, 0, max(0, trackCount-1))
			if e.VisibleRows > 0 {
				maxOffset := max(0, trackCount-e.VisibleRows)
				offset := clamp(state.Navigation.TrackScrollOffset, 0, maxOffset)
				if selected < offset {
					offset = selected
				} else if selected >= offset+e.VisibleRows {
					offset = selected - e.VisibleRows + 1
				}

				selected = clamp(selected+e.Delta, 0, max(0, trackCount-1))
				if selected < offset {
					offset = selected
				} else if selected >= offset+e.VisibleRows {
					offset = selected - e.VisibleRows + 1
				}
				state.Navigation.TrackScrollOffset = clamp(offset, 0, maxOffset)
			} else {
				selected = clamp(selected+e.Delta, 0, max(0, trackCount-1))
			}
			state.Navigation.TrackIndex = selected
		case ScreenQueue:
			last := max(0, len(state.QueueEntries())-1)
			current := clamp(state.Navigation.QueueIndex, 0, last)
			state.Navigation.QueueIndex = clamp(current+e.Delta, 0, last)
		case ScreenFavorites:
			state.Navigation.FavoriteIndex = clamp(state.Navigation.FavoriteIndex+e.Delta, 0, max(0, len(state.LikedTracks())-1))
		case ScreenSearch:
			// A page swipe keeps the same viewport and keyboard focus.
			if e.VisibleRows == 0 {
				state.Search.Editing = false
			}
			state.Search.Index = clamp(state.Search.Index+e.Delta, 0, max(0, len(state.Search.Results)-1))
		case ScreenSettings:
			state.Navigation.SettingsIndex = clamp(state.Navigation.SettingsIndex+e.Delta, 0, state.SettingsItemCount()-1)
		case ScreenArtists:
			state.Browse.ArtistIndex = clamp(state.Browse.ArtistIndex+e.Delta, 0, max(0, len(state.Browse.Artists)-1))
		case ScreenAlbums:
			state.Browse.AlbumIndex = clamp(state.Browse.AlbumIndex+e.Delta, 0, max(0, len(state.Browse.Albums)-1))
		case ScreenAlbumTracks:
			state.Browse.TrackIndex = clamp(state.Browse.TrackIndex+e.Delta, 0, max(0, len(state.Browse.Tracks)-1))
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
		case ScreenFavorites:
			tracks := state.LikedTracks()
			if e.Index < 0 || e.Index >= len(tracks) || tracks[e.Index].ID != e.TrackID {
				break
			}
			state.Navigation.FavoriteIndex = e.Index
			valid = true
		case ScreenSettings:
			if e.Index < 0 || e.Index >= state.SettingsItemCount() {
				break
			}
			state.Navigation.SettingsIndex = e.Index
			valid = true
		case ScreenSearch:
			if state.Search.Online || e.Index < 0 || e.Index >= len(state.Search.Results) || state.Search.Results[e.Index].ID != e.TrackID {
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
	case OpenNowPlaying:
		if state.Player.HasTrack {
			state.openNowPlaying()
		}
	case HomeHeroActivated:
		if state.Screen != ScreenHome {
			break
		}
		if state.CanContinueListening() {
			if e.TrackID == state.Player.Track.ID {
				return Reduce(state, ItemActivated{Screen: ScreenHome, Index: HomeContinueListening, TrackID: e.TrackID})
			}
			break
		}
		if !state.Player.HasTrack && e.TrackID == "" {
			state.Screen = ScreenTracks
		} else if state.Player.HasTrack && e.TrackID == state.Player.Track.ID {
			state.openNowPlaying()
		}
	case SelectPressed:
		switch state.Screen {
		case ScreenHome:
			switch state.Navigation.HomeIndex {
			case HomeLibrary:
				state.Screen = ScreenTracks
			case HomeQueue:
				state.Screen = ScreenQueue
				state.Navigation.QueueIndex = 0
			case HomeFavorites:
				state.Screen = ScreenFavorites
			case HomeSettings:
				state.Screen = ScreenSettings
			case HomeArtists:
				return openArtists(state), nil
			case HomeAlbums:
				return openAlbums(state, false), nil
			case HomeContinueListening:
				if state.CanContinueListening() {
					state.sleepExpired = false
					state.resumePending = true
					state.openNowPlaying()
					return state, []command{resumePlayback{}}
				}
			}
		case ScreenSettings:
			if state.WiFiAvailable && state.Navigation.SettingsIndex == state.SettingsItemCount()-1 {
				return state, []command{openWiFi{}}
			}
			switch state.Navigation.SettingsIndex {
			case SettingsUpdateLibrary:
				if state.Library.Refreshing || state.Search.Downloading {
					break
				}
				state.Library.Refreshing = true
				state.Error = ""
				return state, []command{refreshLibrary{}}
			case SettingsVolume:
				return Reduce(state, VolumeChanged{Delta: 10})
			case SettingsThemes:
				if state.ThemesEnabled {
					return state, []command{cycleTheme{}}
				}
			}
		case ScreenArtists, ScreenAlbums, ScreenAlbumTracks:
			return selectBrowseItem(state)
		case ScreenTracks:
			if len(state.Library.Tracks) > 0 {
				state.Queue.resetPass()
				state.PlaybackSource = PlaybackLibrary
				state.sleepExpired = false
				track := state.Library.Tracks[state.Navigation.TrackIndex]
				if state.Settings.Shuffle {
					state = rebuildOrder(state, track.ID, "")
				}
				state.openNowPlaying()
				return startTrack(state, track)
			}
		case ScreenFavorites:
			tracks := state.LikedTracks()
			if state.Navigation.FavoriteIndex >= 0 && state.Navigation.FavoriteIndex < len(tracks) {
				track := tracks[state.Navigation.FavoriteIndex]
				state.Queue.resetPass()
				state.PlaybackSource = PlaybackLikes
				state.sleepExpired = false
				if state.Settings.Shuffle {
					state = rebuildOrder(state, track.ID, "")
				}
				state.openNowPlaying()
				return startTrack(state, track)
			}
		case ScreenSearch:
			if state.Search.Editing {
				state.Search.Editing = false
				break
			}
			if state.Search.Index >= 0 && state.Search.Index < len(state.Search.Results) {
				track := state.Search.Results[state.Search.Index]
				if state.Search.Online {
					return beginDownload(state, track.ID)
				}
				if index := trackIndex(state.Library.Tracks, track.ID); index >= 0 {
					state.Navigation.TrackIndex = index
					state.Queue.resetPass()
					state.PlaybackSource = PlaybackLibrary
					state.sleepExpired = false
					if state.Settings.Shuffle {
						state = rebuildOrder(state, track.ID, "")
					}
					state.openNowPlaying()
					return startTrack(state, track)
				}
			}
		}
	case BackPressed:
		if state.SleepEditor.Open {
			state.SleepEditor = SleepEditorState{}
			break
		}
		if state.TrackOptions == TrackOptionsEqualizer {
			state.TrackOptions = TrackOptionsMenu
			break
		}
		if state.TrackOptions == TrackOptionsMenu {
			state.TrackOptions = TrackOptionsClosed
			break
		}
		switch state.Screen {
		case ScreenAlbumTracks:
			state.Screen = ScreenAlbums
			return state, nil
		case ScreenAlbums:
			if state.Browse.FromArtist {
				state.Screen = ScreenArtists
				return state, nil
			}
		case ScreenNowPlaying:
			state.Screen = state.nowPlayingReturn
			if state.Screen == ScreenHome {
				state.Navigation.HomeIndex = clamp(state.Navigation.HomeIndex, 0, state.HomeItemCount()-1)
			}
			return state, nil
		}
		if state.Screen == ScreenSearch {
			state.Screen = ScreenTracks
			if state.Search.Online {
				state = refreshSearch(state, false)
			}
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
			if !state.canPlayCurrentTrack() {
				return nextTrack(state, true)
			}
			state.resumePending = true
			return state, []command{resumePlayback{}}
		case StatusStopped:
			if len(state.Queue.TrackIDs) > 0 {
				var commands []command
				state, commands = playQueuedTrack(state, true)
				if len(commands) != 0 {
					return state, commands
				}
			}
			if !state.canPlayCurrentTrack() {
				return nextTrack(state, true)
			}
			if state.Player.HasTrack {
				state.Queue.resetPass()
				if state.Settings.Shuffle {
					state = rebuildOrder(state, state.Player.Track.ID, "")
				}
				return startTrack(state, state.Player.Track)
			}
		}
	case NextPressed:
		state.sleepExpired = false
		return nextTrack(state, true)
	case PreviousPressed:
		state.sleepExpired = false
		return stepTrack(state, -1)
	case SeekTo:
		if (state.Screen != ScreenNowPlaying && state.Screen != ScreenHome) ||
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
	case RepeatPressed:
		if state.Screen == ScreenNowPlaying {
			return Reduce(state, RepeatChanged{Mode: nextRepeat(state.Settings.Repeat)})
		}
	case ShufflePressed:
		if state.Screen == ScreenNowPlaying {
			return Reduce(state, ShuffleChanged{Enabled: !state.Settings.Shuffle})
		}
	case RepeatChanged:
		if validRepeat(e.Mode) && e.Mode != state.Settings.Repeat {
			state.Settings.Repeat = e.Mode
			return state, []command{saveSettings{}}
		}
	case ShuffleChanged:
		if e.Enabled != state.Settings.Shuffle {
			state.Settings.Shuffle = e.Enabled
			state = rebuildOrder(state, state.automaticTrackID(), "")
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
		settings.LikedTrackIDs = normalizeLikedTracks(settings.LikedTrackIDs)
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
		if settings.LastPlaybackSource != PlaybackLikes {
			settings.LastPlaybackSource = PlaybackLibrary
		} else if !slices.Contains(settings.LikedTrackIDs, settings.LastTrackID) {
			settings.LastTrackID, settings.LastPosition = "", 0
			settings.LastPlaybackSource = PlaybackLibrary
		}
		state.Settings = settings
		state.PlaybackSource = PlaybackLibrary
		state.playbackAlbum = AlbumKey{}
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
		favoriteID := music.TrackID("")
		if favorites := state.LikedTracks(); state.Navigation.FavoriteIndex >= 0 && state.Navigation.FavoriteIndex < len(favorites) {
			favoriteID = favorites[state.Navigation.FavoriteIndex].ID
		}
		state.Library.Tracks = append([]music.Track(nil), e.Tracks...)
		state.Navigation.TrackIndex = clamp(state.Navigation.TrackIndex, 0, max(0, len(e.Tracks)-1))
		if selectedID != "" {
			if index := trackIndex(e.Tracks, selectedID); index >= 0 {
				state.Navigation.TrackIndex = index
			}
		}
		favorites := state.LikedTracks()
		state.Navigation.FavoriteIndex = clamp(state.Navigation.FavoriteIndex, 0, max(0, len(favorites)-1))
		if favoriteID != "" {
			if index := trackIndex(favorites, favoriteID); index >= 0 {
				state.Navigation.FavoriteIndex = index
			}
		}
		state.Queue.prune(state.Library.Tracks)
		state = refreshBrowse(state)
		state = rebuildOrder(state, state.automaticTrackID(), "")
		if !state.Search.Online && (state.Search.Results != nil || state.Screen == ScreenSearch) {
			state = refreshSearch(state, true)
		}
	case TrackArtworkLoaded:
		if trackIndex(state.Library.Tracks, e.TrackID) < 0 {
			break
		}
		artwork := make(map[music.TrackID]image.Image, len(state.Library.Artwork)+1)
		for id, art := range state.Library.Artwork {
			artwork[id] = art
		}
		artwork[e.TrackID] = e.Artwork
		state.Library.Artwork = artwork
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
		if state.PlaybackSource == PlaybackLikes && state.IsLiked(e.Track.ID) {
			state.Settings.LastPlaybackSource = PlaybackLikes
		} else {
			// Album playback is session-only and restores as full-library playback.
			state.Settings.LastPlaybackSource = PlaybackLibrary
		}
		state.Error = ""
		if state.sleepExpired {
			return state, []command{pausePlayback{}}
		}
	case PlaybackRestored:
		state.PlaybackSource = state.Settings.LastPlaybackSource
		state.playbackAlbum = AlbumKey{}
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
		state.PlaybackSource = PlaybackLibrary
		state.playbackAlbum = AlbumKey{}
		state.Settings.LastTrackID = ""
		state.Settings.LastPosition = 0
		state.Settings.LastPlaybackSource = PlaybackLibrary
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
	return startCollectionTrack(state, track, true)
}

// Only advancing the collection consumes a removed favorite's position.
// Explicit requests use beginPlayback directly and leave that position intact.
func startCollectionTrack(state AppState, track music.Track, manual bool) (AppState, []command) {
	state.Queue.playing = false
	state.removedFavoriteID = ""
	state.removedFavoriteIndex = 0
	return beginPlayback(state, track, manual)
}

func beginPlayback(state AppState, track music.Track, manual bool) (AppState, []command) {
	state.resumePending = false
	state.Player.Track = track
	state.Player.HasTrack = true
	state.Player.Status = StatusStarting
	state.Player.Position = 0
	state.Error = ""
	if manual {
		if index := trackIndex(state.Library.Tracks, track.ID); index >= 0 {
			state.Navigation.TrackIndex = index
		}
	}
	return state, []command{playTrack{track}}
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

func (state *AppState) openNowPlaying() {
	if state.Screen != ScreenNowPlaying {
		state.nowPlayingReturn = state.Screen
		state.Screen = ScreenNowPlaying
	}
}
