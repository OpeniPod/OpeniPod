package app

func scrollHomeViewport(state AppState, offset, visibleRows int) AppState {
	if state.Screen != ScreenHome || visibleRows <= 0 {
		return state
	}
	maxOffset := max(0, HomeSectionCount-visibleRows)
	offset = clamp(offset, 0, maxOffset)
	state.Navigation.HomeScrollOffset = offset
	if state.Navigation.HomeIndex < HomeSectionCount {
		state.Navigation.HomeIndex = clamp(state.Navigation.HomeIndex, offset, max(offset, min(HomeSectionCount, offset+visibleRows)-1))
	}
	return state
}
