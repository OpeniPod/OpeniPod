package app

import (
	"testing"

	"github.com/OpeniPod/OpeniPod/internal/music"
)

func TestTrackViewportScrollClampsAndIgnoresStaleInput(t *testing.T) {
	s := AppState{Screen: ScreenTracks, Library: LibraryState{Tracks: make([]music.Track, 53)}}
	for _, tc := range []struct {
		event            Event
		offset, selected int
	}{
		{TrackListScrolled{Delta: 2, VisibleRows: 6}, 2, 2},
		{TrackListScrolledTo{Offset: 1000, VisibleRows: 6, TrackCount: 53}, 47, 47},
		{TrackListScrolledTo{Offset: 0, VisibleRows: 6, TrackCount: 53}, 0, 5},
		{TrackListScrolledTo{Offset: 20, VisibleRows: 6, TrackCount: 100}, 0, 5},
		{TrackListScrolled{Delta: 3}, 0, 5},
		{TrackListScrolled{Delta: -100, VisibleRows: 6}, 0, 5},
	} {
		var commands []command
		s, commands = Reduce(s, tc.event)
		if s.Navigation.TrackScrollOffset != tc.offset || s.Navigation.TrackIndex != tc.selected || len(commands) != 0 {
			t.Fatalf("%#v: navigation=%+v commands=%v", tc.event, s.Navigation, commands)
		}
	}
	s.Screen = ScreenHome
	before := s.Navigation
	for _, event := range []Event{TrackListScrolled{Delta: 4, VisibleRows: 6}, TrackListScrolledTo{Offset: 20, VisibleRows: 6, TrackCount: 53}} {
		next, commands := Reduce(s, event)
		if next.Navigation != before || len(commands) != 0 {
			t.Fatal("old scroll affected another screen")
		}
	}
}
