package desktop

import (
	"context"
	"fmt"
	"image"
	"reflect"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/library"
	"github.com/OpeniPod/OpeniPod/internal/music"
	"github.com/OpeniPod/OpeniPod/internal/player"
	"github.com/OpeniPod/OpeniPod/internal/storage"
	"github.com/OpeniPod/OpeniPod/internal/theme"
	"github.com/OpeniPod/OpeniPod/internal/ui"
	"golang.org/x/mobile/event/key"
	"golang.org/x/mobile/event/lifecycle"
	"golang.org/x/mobile/event/mouse"
	"golang.org/x/mobile/event/size"
)

func clickControl(t *testing.T, state app.AppState, want app.Event, size image.Point) mouse.Event {
	t.Helper()
	canvas := responsiveCanvas(size)
	for _, control := range ui.ControlsForSize(state, canvas) {
		if !reflect.DeepEqual(control.Event, want) {
			continue
		}
		center := control.Bounds.Min.Add(control.Bounds.Size().Div(2))
		viewport := fit(size)
		return mouse.Event{
			X:      float32(viewport.Min.X) + (float32(center.X)+0.5)*float32(viewport.Dx())/float32(canvas.X),
			Y:      float32(viewport.Min.Y) + (float32(center.Y)+0.5)*float32(viewport.Dy())/float32(canvas.Y),
			Button: mouse.ButtonLeft, Direction: mouse.DirPress,
		}
	}
	t.Fatalf("no control for %#v in screen %v", want, state.Screen)
	return mouse.Event{}
}

func TestPointerFollowsScaledAndResizedDisplay(t *testing.T) {
	for _, size := range []image.Point{
		image.Pt(240, 320), image.Pt(480, 640), image.Pt(720, 960), image.Pt(960, 1280),
		image.Pt(640, 320), image.Pt(240, 640), image.Pt(357, 481), image.Pt(120, 160),
	} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			window, native := newTestWindow(t)
			state := app.AppState{Screen: app.ScreenHome}
			if err := window.Render(state); err != nil {
				t.Fatal(err)
			}
			// Exercise the native event loop's resize and mouse paths together.
			native.Send(sizeEvent(size))
			want := app.ItemActivated{Screen: app.ScreenHome, Index: app.HomeAlbums}
			sendClick(native, clickControl(t, state, want, size))
			native.Send(lifecycle.Event{To: lifecycle.StageDead})
			events := make(chan app.Event, 2)
			if err := window.Run(context.Background(), events); err != nil {
				t.Fatal(err)
			}
			if got := receive(t, events); !reflect.DeepEqual(got, want) {
				t.Fatalf("click = %#v, want %#v", got, want)
			}
			if got := receive(t, events); got != (app.QuitRequested{}) {
				t.Fatalf("close = %#v", got)
			}
		})
	}
}

func sizeEvent(point image.Point) size.Event {
	return size.Event{WidthPx: point.X, HeightPx: point.Y}
}

func sendClick(native *testNative, press mouse.Event) {
	native.Send(press)
	press.Direction = mouse.DirRelease
	native.Send(press)
}

