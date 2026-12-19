package app

import (
	"image"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/music"
	"github.com/OpeniPod/OpeniPod/internal/theme"
)

// Event is closed to this package so adapters can send only known application events.
type Event interface{ isEvent() }

type Scroll struct {
	Delta       int
	VisibleRows int
}

type TrackListScrolled struct{ Delta, VisibleRows int }
type TrackListScrolledTo struct{ Offset, VisibleRows, TrackCount int }
type HomeListScrolledTo struct{ Offset, VisibleRows, ItemCount int }

func (TrackListScrolled) isEvent()   {}
func (TrackListScrolledTo) isEvent() {}
func (HomeListScrolledTo) isEvent()  {}

// ItemActivated selects and activates an absolute row index. Screen lets the
// reducer ignore clicks queued from a screen that is no longer open. TrackID
// identifies the rendered track row even if a background refresh replaces it.
type ItemActivated struct {
	Screen  Screen
	Index   int
	TrackID music.TrackID
}
type SelectPressed struct{}
type BackPressed struct{}
type OpenNowPlaying struct{}
type HomeHeroActivated struct{ TrackID music.TrackID }
type PlayPausePressed struct{}
type NextPressed struct{}
type PreviousPressed struct{}

// TrackQueued appends the specified library track to the manual queue.
type TrackQueued struct{ TrackID music.TrackID }
type SeekBy struct{ Delta time.Duration }

// SeekTo identifies the track shown when the progress gesture began.
// Fraction is a position in ten-thousandths of the track duration.
type SeekTo struct {
	TrackID  music.TrackID
	Fraction int
}

const SeekFractionMax = 10000

type VolumeChanged struct{ Delta int }
type SystemVolumeChanged struct{ Delta int }

func (SystemVolumeChanged) isEvent() {}

type RepeatChanged struct{ Mode RepeatMode }
type ShuffleChanged struct{ Enabled bool }

// TrackLikeChanged sets membership by track ID so duplicate inputs are safe.
type TrackLikeChanged struct {
	TrackID music.TrackID
	Liked   bool
}

// PlayLikes starts playback in Likes. An empty ID starts from the first
// track in the current playback order.
type PlayLikes struct{ TrackID music.TrackID }

type RepeatPressed struct{}
type ShufflePressed struct{}

func (RepeatPressed) isEvent()  {}
func (ShufflePressed) isEvent() {}

type QuitRequested struct{}

// FrameRequested redraws an interface-only change without updating AppState.
type FrameRequested struct{}

func (FrameRequested) isEvent() {}

const SeekStep = 5 * time.Second

type PlaybackStarted struct{ Track music.Track }
type PlaybackPaused struct{}
type PlaybackResumed struct{}
type PlaybackPositionChanged struct {
	TrackID  music.TrackID
	Position time.Duration
}
type PlaybackRestored struct {
	Track    music.Track
	Position time.Duration
}
type PlaybackRestoreFailed struct{ Err error }
type TrackFinished struct{}
type PlaybackError struct{ Err error }
type AudioOutputLost struct{ Err error }
type AudioOutputRestored struct{}

type LibraryLoaded struct{ Tracks []music.Track }
type LibraryLoadFailed struct{ Err error }
type TrackArtworkLoaded struct {
	TrackID music.TrackID
	Artwork image.Image
}
type ThemesLoaded struct {
	Entries []theme.Entry
	Cycle   bool
}

type SettingsLoaded struct{ Settings SettingsState }

func (Scroll) isEvent()                  {}
func (ItemActivated) isEvent()           {}
func (SelectPressed) isEvent()           {}
func (BackPressed) isEvent()             {}
func (OpenNowPlaying) isEvent()          {}
func (HomeHeroActivated) isEvent()       {}
func (PlayPausePressed) isEvent()        {}
func (NextPressed) isEvent()             {}
func (PreviousPressed) isEvent()         {}
func (TrackQueued) isEvent()             {}
func (SeekTo) isEvent()                  {}
func (SeekBy) isEvent()                  {}
func (VolumeChanged) isEvent()           {}
func (RepeatChanged) isEvent()           {}
func (ShuffleChanged) isEvent()          {}
func (TrackLikeChanged) isEvent()        {}
func (PlayLikes) isEvent()               {}
func (QuitRequested) isEvent()           {}
func (PlaybackStarted) isEvent()         {}
func (PlaybackPaused) isEvent()          {}
func (PlaybackResumed) isEvent()         {}
func (PlaybackPositionChanged) isEvent() {}
func (PlaybackRestored) isEvent()        {}
func (PlaybackRestoreFailed) isEvent()   {}
func (TrackFinished) isEvent()           {}
func (PlaybackError) isEvent()           {}
func (AudioOutputLost) isEvent()         {}
func (AudioOutputRestored) isEvent()     {}
func (LibraryLoaded) isEvent()           {}
func (LibraryLoadFailed) isEvent()       {}
func (TrackArtworkLoaded) isEvent()      {}
func (ThemesLoaded) isEvent()            {}
func (SettingsLoaded) isEvent()          {}
