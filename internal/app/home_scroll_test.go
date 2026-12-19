package app

import "testing"

func TestHomeViewportScrollClampsOffsetAndKeepsSelectionVisible(t *testing.T) {
	state := AppState{Screen: ScreenHome, Navigation: NavigationState{HomeIndex: HomeLibrary}}
	state, commands := Reduce(state, HomeListScrolledTo{Offset: 2, VisibleRows: 3, ItemCount: HomeSectionCount})
	if len(commands) != 0 || state.Navigation.HomeScrollOffset != 2 || state.Navigation.HomeIndex != HomeAlbums {
		t.Fatalf("scroll to lower Home rows = %+v, commands=%v", state.Navigation, commands)
	}
	state, _ = Reduce(state, HomeListScrolledTo{Offset: 99, VisibleRows: 3, ItemCount: HomeSectionCount})
	if state.Navigation.HomeScrollOffset != HomeSectionCount-3 || state.Navigation.HomeIndex != HomeSectionCount-3 {
		t.Fatalf("out-of-range Home scroll = %+v", state.Navigation)
	}
	unchanged, commands := Reduce(state, HomeListScrolledTo{Offset: 0, VisibleRows: 3, ItemCount: HomeSectionCount - 1})
	if len(commands) != 0 || unchanged.Navigation != state.Navigation {
		t.Fatalf("stale Home scroll changed state: %+v", unchanged.Navigation)
	}
	state.Screen = ScreenNowPlaying
	unchanged, _ = Reduce(state, HomeListScrolledTo{Offset: 0, VisibleRows: 3, ItemCount: HomeSectionCount})
	if unchanged.Navigation != state.Navigation {
		t.Fatalf("Home scroll changed another screen: %+v", unchanged.Navigation)
	}
}
