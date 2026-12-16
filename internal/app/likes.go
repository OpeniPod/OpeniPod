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
	PlaybackAlbum   PlaybackSource = "album"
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

func (s AppState) canPlayCurrentTrack() bool {
	id := s.Player.Track.ID
	if id == "" {
		return false
	}
	if s.Queue.playing {
		return trackIndex(s.Library.Tracks, id) >= 0
	}
	switch s.PlaybackSource {
	case PlaybackLikes, PlaybackAlbum:
		return trackIndex(playbackTracks(s), id) >= 0
	default:
		return true
	}
}

func normalizeLikedTracks(ids []music.TrackID) []music.TrackID {
	ids = slices.DeleteFunc(slices.Clone(ids), func(id music.TrackID) bool { return id == "" })
	slices.Sort(ids)
	return slices.Compact(ids)
}

func changeTrackLike(state AppState, event TrackLikeChanged) (AppState, []command) {
	id := event.TrackID
	if id == "" {
		return state, nil
	}
	if event.Liked && trackIndex(state.Library.Tracks, id) < 0 &&
		(!state.Player.HasTrack || state.Player.Track.ID != id) {
		return state, nil
	}
	selectedFavorite := music.TrackID("")
	if state.Screen == ScreenFavorites {
		favorites := state.LikedTracks()
		if state.Navigation.FavoriteIndex >= 0 && state.Navigation.FavoriteIndex < len(favorites) {
			selectedFavorite = favorites[state.Navigation.FavoriteIndex].ID
		}
	}
	if state.TrackOptions != TrackOptionsClosed || state.SleepEditor.Open {
		state.TrackOptions = TrackOptionsClosed
		state.SleepEditor = SleepEditorState{}
	}
	if state.IsLiked(id) == event.Liked {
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
	if state.Screen == ScreenFavorites {
		favorites := state.LikedTracks()
		state.Navigation.FavoriteIndex = clamp(state.Navigation.FavoriteIndex, 0, max(0, len(favorites)-1))
		if selectedFavorite != "" {
			if index := trackIndex(favorites, selectedFavorite); index >= 0 {
				state.Navigation.FavoriteIndex = index
			}
		}
	}
	if state.PlaybackSource == PlaybackLikes && state.Settings.Shuffle {
		order := slices.Clone(state.playbackOrder)
		if event.Liked && trackIndex(state.Library.Tracks, id) >= 0 {
			if id == state.removedFavoriteID {
				// Re-adding the playing song restores its place in this pass.
				order = slices.Insert(order, min(state.removedFavoriteIndex, len(order)), id)
				state.removedFavoriteID = ""
			} else {
				order = append(order, id)
			}
		} else if index := slices.Index(order, id); index >= 0 {
			if id == state.automaticTrackID() {
				state.removedFavoriteID, state.removedFavoriteIndex = id, index
			} else if state.removedFavoriteID != "" && index < state.removedFavoriteIndex {
				state.removedFavoriteIndex--
			}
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
	state.Queue.resetPass()
	state.PlaybackSource = PlaybackLikes
	state.sleepExpired = false
	state = rebuildOrder(state, id, "")
	if state.Settings.Shuffle {
		index = trackIndex(tracks, state.playbackOrder[0])
	}
	return startTrack(state, tracks[index])
}
