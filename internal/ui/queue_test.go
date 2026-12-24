package ui

import (
	"fmt"
	"image"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/music"
	"github.com/OpeniPod/OpeniPod/internal/theme"
)

func queueTestTracks(count int) []music.Track {
	tracks := make([]music.Track, count)
	for i := range tracks {
		tracks[i] = music.Track{
			ID:       music.TrackID(fmt.Sprint(i)),
			Title:    fmt.Sprintf("Track %d", i),
			Artist:   "Queue artist",
			Duration: 3 * time.Minute,
		}
	}
	return tracks
}

func TestQueueShortAndTallLayoutPagesLongQueue(t *testing.T) {
	display := newTestDisplay(t)
	tracks := queueTestTracks(24)
	ids := make([]music.TrackID, len(tracks))
	for i, track := range tracks {
		ids[i] = track.ID
	}
	state := app.AppState{
		Screen:   app.ScreenQueue,
		Library:  app.LibraryState{Tracks: tracks},
		Queue:    app.QueueState{TrackIDs: ids},
		Settings: app.DefaultSettings(),
	}
	if got := state.QueueEntries(); len(got) != len(ids) || !got[0].Manual {
		t.Fatalf("queue preview = %d entries, first manual = %v", len(got), len(got) > 0 && got[0].Manual)
	}

	var shortRows int
	for _, size := range []image.Point{image.Pt(ScreenWidth, ScreenHeight), image.Pt(ScreenWidth, 480)} {
		t.Run(size.String(), func(t *testing.T) {
			layout := layoutForSize(state, size.Y)
			img := display.RenderSize(state, size)
			if countPixels(img, parseThemeColor(theme.Default().Colors.Background)) == img.Bounds().Dx()*img.Bounds().Dy() {
				t.Fatal("Queue rendered a blank screen")
			}
			if len(layout.queueRows) == 0 || len(layout.queueRows) >= len(ids) {
				t.Fatalf("visible queue rows = %d, want a nonempty page of %d", len(layout.queueRows), len(ids))
			}
			if size.Y == ScreenHeight {
				shortRows = len(layout.queueRows)
			} else if len(layout.queueRows) <= shortRows {
				t.Fatalf("tall screen shows %d rows, short screen shows %d", len(layout.queueRows), shortRows)
			}
			controls := ControlsForSize(state, size)
			if area, rows := PageSwipe(state, size); area.Empty() || rows != layout.queuePageRows {
				t.Fatalf("queue page swipe = %v, %d rows; want a viewport with %d rows", area, rows, layout.queuePageRows)
			}
			for i, control := range controls {
				if control.Bounds.Empty() || !control.Bounds.In(image.Rectangle{Max: size}) {
					t.Errorf("control %T is empty or outside %v: %v", control.Event, size, control.Bounds)
				}
				if _, row := control.Event.(app.ItemActivated); row {
					t.Errorf("Queue row is tappable and may skip playback: %+v", control)
				}
				for j := 0; j < i; j++ {
					if !control.Bounds.Intersect(controls[j].Bounds).Empty() {
						t.Errorf("overlapping controls %T %v and %T %v", control.Event, control.Bounds,
							controls[j].Event, controls[j].Bounds)
					}
				}
			}
		})
	}
}

func TestQueueEmptyShowsGuidanceAndBack(t *testing.T) {
	display := newTestDisplay(t)
	track := queueTestTracks(1)[0]
	state := app.AppState{
		Screen: app.ScreenQueue,
		Player: app.PlayerState{Track: track, HasTrack: true, Status: app.StatusPaused},
	}
	img := display.Render(state)
	if countPixels(img, parseThemeColor(theme.Default().Colors.Background)) == ScreenWidth*ScreenHeight {
		t.Fatal("empty Queue rendered a blank screen")
	}
	controls := Controls(state)
	if !hasControlEvent(controls, app.BackPressed{}) || !hasControlEvent(controls, app.OpenNowPlaying{}) {
		t.Fatal("empty Queue is missing Back or mini-player navigation")
	}
	for _, control := range controls {
		if _, ok := control.Event.(app.ItemActivated); ok {
			t.Fatalf("empty Queue exposes row activation: %+v", control)
		}
	}
}

