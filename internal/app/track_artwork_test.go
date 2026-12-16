package app

import (
	"context"
	"fmt"
	"image"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/music"
)

type trackArtworkRenderer func(AppState)

func (render trackArtworkRenderer) Render(state AppState) error {
	render(state)
	return nil
}

func newTrackArtworkTestApp(t *testing.T, render trackArtworkRenderer, load func(context.Context, music.Track) image.Image) (*App, context.Context) {
	t.Helper()
	a := New(nil, nil, nil, nil, render, WithArtworkLoader(load))
	a.state.Screen = ScreenTracks
	a.state.Library.Tracks = make([]music.Track, 53)
	for i := range a.state.Library.Tracks {
		a.state.Library.Tracks[i] = music.Track{ID: music.TrackID(fmt.Sprint(i))}
	}
	a.workerResults = make(chan Event, 1)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancel()
		a.backgroundWorkers.Wait()
	})
	return a, ctx
}

func receiveTrackArtworkTestValue[T any](t *testing.T, values <-chan T) T {
	t.Helper()
	select {
	case value := <-values:
		return value
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for artwork worker")
		var zero T
		return zero
	}
}

func TestTrackArtworkLoadsAndRetainsScrolledViewport(t *testing.T) {
	for _, offset := range []int{0, 20} {
		t.Run(fmt.Sprint(offset), func(t *testing.T) {
			cover := image.NewRGBA(image.Rect(0, 0, 2, 2))
			a, ctx := newTrackArtworkTestApp(t, func(AppState) {}, func(context.Context, music.Track) image.Image {
				return cover
			})
			a.state.Navigation.TrackIndex = offset
			a.state.Navigation.TrackScrollOffset = offset
			a.requestTrackArtwork(ctx)
			for i := offset; i < offset+14; i++ {
				event := receiveTrackArtworkTestValue(t, a.workerResults)
				if result, ok := event.(TrackArtworkLoaded); !ok || result.TrackID != a.state.Library.Tracks[i].ID {
					t.Fatalf("result = %#v, want thumbnail for track %d", event, i)
				}
				if err := a.apply(ctx, event); err != nil {
					t.Fatal(err)
				}
			}
			if a.trackArtworkPending != "" || len(a.state.Library.Artwork) != 14 {
				t.Fatalf("pending track = %q, cached thumbnails = %d", a.trackArtworkPending, len(a.state.Library.Artwork))
			}
			for i := offset; i < offset+14; i++ {
				if a.state.Library.Artwork[a.state.Library.Tracks[i].ID] != cover {
					t.Fatalf("discarded decoded thumbnail for track %d", i)
				}
			}
		})
	}
}

func TestTrackArtworkFollowsLatestViewportWithoutRedundantFrames(t *testing.T) {
	started := make(chan music.TrackID, 1)
	complete := make(chan image.Image, 1)
	var frames []AppState
	a, ctx := newTrackArtworkTestApp(t, func(s AppState) { frames = append(frames, s) }, func(ctx context.Context, track music.Track) image.Image {
		select {
		case started <- track.ID:
		case <-ctx.Done():
			return nil
		}
		select {
		case cover := <-complete:
			return cover
		case <-ctx.Done():
			return nil
		}
	})
	a.requestTrackArtwork(ctx)
	if got := receiveTrackArtworkTestValue(t, started); got != "0" {
		t.Fatalf("first decode = %s, want track 0", got)
	}
	if err := a.apply(ctx, TrackListScrolledTo{Offset: 30, VisibleRows: 12, TrackCount: 53}); err != nil {
		t.Fatal(err)
	}
	if len(frames) != 1 || frames[0].Navigation.TrackScrollOffset != 30 {
		t.Fatal("viewport did not render while artwork was still decoding")
	}
	cover := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for _, step := range []struct {
		result image.Image
		next   music.TrackID
	}{{cover, "30"}, {nil, "31"}} {
		complete <- step.result
		if err := a.apply(ctx, receiveTrackArtworkTestValue(t, a.workerResults)); err != nil {
			t.Fatal(err)
		}
		if len(frames) != 1 {
			t.Fatal("missing or stale artwork redrew the viewport")
		}
		if got := receiveTrackArtworkTestValue(t, started); got != step.next {
			t.Fatalf("next decode = %s, want %s", got, step.next)
		}
	}
	complete <- cover
	if err := a.apply(ctx, receiveTrackArtworkTestValue(t, a.workerResults)); err != nil {
		t.Fatal(err)
	}
	if len(frames) != 2 || frames[1].Library.Artwork["31"] != cover {
		t.Fatal("visible thumbnail did not trigger a frame")
	}
}
