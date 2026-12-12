package app

import (
	"slices"

	"github.com/OpeniPod/OpeniPod/internal/music"
)

// PlaybackSource controls which collection supplies the upcoming tracks.
type PlaybackSource string

const (
	PlaybackLibrary PlaybackSource = ""
	PlaybackLikes   PlaybackSource = "likes"
)

// IsLiked reports membership, including tracks temporarily absent from the library.
func (s AppState) IsLiked(id music.TrackID) bool {
	return id != "" && slices.Contains(s.Settings.LikedTrackIDs, id)
}

// LikedTracks returns the available liked tracks in library order.
func (s AppState) LikedTracks() []music.Track {
	if len(s.Settings.LikedTrackIDs) == 0 {
		return nil
	}
	ids := make(map[music.TrackID]struct{}, len(s.Settings.LikedTrackIDs))
	for _, id := range s.Settings.LikedTrackIDs {
		ids[id] = struct{}{}
	}
	var tracks []music.Track
	for _, track := range s.Library.Tracks {
		if _, liked := ids[track.ID]; liked && track.ID != "" {
			tracks = append(tracks, track)
		}
	}
	return tracks
}

func (s AppState) playbackTracks() []music.Track {
	if s.PlaybackSource == PlaybackLikes {
		return s.LikedTracks()
	}
	return s.Library.Tracks
}

func (s AppState) canPlayCurrentTrack() bool {
	id := s.Player.Track.ID
	return trackIndex(s.Library.Tracks, id) >= 0 &&
		(s.PlaybackSource != PlaybackLikes || s.IsLiked(id))
}

func normalizeLikedTracks(ids []music.TrackID) []music.TrackID {
	ids = slices.DeleteFunc(slices.Clone(ids), func(id music.TrackID) bool { return id == "" })
	slices.Sort(ids)
	return slices.Compact(ids)
}

func changeTrackLike(state AppState, event TrackLikeChanged) (AppState, []command) {
	id := event.TrackID
	if id == "" || state.IsLiked(id) == event.Liked {
		return state, nil
	}
	if event.Liked && trackIndex(state.Library.Tracks, id) < 0 {
		return state, nil
	}
	ids := slices.Clone(state.Settings.LikedTrackIDs)
	if event.Liked {
		ids = append(ids, id)
		slices.Sort(ids)
	} else {
		ids = slices.DeleteFunc(ids, func(liked music.TrackID) bool { return liked == id })
	}
	state.Settings.LikedTrackIDs = ids
	if state.PlaybackSource == PlaybackLikes && state.Settings.Shuffle {
		order := slices.Clone(state.playbackOrder)
		if event.Liked {
			// A new like joins the remainder of the current shuffle pass.
			order = append(order, id)
		} else if index := slices.Index(order, id); index >= 0 {
			order = slices.Delete(order, index, index+1)
		}
		state.playbackOrder = order
	}
	return state, []command{saveSettings{}}
}

func playLikes(state AppState, id music.TrackID) (AppState, []command) {
	tracks := state.LikedTracks()
	index := 0
	if id != "" {
		index = trackIndex(tracks, id)
	}
	if len(tracks) == 0 || index < 0 {
		return state, nil
	}
	state.PlaybackSource = PlaybackLikes
	state.sleepExpired = false
	state = rebuildOrder(state, id, "")
	if state.Settings.Shuffle {
		index = trackIndex(tracks, state.playbackOrder[0])
	}
	return startTrack(state, tracks[index])
}