func TestLibraryQueueButtonIsSeparateFromFavoriteAndActivation(t *testing.T) {
	track := queueTestTracks(1)[0]
	state := app.AppState{
		Screen:  app.ScreenTracks,
		Library: app.LibraryState{Tracks: []music.Track{track}},
	}
	layout := layoutFor(state)
	controls := Controls(state)
	var row, heart, queue *Control
	for i := range controls {
		switch event := controls[i].Event.(type) {
		case app.ItemActivated:
			if event.Screen == app.ScreenTracks {
				row = &controls[i]
			}
		case app.TrackLikeChanged:
			heart = &controls[i]
		case app.TrackQueued:
			queue = &controls[i]
		}
	}
	if row == nil || heart == nil || queue == nil {
		t.Fatalf("track actions missing: row=%v heart=%v queue=%v", row, heart, queue)
	}
	if heart.Bounds != trackFavoriteBounds(layout.trackRows[0].Bounds) ||
		queue.Bounds != trackQueueBounds(layout.trackRows[0].Bounds) {
		t.Fatalf("action bounds heart=%v queue=%v", heart.Bounds, queue.Bounds)
	}
	for _, action := range []*Control{heart, queue} {
		if !row.Bounds.Intersect(action.Bounds).Empty() {
			t.Fatalf("track activation overlaps an action: row=%v action=%v", row.Bounds, action.Bounds)
		}
	}
	if !heart.Bounds.Intersect(queue.Bounds).Empty() {
		t.Fatalf("favorite and queue actions overlap: %v and %v", heart.Bounds, queue.Bounds)
	}
	if queue.Event != (app.Event)(app.TrackQueued{TrackID: track.ID}) {
		t.Fatalf("queue action = %#v", queue.Event)
	}

	display := newTestDisplay(t)
	unqueued := display.Render(state)
	state.Queue.TrackIDs = []music.TrackID{track.ID}
	queued := display.Render(state)
	if imagesEqualInRect(unqueued, queued, queue.Bounds) {
		t.Fatal("queued library row does not show its pending count")
	}
}

func TestQueueScreenRowsDistinguishManualAndAutomatic(t *testing.T) {
	display := newTestDisplay(t)
	tracks := queueTestTracks(3)
	state := app.AppState{
		Screen:  app.ScreenQueue,
		Library: app.LibraryState{Tracks: tracks},
		Queue:   app.QueueState{TrackIDs: []music.TrackID{tracks[0].ID}},
	}
	entries := state.QueueEntries()
	if len(entries) < 2 || !entries[0].Manual || entries[1].Manual {
		t.Fatalf("queue entry kinds = %+v, want manual then automatic preview", entries)
	}
	layout := layoutFor(state)
	withManualLabel := display.Render(state)
	state.Queue.TrackIDs = nil
	withoutManualLabel := display.Render(state)
	subtitle := image.Rect(layout.queueRows[0].Bounds.Min.X+10, layout.queueRows[0].Bounds.Min.Y+17,
		layout.queueRows[0].Bounds.Max.X-10, layout.queueRows[0].Bounds.Max.Y)
	if imagesEqualInRect(withManualLabel, withoutManualLabel, subtitle) {
		t.Fatal("queue row does not distinguish manual requests from automatic previews")
	}
}

func TestQueueCanPageUpWhenPlaybackShrinksASelectedQueue(t *testing.T) {
	tracks := queueTestTracks(24)
	state := app.AppState{
		Screen:     app.ScreenQueue,
		Library:    app.LibraryState{Tracks: tracks},
		Queue:      app.QueueState{TrackIDs: []music.TrackID{tracks[0].ID, tracks[1].ID, tracks[2].ID}},
		Navigation: app.NavigationState{QueueIndex: 23},
	}
	layout := layoutFor(state)
	if got, want := len(layout.queueEntries), 13; got != want {
		t.Fatalf("shrunk queue preview has %d entries, want %d", got, want)
	}
	if len(layout.queueRows) == 0 {
		t.Fatalf("stale selection hid the visible queue page: %+v", layout)
	}
	if area, rows := PageSwipe(state, image.Pt(ScreenWidth, ScreenHeight)); area.Empty() || rows != layout.queuePageRows {
		t.Fatalf("shrunk queue page swipe = %v, %d rows; want a viewport with %d rows", area, rows, layout.queuePageRows)
	}
}

func TestHomeQueueRowShowsPendingCountAndOpensQueue(t *testing.T) {
	display := newTestDisplay(t)
	tracks := queueTestTracks(2)
	state := app.AppState{Screen: app.ScreenHome, Library: app.LibraryState{Tracks: tracks}}
	size := image.Pt(ScreenWidth, 480)
	layout := layoutForSize(state, size.Y)
	var queueRow image.Rectangle
	for _, row := range layout.homeRows {
		if row.Index == app.HomeQueue {
			queueRow = row.Bounds
		}
	}
	if queueRow.Empty() {
		t.Fatal("Queue is missing from Home navigation")
	}
	controls := ControlsForSize(state, size)
	if !hasControlEvent(controls, app.ItemActivated{Screen: app.ScreenHome, Index: app.HomeQueue}) {
		t.Fatal("Home Queue row has no navigation action")
	}
	empty := display.RenderSize(state, size)
	state.Queue.TrackIDs = []music.TrackID{tracks[0].ID}
	pending := display.RenderSize(state, size)
	if imagesEqualInRect(empty, pending, queueRow) {
		t.Fatal("Home Queue row does not show the pending count")
	}
}

func TestNowPlayingMenuHasAddToQueueAction(t *testing.T) {
	track := queueTestTracks(1)[0]
	state := app.AppState{
		Screen:       app.ScreenNowPlaying,
		TrackOptions: app.TrackOptionsMenu,
		Player:       app.PlayerState{Track: track, HasTrack: true},
	}
	if !hasControlEvent(Controls(state), app.TrackQueued{TrackID: track.ID}) {
		t.Fatal("Now Playing menu is missing Add to Queue")
	}
}