func TestPointerIgnoresBordersAndNonPresses(t *testing.T) {
	window, _ := newTestWindow(t)
	if got := window.pointerEvent(mouse.Event{X: 30, Y: 70, Button: mouse.ButtonLeft, Direction: mouse.DirPress}); got != nil {
		t.Fatalf("click before rendering = %#v", got)
	}
	state := app.AppState{Screen: app.ScreenHome}
	if err := window.Render(state); err != nil {
		t.Fatal(err)
	}
	valid := clickControl(t, state, app.ItemActivated{Screen: app.ScreenHome, Index: 0}, window.size)
	for _, event := range []mouse.Event{
		{X: valid.X, Y: valid.Y, Button: mouse.ButtonLeft, Direction: mouse.DirRelease},
		{X: valid.X, Y: valid.Y, Button: mouse.ButtonRight, Direction: mouse.DirPress},
		{X: valid.X, Y: valid.Y, Button: mouse.ButtonMiddle, Direction: mouse.DirPress},
		{X: valid.X, Y: valid.Y, Direction: mouse.DirNone},
		{X: -0.1, Y: valid.Y, Button: mouse.ButtonLeft, Direction: mouse.DirPress},
		{X: 240, Y: valid.Y, Button: mouse.ButtonLeft, Direction: mouse.DirPress},
		{X: valid.X, Y: 320, Button: mouse.ButtonLeft, Direction: mouse.DirPress},
		{X: 120, Y: 8, Button: mouse.ButtonLeft, Direction: mouse.DirPress},
	} {
		if got := window.pointerEvent(event); got != nil {
			t.Errorf("event %+v activated %#v", event, got)
		}
		if event.Direction == mouse.DirPress {
			event.Direction = mouse.DirRelease
			if got := window.pointerEvent(event); got != nil {
				t.Errorf("release %+v activated %#v", event, got)
			}
		}
	}
	for _, size := range []image.Point{image.Pt(640, 320), image.Pt(240, 640), image.Pt(0, 0), image.Pt(1, 1)} {
		if err := window.resize(size); err != nil {
			t.Fatal(err)
		}
		if got := window.pointerEvent(mouse.Event{X: 0, Y: 0, Button: mouse.ButtonLeft, Direction: mouse.DirPress}); got != nil {
			t.Errorf("border click at size %v activated %#v", size, got)
		}
	}
}

func TestPointerRegionsFollowLatestRenderedScreen(t *testing.T) {
	window, _ := newTestWindow(t)
	state := app.AppState{Screen: app.ScreenHome}
	if err := window.Render(state); err != nil {
		t.Fatal(err)
	}
	click := clickControl(t, state, app.ItemActivated{Screen: app.ScreenHome, Index: 0}, window.size)
	if err := window.Render(app.AppState{Screen: app.ScreenTracks}); err != nil {
		t.Fatal(err)
	}
	window.pointerEvent(click)
	click.Direction = mouse.DirRelease
	if got := window.pointerEvent(click); got != nil {
		t.Fatalf("empty library used stale Home hit region: %#v", got)
	}
}

func TestFavoriteHeartsAndRowsHaveSeparatePointerActions(t *testing.T) {
	window, _ := newTestWindow(t)
	track := music.Track{ID: "favorite-pointer", Title: "Pointer test", Artist: "Tester"}
	state := app.AppState{
		Screen:  app.ScreenTracks,
		Library: app.LibraryState{Tracks: []music.Track{track}},
	}
	click := func(state app.AppState, want app.Event) app.Event {
		t.Helper()
		if err := window.Render(state); err != nil {
			t.Fatal(err)
		}
		press := clickControl(t, state, want, window.size)
		if got := window.pointerEvent(press); got != nil {
			t.Fatalf("press of %T emitted %#v", want, got)
		}
		press.Direction = mouse.DirRelease
		return window.pointerEvent(press)
	}

	like := app.TrackLikeChanged{TrackID: track.ID, Liked: true}
	if got := click(state, like); !reflect.DeepEqual(got, like) {
		t.Fatalf("library heart click = %#v, want %#v", got, like)
	}

	state.Screen = app.ScreenFavorites
	state.Settings.LikedTrackIDs = []music.TrackID{track.ID}
	activate := app.ItemActivated{Screen: app.ScreenFavorites, Index: 0, TrackID: track.ID}
	if got := click(state, activate); !reflect.DeepEqual(got, activate) {
		t.Fatalf("favorite row click = %#v, want play activation %#v", got, activate)
	}
	remove := app.TrackLikeChanged{TrackID: track.ID, Liked: false}
	if got := click(state, remove); !reflect.DeepEqual(got, remove) {
		t.Fatalf("favorite heart click = %#v, want remove action %#v", got, remove)
	}

	state.Screen = app.ScreenNowPlaying
	state.TrackOptions = app.TrackOptionsMenu
	state.Player = app.PlayerState{Track: track, HasTrack: true}
	if got := click(state, remove); !reflect.DeepEqual(got, remove) {
		t.Fatalf("Now Playing menu click = %#v, want favorite action %#v", got, remove)
	}
}

