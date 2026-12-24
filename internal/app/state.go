package app

import (
	"image"
	"maps"
	"slices"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/music"
	"github.com/OpeniPod/OpeniPod/internal/theme"
)

type Screen uint8

const (
	ScreenHome Screen = iota
	ScreenTracks
	ScreenNowPlaying
	ScreenSettings
	ScreenArtists
	ScreenAlbums
	ScreenAlbumTracks
	ScreenFavorites
	ScreenQueue
	ScreenSearch
)

type PlaybackStatus uint8

const (
	StatusStopped PlaybackStatus = iota
	StatusStarting
	StatusPlaying
	StatusPaused
)

const (
	HomeLibrary = iota
	HomeArtists
	HomeAlbums
	HomeFavorites
	HomeQueue
	HomeSettings
	HomeContinueListening
)

const HomeSectionCount = HomeContinueListening

// CanContinueListening requires a successfully prepared, paused decoder whose
// track is still present in the library.
func (s AppState) CanContinueListening() bool {
	return s.Player.HasTrack && s.Player.Status == StatusPaused &&
		s.Settings.LastTrackID != "" && s.Player.Track.ID == s.Settings.LastTrackID &&
		trackIndex(s.Library.Tracks, s.Player.Track.ID) >= 0 &&
		s.canPlayCurrentTrack()
}

func (s AppState) HomeItemCount() int {
	if s.CanContinueListening() {
		return HomeContinueListening + 1
	}
	return HomeContinueListening
}

type NavigationState struct {
	HomeIndex         int
	HomeScrollOffset  int
	TrackIndex        int
	TrackScrollOffset int
	FavoriteIndex     int
	QueueIndex        int
	SettingsIndex     int
}

type PlayerState struct {
	Track       music.Track
	HasTrack    bool
	Status      PlaybackStatus
	Position    time.Duration
	OutputError string
}

// TonearmTarget lets the app animate stylus contact independently of player state.
type TonearmTarget uint8

const (
	TonearmFollowPlayback TonearmTarget = iota
	TonearmOnRecord
	TonearmOffRecord
)

// TonearmTransitionDuration is shared by the UI animation and deferred playback.
const TonearmTransitionDuration = 500 * time.Millisecond

// TonearmSeekState identifies a seek so renderers can animate to its target.
type TonearmSeekState struct {
	TrackID  music.TrackID
	Position time.Duration
	Sequence uint64
}

type LibraryState struct {
	Tracks     []music.Track
	Artwork    map[music.TrackID]image.Image
	Refreshing bool
}

const (
	SettingsUpdateLibrary = iota
	SettingsVolume
	SettingsThemes
)

type RepeatMode string

const (
	RepeatOff RepeatMode = ""
	RepeatAll RepeatMode = "all"
	RepeatOne RepeatMode = "one"
)

type SettingsState struct {
	Volume             int             `json:"volume"`
	Equalizer          EqualizerPreset `json:"equalizer,omitempty"`
	Repeat             RepeatMode      `json:"repeat,omitempty"`
	Shuffle            bool            `json:"shuffle,omitempty"`
	LastTrackID        music.TrackID   `json:"last_track_id,omitempty"`
	LastPosition       time.Duration   `json:"last_position_ns,omitempty"`
	ThemeID            string          `json:"theme_id,omitempty"`
	LikedTrackIDs      []music.TrackID `json:"liked_track_ids,omitempty"`
	LastPlaybackSource PlaybackSource  `json:"last_playback_source,omitempty"`
}

// Equal compares persisted values, treating an absent list as empty.
func (s SettingsState) Equal(other SettingsState) bool {
	return s.Volume == other.Volume && s.Equalizer == other.Equalizer &&
		s.Repeat == other.Repeat && s.Shuffle == other.Shuffle &&
		s.LastTrackID == other.LastTrackID && s.LastPosition == other.LastPosition &&
		s.ThemeID == other.ThemeID && s.LastPlaybackSource == other.LastPlaybackSource &&
		slices.Equal(s.LikedTrackIDs, other.LikedTrackIDs)
}

// DefaultSettings supplies defaults, including fields absent from older files.
func DefaultSettings() SettingsState {
	return SettingsState{Volume: 50}
}

type BatteryState struct {
	Percent     int
	Known       bool
	Charging    bool
	StatusKnown bool
}

type BrightnessState struct {
	Percent int
	Known   bool
}

// ThemeEntry values are validated before entering AppState and are immutable
// for the lifetime of a render snapshot.
func (s AppState) SelectedTheme() *theme.Theme {
	for i := range s.Themes {
		if s.Themes[i].ID == s.Settings.ThemeID {
			return &s.Themes[i].Theme
		}
	}
	return nil
}

func (s AppState) SettingsItemCount() int {
	count := SettingsVolume + 1
	if s.ThemesEnabled {
		count++
	}
	if s.WiFiAvailable {
		count++
	}
	return count
}

type AppState struct {
	// Artwork is an immutable decoded image owned by the application snapshot.
	Artwork          image.Image
	ThemesEnabled    bool
	WiFiAvailable    bool
	Themes           []theme.Entry
	Screen           Screen
	Navigation       NavigationState
	Player           PlayerState
	PlaybackSource   PlaybackSource
	Queue            QueueState
	TonearmTarget    TonearmTarget
	TonearmSeek      TonearmSeekState
	Library          LibraryState
	Settings         SettingsState
	SleepTimer       SleepTimerState
	Search           SearchState
	SleepEditor      SleepEditorState
	TrackOptions     TrackOptionsPage
	Error            string
	sleepExpired     bool
	nowPlayingReturn Screen
	resumePending    bool
	Browse           BrowseState

	// Session playback scope and order are not persisted. PRNG inputs keep
	// Reduce deterministic.
	playbackAlbum     AlbumKey
	playbackOrder     []music.TrackID
	shuffleSeed       uint64
	shuffleGeneration uint64
	// This gap only preserves a shuffle pass after its current favorite is removed.
	removedFavoriteID    music.TrackID
	removedFavoriteIndex int
}

func (s AppState) clone() AppState {
	s.Library.Tracks = append([]music.Track(nil), s.Library.Tracks...)
	s.Browse.Artists = append([]ArtistGroup(nil), s.Browse.Artists...)
	s.Browse.Albums = append([]AlbumGroup(nil), s.Browse.Albums...)
	s.Browse.Tracks = append([]music.Track(nil), s.Browse.Tracks...)
	if s.Library.Artwork != nil {
		artwork := make(map[music.TrackID]image.Image, len(s.Library.Artwork))
		for id, image := range s.Library.Artwork {
			artwork[id] = image
		}
		s.Library.Artwork = artwork
	}
	s.Themes = append([]theme.Entry(nil), s.Themes...)
	s.playbackOrder = append([]music.TrackID(nil), s.playbackOrder...)
	s.Queue.TrackIDs = slices.Clone(s.Queue.TrackIDs)
	s.Queue.played = maps.Clone(s.Queue.played)
	s.Settings.LikedTrackIDs = slices.Clone(s.Settings.LikedTrackIDs)
	s.Search.Results = append([]music.Track(nil), s.Search.Results...)
	return s
}
