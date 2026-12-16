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
		pending := make(map[music.TrackID]music.Track, len(s.Queue.TrackIDs))
		for _, id := range s.Queue.TrackIDs {
			pending[id] = music.Track{}
		}
		for _, track := range s.Library.Tracks {
			if _, ok := pending[track.ID]; ok {
				pending[track.ID] = track
			}
		}
		// Simulate the end of the FIFO on this value copy. Neither opening
		// Queue nor paging through it should advance the live playback pass.
		anchor := s.automaticTrackID()
		s.Queue.played = slices.Clone(s.Queue.played)
		for _, id := range s.Queue.TrackIDs {
			track := pending[id]
			if track.ID == "" {
				continue
			}
			entries = append(entries, QueueEntry{Track: track, Manual: true})
			s.Queue.played = append(s.Queue.played, id)
			s.Queue.playing, s.Queue.anchor = true, anchor
			s.Player.Track, s.Player.HasTrack = track, true
		}
		s.Queue.TrackIDs = nil
	}
	// Resolve the collection once for the lookahead. Repeatedly sorting
	// the same album or filtering Favorites for every row stalls scrolling.
	s.Library.Tracks = playbackTracks(s)
	s.PlaybackSource = PlaybackLibrary
	limit := min(previewLimit, len(s.Library.Tracks))
	if s.Settings.Repeat == RepeatOne {
		limit = min(limit, 1)
	}
	for _, track := range s.UpcomingTracks(limit) {
		entries = append(entries, QueueEntry{Track: track})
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

func (s AppState) automaticTrackID() music.TrackID {
	if s.Queue.playing {
		return s.Queue.anchor
	}
	return currentTrackID(s)
}

func enqueueTrack(state AppState, id music.TrackID) AppState {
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
