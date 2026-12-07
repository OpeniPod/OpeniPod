package app

func scrollTrackViewport(state AppState, offset, visibleRows int) AppState {
	if state.Screen != ScreenTracks || visibleRows <= 0 {
		return state
	}
	count := len(state.Library.Tracks)
	offset = clamp(offset, 0, max(0, count-visibleRows))
	state.Navigation.TrackScrollOffset = offset
	state.Navigation.TrackIndex = clamp(state.Navigation.TrackIndex, offset, max(offset, min(count, offset+visibleRows)-1))
	return state
}
