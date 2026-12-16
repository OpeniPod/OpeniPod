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
	tracks := playbackTracks(state)
	state.playbackOrder = nil
	if !state.Settings.Shuffle {
		return state
	}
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

// Manual navigation wraps in the current order, regardless of repeat mode.
// In particular RepeatOne must not trap the user on the current track.
func stepShuffledTrack(state AppState, delta int) (AppState, []command) {
	tracks := playbackTracks(state)
	if len(tracks) == 0 {
		return state, nil
	}
	if len(state.playbackOrder) != len(tracks) {
		state = rebuildOrder(state, currentTrackID(state), "")
	}
	index := slices.Index(state.playbackOrder, currentTrackID(state))
	if index < 0 {
		index = 0
	} else {
		index = (index + delta + len(state.playbackOrder)) % len(state.playbackOrder)
	}
	return startTrack(state, tracks[trackIndex(tracks, state.playbackOrder[index])])
}

func finishTrack(state AppState) (AppState, []command) {
	if !state.Player.HasTrack || state.Player.Status != StatusPlaying {
		return state, nil
	}
	state.Player.Status = StatusStopped
	return nextTrack(state, false)
}

// nextTrack plays queued requests first. A queued track does not move the
// automatic cursor, and its occurrence later in the current pass is skipped.
func nextTrack(state AppState, manual bool) (AppState, []command) {
	state, commands := playQueuedTrack(state, manual)
	if len(commands) != 0 {
		return state, commands
	}
	tracks := playbackTracks(state)
	if len(tracks) == 0 {
		return state, nil
	}
	current := currentTrackID(state)
	if !manual && state.Settings.Repeat == RepeatOne {
		id := current
		if state.Queue.playing && trackIndex(tracks, id) < 0 {
			id = state.Queue.anchor
		}
		if index := trackIndex(tracks, id); index >= 0 {
			playingQueued := state.Queue.playing && id == current
			state, commands := startAutomaticTrack(state, tracks[index])
			state.Queue.playing = playingQueued
			return state, commands
		}
	}

	anchor := state.automaticTrackID()
	var cursor int
	if state.Settings.Shuffle {
		if len(state.playbackOrder) != len(tracks) {
			state = rebuildOrder(state, anchor, "")
		}
		cursor = slices.Index(state.playbackOrder, anchor)
	} else {
		cursor = trackIndex(tracks, anchor)
	}
	for i := cursor + 1; i < len(tracks); i++ {
		// In shuffle mode, resolve only the chosen ID to a track. A
		// library lookup per skipped request makes a long pass quadratic.
		id := tracks[i].ID
		if state.Settings.Shuffle {
			id = state.playbackOrder[i]
		}
		if !state.Queue.played[id] {
			return startNextTrack(state, trackAtPlaybackIndex(state, tracks, i), manual)
		}
	}
	if !manual && state.Settings.Repeat != RepeatAll {
		return state, nil
	}

	state.Queue.resetPass()
	if state.Settings.Shuffle && !manual {
		state = rebuildOrder(state, "", current)
	}
	return startNextTrack(state, trackAtPlaybackIndex(state, tracks, 0), manual)
}

func trackAtPlaybackIndex(state AppState, tracks []music.Track, index int) music.Track {
	if state.Settings.Shuffle {
		index = trackIndex(tracks, state.playbackOrder[index])
	}
	return tracks[index]
}

func startNextTrack(state AppState, track music.Track, manual bool) (AppState, []command) {
	if manual {
		return startTrack(state, track)
	}
	return startAutomaticTrack(state, track)
}

// Automatic transitions must not pull the user out of Settings or Tracks.
func startAutomaticTrack(state AppState, track music.Track) (AppState, []command) {
	screen, navigation := state.Screen, state.Navigation
	state, commands := startTrack(state, track)
	state.Screen, state.Navigation = screen, navigation
	return state, commands
}
