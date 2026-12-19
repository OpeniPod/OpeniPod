package app

import (
	"math/rand/v2"
	"slices"

	"github.com/OpeniPod/OpeniPod/internal/music"
)

func validRepeat(mode RepeatMode) bool {
	return mode == RepeatOff || mode == RepeatAll || mode == RepeatOne
}

func nextRepeat(mode RepeatMode) RepeatMode {
	switch mode {
	case RepeatAll:
		return RepeatOne
	case RepeatOne:
		return RepeatOff
	default:
		return RepeatAll
	}
}

func (mode RepeatMode) String() string {
	switch mode {
	case RepeatAll:
		return "All"
	case RepeatOne:
		return "One"
	default:
		return "Off"
	}
}

func currentTrackID(state AppState) music.TrackID {
	if state.Player.HasTrack {
		return state.Player.Track.ID
	}
	return ""
}

func trackIndex(tracks []music.Track, id music.TrackID) int {
	return slices.IndexFunc(tracks, func(track music.Track) bool { return track.ID == id })
}

// Rebuild into a new slice, so Reduce never mutates the incoming state. The
// initial seed is chosen by App; each permutation is a pure function of state.
// An explicit selection/current track starts the pass, followed by every other
// track exactly once. The queue is session state, not a persisted setting.
func rebuildOrder(state AppState, first, avoidFirst music.TrackID) AppState {
	state.playbackOrder = nil
	state.removedFavoriteID = ""
	state.removedFavoriteIndex = 0
	if !state.Settings.Shuffle {
		return state
	}
	tracks := playbackTracks(state)
	state.shuffleGeneration++
	rng := rand.New(rand.NewPCG(state.shuffleSeed, state.shuffleGeneration))
	order := make([]music.TrackID, 0, len(tracks))
	anchor := trackIndex(tracks, first)
	if avoided := trackIndex(tracks, avoidFirst); anchor < 0 && avoided >= 0 && len(tracks) > 1 {
		// Pick the first track uniformly from the allowed tracks, then shuffle
		// the remainder. A fixed swap after shuffling would bias the order.
		anchor = rng.IntN(len(tracks) - 1)
		if anchor >= avoided {
			anchor++
		}
		first = tracks[anchor].ID
	}
	if anchor >= 0 {
		order = append(order, first)
	}
	for i, track := range tracks {
		if i != anchor {
			order = append(order, track.ID)
		}
	}
	offset := 0
	if anchor >= 0 {
		offset = 1
	}
	rng.Shuffle(len(order)-offset, func(i, j int) {
		order[i+offset], order[j+offset] = order[j+offset], order[i+offset]
	})
	state.playbackOrder = order
	return state
}

// A removed favorite leaves a gap at the index of the next song. The
// previous song is one position earlier. An unknown ID starts a fresh pass.
func positionInPass(state AppState, tracks []music.Track, id music.TrackID) (index int, present bool) {
	if state.Settings.Shuffle {
		if i := slices.Index(state.playbackOrder, id); i >= 0 {
			return i, true
		}
		if state.PlaybackSource == PlaybackLikes && id != "" && id == state.removedFavoriteID {
			return clamp(state.removedFavoriteIndex, 0, len(tracks)), false
		}
		return -1, false
	}
	if i := trackIndex(tracks, id); i >= 0 {
		return i, true
	}
	if state.PlaybackSource == PlaybackLikes && id != "" {
		// Favorites retain library order. Walk both lists once to find
		// the former position, even if other songs have changed since.
		gap := 0
		for _, track := range state.Library.Tracks {
			if track.ID == id {
				return gap, false
			}
			if gap < len(tracks) && track.ID == tracks[gap].ID {
				gap++
			}
		}
	}
	return -1, false
}

func trackAtPlaybackIndex(state AppState, tracks []music.Track, index int) music.Track {
	if state.Settings.Shuffle {
		index = trackIndex(tracks, state.playbackOrder[index])
	}
	return tracks[index]
}

// Manual navigation wraps in the current order regardless of repeat mode.
func stepTrack(state AppState, delta int) (AppState, []command) {
	tracks := playbackTracks(state)
	if len(tracks) == 0 {
		return state, nil
	}
	id := currentTrackID(state)
	if state.Settings.Shuffle && len(state.playbackOrder) != len(tracks) {
		state = rebuildOrder(state, id, "")
	}
	index, present := positionInPass(state, tracks, id)
	if index < 0 {
		index = 0
	} else if present || delta < 0 {
		index += delta
	}
	index = (index + len(tracks)) % len(tracks)
	return startTrack(state, trackAtPlaybackIndex(state, tracks, index))
}

func finishTrack(state AppState) (AppState, []command) {
	if !state.Player.HasTrack || state.Player.Status != StatusPlaying {
		return state, nil
	}
	state.Player.Status = StatusStopped
	tracks := playbackTracks(state)
	if len(tracks) == 0 {
		return state, nil
	}
	id := currentTrackID(state)
	if state.Settings.Shuffle && len(state.playbackOrder) != len(tracks) {
		state = rebuildOrder(state, id, "")
	}
	index, present := positionInPass(state, tracks, id)
	if index < 0 {
		index = 0
	} else if present && state.Settings.Repeat != RepeatOne {
		index++
	}
	if index == len(tracks) {
		if state.Settings.Repeat != RepeatAll {
			return state, nil
		}
		state = rebuildOrder(state, "", id)
		index = 0
	}
	return startAutomaticTrack(state, trackAtPlaybackIndex(state, tracks, index))
}

// Automatic transitions must not pull the user out of Settings or Tracks.
func startAutomaticTrack(state AppState, track music.Track) (AppState, []command) {
	screen, navigation := state.Screen, state.Navigation
	state, commands := startTrack(state, track)
	state.Screen, state.Navigation = screen, navigation
	return state, commands
}
