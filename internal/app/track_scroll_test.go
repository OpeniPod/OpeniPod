package app

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/music"
)

type listRedrawTestRenderer struct {
	frames   int
	deadline time.Time
	redrawn  chan struct{}
}

func (r *listRedrawTestRenderer) Render(state AppState) error {
	if state.Screen != ScreenTracks {
		return nil
	}
	r.frames++
	if r.frames == 1 {
		r.deadline = time.Now().Add(20 * time.Millisecond)
	} else if r.frames == 2 {
		r.deadline = time.Time{}
		close(r.redrawn)
	}
	return nil
}

func (r *listRedrawTestRenderer) NextFrameDeadline() time.Time { return r.deadline }

func TestTrackListRedrawWakesWithoutInput(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	renderer := &listRedrawTestRenderer{redrawn: make(chan struct{})}
	input := sleepLoopInput(func(ctx context.Context, events chan<- Event) error {
		if err := sleepLoopSend(ctx, events, ItemActivated{Screen: ScreenHome, Index: 0}); err != nil {
			return err
		}
		select {
		case <-renderer.redrawn:
			return sleepLoopSend(ctx, events, QuitRequested{})
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	a := New(newSleepLoopPlayer(), sleepLoopLibrary{}, &sleepLoopStorage{}, input, renderer)
	if err := a.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if renderer.frames != 2 || ctx.Err() != nil {
		t.Fatalf("got %d list frames, want a single scheduled redraw", renderer.frames)
	}
}

func TestWheelAtTrackListEdgesSkipsRedundantFrames(t *testing.T) {
	var offsets []int
	a := New(nil, nil, nil, nil, trackArtworkRenderer(func(state AppState) {
		offsets = append(offsets, state.Navigation.TrackScrollOffset)
	}))
	a.state.Screen = ScreenTracks
	a.state.Library.Tracks = make([]music.Track, 11)
	scroll := func(delta int) {
		t.Helper()
		if err := a.apply(context.Background(), TrackListScrolled{Delta: delta, VisibleRows: 6}); err != nil {
			t.Fatal(err)
		}
	}
	for range 100 {
		scroll(-1)
	}
	scroll(1)
	scroll(20)
	for range 100 {
		scroll(1)
	}
	scroll(-1)
	if want := []int{1, 5, 4}; !slices.Equal(offsets, want) {
		t.Fatalf("rendered %d frames, first offsets %v, want %v", len(offsets), offsets[:min(len(offsets), 10)], want)
	}
}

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
