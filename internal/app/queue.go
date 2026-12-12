package app

import (
	"slices"

	"github.com/OpeniPod/OpeniPod/internal/music"
)

// QueueState holds the pending manual queue for the current session.
type QueueState struct {
	TrackIDs []music.TrackID

	// Keep the automatic pass's position while the manual queue plays.
	playing bool
	anchor  music.TrackID
	played  []music.TrackID
}

// UpcomingTracks previews up to limit tracks in playback order, including
// queued requests and any repeats. It does not consume the manual queue.
func (s AppState) UpcomingTracks(limit int) []music.Track {
	var tracks []music.Track
	for len(tracks) < limit {
		next, commands := nextTrack(s, false)
		if len(commands) == 0 {
			break
		}
		tracks = append(tracks, next.Player.Track)
		s = next
	}
	return tracks
}

func (q *QueueState) resetPass() {
	q.playing = false
	q.anchor = ""
	q.played = nil
}

func (s AppState) automaticTrackID() music.TrackID {
	if s.Queue.playing {
		return s.Queue.anchor
	}
	return currentTrackID(s)
}

func enqueueTrack(state AppState, id music.TrackID) AppState {
	if id != "" && trackIndex(state.Library.Tracks, id) >= 0 {
		state.Queue.TrackIDs = append(slices.Clone(state.Queue.TrackIDs), id)
	}
	return state
}

func (q *QueueState) prune(tracks []music.Track) {
	if len(q.TrackIDs) == 0 && len(q.played) == 0 {
		return
	}
	available := make(map[music.TrackID]bool, len(tracks))
	for _, track := range tracks {
		available[track.ID] = true
	}
	missing := func(id music.TrackID) bool { return !available[id] }
	q.TrackIDs = slices.DeleteFunc(slices.Clone(q.TrackIDs), missing)
	q.played = slices.DeleteFunc(slices.Clone(q.played), missing)
}

func playQueuedTrack(state AppState, manual bool) (AppState, []command) {
	for len(state.Queue.TrackIDs) > 0 {
		id := state.Queue.TrackIDs[0]
		state.Queue.TrackIDs = state.Queue.TrackIDs[1:]
		if len(state.Queue.TrackIDs) == 0 {
			state.Queue.TrackIDs = nil
		}
		index := trackIndex(state.Library.Tracks, id)
		if index < 0 {
			continue
		}
		anchor := state.automaticTrackID()
		state, commands := startNextTrack(state, state.Library.Tracks[index], manual)
		state.Queue.playing, state.Queue.anchor = true, anchor
		if !slices.Contains(state.Queue.played, id) {
			state.Queue.played = append(slices.Clone(state.Queue.played), id)
		}
		return state, commands
	}
	return state, nil
}
