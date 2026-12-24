package app

import (
	"maps"
	"slices"

	"github.com/OpeniPod/OpeniPod/internal/music"
)

// QueueState holds the pending manual queue for the current session.
type QueueState struct {
	TrackIDs []music.TrackID

	// Keep the automatic pass's position while the manual queue plays.
	playing bool
	anchor  music.TrackID
	played  map[music.TrackID]bool
}

// QueueEntry distinguishes explicit requests from the automatic lookahead.
type QueueEntry struct {
	Track  music.Track
	Manual bool
}

// QueueEntries shows the entire manual FIFO and at most one page of
// automatic choices. Resolve long queues in one pass over the library.
func (s AppState) QueueEntries() []QueueEntry {
	const previewLimit = 10
	entries := make([]QueueEntry, 0, len(s.Queue.TrackIDs)+previewLimit)
	if len(s.Queue.TrackIDs) > 0 {
		pending := make(map[music.TrackID]int, len(s.Queue.TrackIDs))
		for _, id := range s.Queue.TrackIDs {
			pending[id] = -1
		}
		for i, track := range s.Library.Tracks {
			if _, ok := pending[track.ID]; ok {
				pending[track.ID] = i
			}
		}
		// Simulate the end of the FIFO on this value copy. Neither opening
		// Queue nor paging through it should advance the live playback pass.
		anchor := s.automaticTrackID()
		s.Queue.clonePlayed(len(pending))
		for _, id := range s.Queue.TrackIDs {
			index := pending[id]
			if index < 0 {
				continue
			}
			track := s.Library.Tracks[index]
			entries = append(entries, QueueEntry{Track: track, Manual: true})
			s.Queue.played[id] = true
			s.Queue.playing, s.Queue.anchor = true, anchor
			s.Player.Track, s.Player.HasTrack = track, true
		}
		s.Queue.TrackIDs = nil
	}
	// Resolve the collection once for the lookahead. Repeatedly sorting
	// the same album or filtering Favorites for every row stalls scrolling.
	// Keep the full library to locate a removed favorite in library order.
	tracks := playbackTracks(s)
	limit := min(previewLimit, len(tracks))
	if s.Settings.Repeat == RepeatOne {
		limit = min(limit, 1)
	}
	for range limit {
		next, commands := nextInPass(s, tracks, false)
		if len(commands) == 0 {
			break
		}
		entries = append(entries, QueueEntry{Track: next.Player.Track})
		s = next
	}
	return entries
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

// Never add requests to the map of a previous reducer snapshot.
func (q *QueueState) clonePlayed(additional int) {
	played := make(map[music.TrackID]bool, len(q.played)+additional)
	maps.Copy(played, q.played)
	q.played = played
}

func (s AppState) automaticTrackID() music.TrackID {
	if s.Queue.playing {
		return s.Queue.anchor
	}
	return currentTrackID(s)
}

func (q QueueState) Contains(id music.TrackID) bool {
	return slices.Contains(q.TrackIDs, id)
}

func enqueueTrack(state AppState, id music.TrackID) AppState {
	if state.Queue.Contains(id) {
		return state
	}
	if id != "" && trackIndex(state.Library.Tracks, id) >= 0 {
		state.Queue.TrackIDs = append(slices.Clone(state.Queue.TrackIDs), id)
		if state.Screen == ScreenNowPlaying && state.TrackOptions == TrackOptionsMenu {
			state.TrackOptions = TrackOptionsClosed
		}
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
	q.played = maps.Clone(q.played)
	maps.DeleteFunc(q.played, func(id music.TrackID, _ bool) bool { return missing(id) })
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
		state, commands := beginPlayback(state, state.Library.Tracks[index], manual)
		state.Queue.playing, state.Queue.anchor = true, anchor
		if !state.Queue.played[id] {
			state.Queue.clonePlayed(1)
			state.Queue.played[id] = true
		}
		return state, commands
	}
	return state, nil
}
