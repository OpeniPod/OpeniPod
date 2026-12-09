package app

import (
	"image"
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
)

type PlaybackStatus uint8

const (
	StatusStopped PlaybackStatus = iota
	StatusStarting
	StatusPlaying
	StatusPaused
)

const (
	HomeArtists           = 3
	HomeAlbums            = 4
	HomeContinueListening = 5
)

// CanContinueListening requires a successfully prepared, paused decoder whose
// track is still present in the library.
func (s AppState) CanContinueListening() bool {
	return s.Player.HasTrack && s.Player.Status == StatusPaused &&
		s.Settings.LastTrackID != "" && s.Player.Track.ID == s.Settings.LastTrackID &&
		trackIndex(s.Library.Tracks, s.Player.Track.ID) >= 0
}

func (s AppState) HomeItemCount() int {
	if s.CanContinueListening() {
		return HomeContinueListening + 1
	}
	return HomeContinueListening
}

type NavigationState struct {
	HomeIndex     int
	TrackIndex    int
	SettingsIndex int
}

type PlayerState struct {
	Track       music.Track
	HasTrack    bool
	Status      PlaybackStatus
	Position    time.Duration
	OutputError string
}

type LibraryState struct {
	Tracks     []music.Track
	Refreshing bool
}

// Keep the existing Update Library and Equalizer row indices stable.
const (
	SettingsUpdateLibrary = iota
	SettingsEqualizer
	SettingsVolume
	SettingsRepeat
	SettingsShuffle
	SettingsSleepTimer
	SettingsThemes
)

type RepeatMode string

const (
	RepeatOff RepeatMode = ""
	RepeatAll RepeatMode = "all"
	RepeatOne RepeatMode = "one"
)

type SettingsState struct {
	Volume       int             `json:"volume"`
	Equalizer    EqualizerPreset `json:"equalizer,omitempty"`
	Repeat       RepeatMode      `json:"repeat,omitempty"`
	Shuffle      bool            `json:"shuffle,omitempty"`
	LastTrackID  music.TrackID   `json:"last_track_id,omitempty"`
	LastPosition time.Duration   `json:"last_position_ns,omitempty"`
	ThemeID      string          `json:"theme_id,omitempty"`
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
	if s.ThemesEnabled {
		return SettingsThemes + 1
	}
	return SettingsSleepTimer + 1
}

type AppState struct {
	// Artwork is an immutable decoded image owned by the application snapshot.
	Artwork       image.Image
	ThemesEnabled bool
	Themes        []theme.Entry
	Screen        Screen
	Navigation    NavigationState
	Player        PlayerState
	Library       LibraryState
	Settings      SettingsState
	SleepTimer    SleepTimerState
	Browse        BrowseState
	Error         string
	sleepExpired  bool
	resumePending bool

	// Session playback scope and order are not persisted. PRNG inputs keep
	// Reduce deterministic.
	albumPlayback     bool
	playbackAlbum     AlbumKey
	albumReturn       bool
	playbackOrder     []music.TrackID
	shuffleSeed       uint64
	shuffleGeneration uint64
}

func (s AppState) clone() AppState {
	s.Library.Tracks = append([]music.Track(nil), s.Library.Tracks...)
	s.Browse.Artists = append([]ArtistGroup(nil), s.Browse.Artists...)
	s.Browse.Albums = append([]AlbumGroup(nil), s.Browse.Albums...)
	s.Browse.Tracks = append([]music.Track(nil), s.Browse.Tracks...)
	s.Themes = append([]theme.Entry(nil), s.Themes...)
	s.playbackOrder = append([]music.TrackID(nil), s.playbackOrder...)
	return s
}