type observingWindow struct {
	*Window
	states   chan<- app.AppState
	canceled <-chan struct{}
}

func (w observingWindow) Render(state app.AppState) error {
	if err := w.Window.Render(state); err != nil {
		return err
	}
	select {
	case w.states <- state:
	case <-w.canceled:
	}
	return nil
}

// Use the real window input, renderer, App loop, and fake backends: no display
// server or audio hardware is required for this acceptance flow.
func TestMouseControlsReachAppAndPlayer(t *testing.T) {
	window, native := newTestWindow(t)
	window.size = image.Pt(480, 640)
	// Skip frame capture so unread pixel snapshots cannot block rendering.
	window.frameReady = func() {}
	tracks := make([]music.Track, 10)
	for i := range tracks {
		tracks[i] = music.Track{ID: music.TrackID(fmt.Sprintf("track-%d", i)), Title: fmt.Sprintf("Track %d", i), Duration: 100 * time.Second}
	}
	fakePlayer := player.NewFake()
	settings := storage.NewMemory(50)
	states := make(chan app.AppState, 64)
	ctx, cancel := context.WithCancel(context.Background())
	renderer := observingWindow{Window: window, states: states, canceled: ctx.Done()}
	application := app.New(fakePlayer, &library.Fake{Tracks: tracks}, settings, window, renderer, app.WithThemeLoader(func() ([]theme.Entry, error) { return nil, nil }))
	done := make(chan error, 1)
	go func() { done <- application.Run(ctx) }()
	finished := false
	t.Cleanup(func() {
		cancel()
		if !finished {
			if err := receive(t, done); err != nil {
				t.Errorf("application: %v", err)
			}
		}
	})
	var state app.AppState
	waitFor := func(description string, accept func(app.AppState) bool) {
		t.Helper()
		timer := time.NewTimer(10 * time.Second)
		defer timer.Stop()
		for {
			select {
			case state = <-states:
				if accept(state) {
					return
				}
			case err := <-done:
				finished = true
				t.Fatalf("application exited while waiting for %s: %v", description, err)
			case <-timer.C:
				t.Fatalf("timed out waiting for %s", description)
			}
		}
	}
	click := func(event app.Event) {
		t.Helper()
		sendClick(native, clickControl(t, state, event, window.size))
	}
	waitFor("loaded library", func(s app.AppState) bool { return len(s.Library.Tracks) == len(tracks) })
	click(app.ItemActivated{Screen: app.ScreenHome, Index: 0})
	waitFor("track list", func(s app.AppState) bool { return s.Screen == app.ScreenTracks })
	click(app.ItemActivated{Screen: app.ScreenTracks, Index: 5, TrackID: tracks[5].ID})
	waitFor("play clicked track", func(s app.AppState) bool {
		return s.Screen == app.ScreenNowPlaying && s.Player.Status == app.StatusPlaying && s.Player.Track.ID == tracks[5].ID
	})
	seekEdge := func(end bool) {
		t.Helper()
		canvas := responsiveCanvas(window.size)
		for _, c := range ui.ControlsForSize(state, canvas) {
			if c.Event != (app.SeekTo{TrackID: state.Player.Track.ID}) {
				continue
			}
			x := c.Bounds.Min.X
			if end {
				x = c.Bounds.Max.X - 1
			}
			pt := image.Pt(x, c.Bounds.Min.Y+c.Bounds.Dy()/2)
			sendClick(native, mouse.Event{X: (float32(pt.X) + 0.5) * float32(window.size.X) / float32(canvas.X), Y: (float32(pt.Y) + 0.5) * float32(window.size.Y) / float32(canvas.Y), Button: mouse.ButtonLeft, Direction: mouse.DirPress})
			return
		}
		t.Fatal("missing progress control")
	}
	seekEdge(true)
	waitFor("seek to end while playing", func(s app.AppState) bool {
		return s.Player.Status == app.StatusPlaying && s.Player.Position == 100*time.Second
	})
	seekEdge(false)
	waitFor("seek to start while playing", func(s app.AppState) bool { return s.Player.Status == app.StatusPlaying && s.Player.Position == 0 })
	native.Send(key.Event{Code: key.CodeRightArrow, Direction: key.DirPress})
	waitFor("keyboard seek forward", func(s app.AppState) bool {
		return s.Player.Status == app.StatusPlaying && s.Player.Position == app.SeekStep
	})
	click(app.PlayPausePressed{})
	waitFor("pause", func(s app.AppState) bool { return s.Player.Status == app.StatusPaused })
	seekEdge(true)
	waitFor("seek to end while paused", func(s app.AppState) bool {
		return s.Player.Status == app.StatusPaused && s.Player.Position == 100*time.Second
	})
	native.Send(key.Event{Code: key.CodeLeftArrow, Direction: key.DirPress})
	waitFor("keyboard seek backward", func(s app.AppState) bool {
		return s.Player.Status == app.StatusPaused && s.Player.Position == 95*time.Second
	})
	seekEdge(false)
	waitFor("seek to start while paused", func(s app.AppState) bool { return s.Player.Status == app.StatusPaused && s.Player.Position == 0 })
	click(app.PlayPausePressed{})
	waitFor("resume", func(s app.AppState) bool { return s.Player.Status == app.StatusPlaying })
	click(app.NextPressed{})
	waitFor("next", func(s app.AppState) bool {
		return s.Player.Track.ID == tracks[6].ID && s.Player.Status == app.StatusPlaying
	})
	click(app.PreviousPressed{})
	waitFor("previous", func(s app.AppState) bool {
		return s.Player.Track.ID == tracks[5].ID && s.Player.Status == app.StatusPlaying
	})
	click(app.BackPressed{})
	waitFor("return to tracks", func(s app.AppState) bool { return s.Screen == app.ScreenTracks })
	click(app.BackPressed{})
	waitFor("return to menu", func(s app.AppState) bool { return s.Screen == app.ScreenHome })
	click(app.NextPressed{})
	waitFor("Home next", func(s app.AppState) bool {
		return s.Screen == app.ScreenHome && s.Player.Status == app.StatusPlaying && s.Player.Track.ID == tracks[6].ID
	})
	click(app.PreviousPressed{})
	waitFor("Home previous", func(s app.AppState) bool {
		return s.Screen == app.ScreenHome && s.Player.Status == app.StatusPlaying && s.Player.Track.ID == tracks[5].ID
	})
	click(app.PlayPausePressed{})
	waitFor("Home pause", func(s app.AppState) bool { return s.Screen == app.ScreenHome && s.Player.Status == app.StatusPaused })
	seekEdge(true)
	waitFor("Home seek to end", func(s app.AppState) bool { return s.Screen == app.ScreenHome && s.Player.Position == 100*time.Second })
	seekEdge(false)
	waitFor("Home seek to start", func(s app.AppState) bool { return s.Screen == app.ScreenHome && s.Player.Position == 0 })
	click(app.PlayPausePressed{})
	waitFor("Home resume", func(s app.AppState) bool { return s.Screen == app.ScreenHome && s.Player.Status == app.StatusPlaying })
	// Keyboard navigation, selection, pause, volume and Back still work after
	// the mouse has driven the complete playback flow.
	for range app.HomeFavorites {
		native.Send(key.Event{Code: key.CodeDownArrow, Direction: key.DirPress})
	}
	native.Send(key.Event{Code: key.CodeReturnEnter, Direction: key.DirPress})
	waitFor("keyboard Favorites", func(s app.AppState) bool { return s.Screen == app.ScreenFavorites })
	native.Send(key.Event{Code: key.CodeEscape, Direction: key.DirPress})
	waitFor("Back from Favorites", func(s app.AppState) bool { return s.Screen == app.ScreenHome })
	for range app.HomeFavorites {
		native.Send(key.Event{Code: key.CodeUpArrow, Direction: key.DirPress})
	}
	waitFor("Home top row", func(s app.AppState) bool { return s.Navigation.HomeIndex == app.HomeLibrary })
	click(app.HomeHeroActivated{TrackID: state.Player.Track.ID})
	waitFor("open current track", func(s app.AppState) bool { return s.Screen == app.ScreenNowPlaying })
	native.Send(key.Event{Code: key.CodeSpacebar, Direction: key.DirPress})
	waitFor("keyboard pause", func(s app.AppState) bool { return s.Player.Status == app.StatusPaused })
	native.Send(key.Event{Code: key.CodeEqualSign, Direction: key.DirPress})
	waitFor("keyboard volume", func(s app.AppState) bool { return s.Settings.Volume == 60 })
	native.Send(key.Event{Code: key.CodeEscape, Direction: key.DirPress})
	waitFor("keyboard Back to Home", func(s app.AppState) bool { return s.Screen == app.ScreenHome })
	click(app.ItemActivated{Screen: app.ScreenHome, Index: app.HomeLibrary})
	waitFor("Library from menu", func(s app.AppState) bool { return s.Screen == app.ScreenTracks })
	click(app.OpenNowPlaying{})
	waitFor("Now Playing modes", func(s app.AppState) bool { return s.Screen == app.ScreenNowPlaying })
	click(app.RepeatPressed{})
	waitFor("Repeat All", func(s app.AppState) bool { return s.Settings.Repeat == app.RepeatAll })
	click(app.RepeatPressed{})
	waitFor("Repeat One", func(s app.AppState) bool { return s.Settings.Repeat == app.RepeatOne })
	click(app.ShufflePressed{})
	waitFor("Shuffle On", func(s app.AppState) bool { return s.Settings.Shuffle })
	click(app.BackPressed{})
	waitFor("return to tracks after mode changes", func(s app.AppState) bool { return s.Screen == app.ScreenTracks })
	click(app.BackPressed{})
	waitFor("return to menu after mode changes", func(s app.AppState) bool { return s.Screen == app.ScreenHome })
	for range app.HomeSettings {
		native.Send(key.Event{Code: key.CodeDownArrow, Direction: key.DirPress})
	}
	waitFor("Home Settings row", func(s app.AppState) bool { return s.Navigation.HomeIndex == app.HomeSettings })
	click(app.ItemActivated{Screen: app.ScreenHome, Index: app.HomeSettings})
	waitFor("Settings", func(s app.AppState) bool { return s.Screen == app.ScreenSettings })
	click(app.NextPressed{})
	waitFor("next track stays in Settings", func(s app.AppState) bool {
		return s.Screen == app.ScreenSettings && s.Player.Status == app.StatusPlaying && s.Player.Track.ID != tracks[5].ID
	})
	click(app.PreviousPressed{})
	waitFor("previous track stays in Settings", func(s app.AppState) bool {
		return s.Screen == app.ScreenSettings && s.Player.Status == app.StatusPlaying && s.Player.Track.ID == tracks[5].ID
	})
	click(app.PlayPausePressed{})
	waitFor("pause in Settings", func(s app.AppState) bool { return s.Player.Status == app.StatusPaused })
	click(app.OpenNowPlaying{})
	waitFor("open Now Playing from Settings", func(s app.AppState) bool { return s.Screen == app.ScreenNowPlaying })
	click(app.TrackOptionsChanged{Page: app.TrackOptionsMenu})
	waitFor("open track options", func(s app.AppState) bool { return s.TrackOptions == app.TrackOptionsMenu })
	click(app.SleepEditorOpened{})
	waitFor("open sleep editor", func(s app.AppState) bool { return s.SleepEditor.Open })
	press := clickControl(t, state, app.SleepEditorAdjusted{Part: 2}, window.size)
	native.Send(press)
	drag := press
	drag.X += 95
	drag.Direction, drag.Button = mouse.DirNone, mouse.ButtonNone
	native.Send(drag)
	drag.Direction, drag.Button = mouse.DirRelease, mouse.ButtonLeft
	native.Send(drag)
	waitFor("drag seconds slider", func(s app.AppState) bool { return s.SleepEditor.Parts[2] > 35 })
	wantDuration := 15*time.Minute + time.Duration(state.SleepEditor.Parts[2])*time.Second
	// The remaining drag samples land at the same position.
	click(app.SleepEditorApplied{})
	waitFor("apply a custom timer", func(s app.AppState) bool {
		return !s.SleepEditor.Open && s.SleepTimer.Duration == wantDuration
	})
	click(app.SleepEditorOpened{})
	waitFor("reopen sleep editor", func(s app.AppState) bool { return s.SleepEditor.Open })
	click(app.SleepEditorCleared{})
	waitFor("cancel sleep timer", func(s app.AppState) bool { return !s.SleepEditor.Open && s.SleepTimer.Duration == 0 })
	click(app.TrackOptionsChanged{Page: app.TrackOptionsEqualizer})
	waitFor("open equalizer", func(s app.AppState) bool { return s.TrackOptions == app.TrackOptionsEqualizer })
	click(app.EqualizerSelected{Preset: app.EqualizerVocal})
	waitFor("select vocal preset", func(s app.AppState) bool {
		return s.TrackOptions == app.TrackOptionsMenu && s.Settings.Equalizer == app.EqualizerVocal
	})
	native.Send(key.Event{Code: key.CodeEscape, Direction: key.DirPress})
	waitFor("close track menu", func(s app.AppState) bool { return s.TrackOptions == app.TrackOptionsClosed })
	click(app.BackPressed{})
	waitFor("back to Settings", func(s app.AppState) bool { return s.Screen == app.ScreenSettings })

	click(app.ItemActivated{Screen: app.ScreenSettings, Index: app.SettingsThemes})
	if state.Player.Status != app.StatusPaused || state.Player.Track.ID != tracks[5].ID {
		t.Fatalf("settings interrupted paused playback: %+v", state.Player)
	}
	native.Send(lifecycle.Event{To: lifecycle.StageDead})
	err := receive(t, done)
	finished = true
	if err != nil {
		t.Fatal(err)
	}
	if fakePlayer.Track.ID != tracks[5].ID || fakePlayer.Playing || fakePlayer.Volume != 60 {
		t.Fatalf("player did not receive controls: track=%s playing=%t volume=%d", fakePlayer.Track.ID, fakePlayer.Playing, fakePlayer.Volume)
	}
	saved, err := settings.LoadSettings(context.Background())
	if err != nil || saved.Volume != 60 || saved.Repeat != app.RepeatOne || !saved.Shuffle || saved.Equalizer != app.EqualizerVocal {
		t.Fatalf("saved settings = %+v, error = %v", saved, err)
	}
}

func TestTrackClickIsCancelledWhenRefreshReplacesRow(t *testing.T) {
	window, _ := newTestWindow(t)
	state := app.AppState{Screen: app.ScreenTracks, Library: app.LibraryState{
		Tracks: []music.Track{{ID: "old", Title: "Old"}},
	}}
	if err := window.Render(state); err != nil {
		t.Fatal(err)
	}
	press := clickControl(t, state, app.ItemActivated{Screen: app.ScreenTracks, Index: 0, TrackID: "old"}, window.size)
	window.pointerEvent(press)
	state.Library.Tracks = []music.Track{{ID: "new", Title: "New"}}
	if err := window.Render(state); err != nil {
		t.Fatal(err)
	}
	press.Direction = mouse.DirRelease
	if got := window.pointerEvent(press); got != nil {
		t.Fatalf("release activated a different track after refresh: %#v", got)
	}
}
