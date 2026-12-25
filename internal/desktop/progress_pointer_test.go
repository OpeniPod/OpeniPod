package desktop

import (
	"image"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/music"
	"github.com/OpeniPod/OpeniPod/internal/ui"
	"golang.org/x/mobile/event/mouse"
)

func TestProgressPointerGestures(t *testing.T) {
	bounds := image.Rect(20, 100, 121, 120)
	control := ui.Control{Bounds: bounds, Event: app.SeekTo{TrackID: "current"}}
	for _, tc := range []struct {
		name       string
		start, end image.Point
		motion     *image.Point
		motionWant app.Event
		stale      bool
		want       app.Event
	}{
		{name: "start", start: image.Pt(20, 110), end: image.Pt(20, 110), want: app.SeekTo{TrackID: "current", Fraction: 0}},
		{name: "end", start: image.Pt(120, 110), end: image.Pt(120, 110), want: app.SeekTo{TrackID: "current", Fraction: 10000}},
		{name: "drag", start: image.Pt(25, 110), end: image.Pt(70, 110), motion: &image.Point{X: 45, Y: 110},
			motionWant: app.SeekTo{TrackID: "current", Fraction: 2500}, want: app.SeekTo{TrackID: "current", Fraction: 5000}},
		{name: "drag release at last preview", start: image.Pt(25, 110), end: image.Pt(45, 110), motion: &image.Point{X: 45, Y: 110},
			motionWant: app.SeekTo{TrackID: "current", Fraction: 2500}},
		{name: "reverse drag", start: image.Pt(100, 110), end: image.Pt(40, 110), motion: &image.Point{X: 80, Y: 110},
			motionWant: app.SeekTo{TrackID: "current", Fraction: 6000}, want: app.SeekTo{TrackID: "current", Fraction: 2000}},
		{name: "vertical swipe", start: image.Pt(50, 101), end: image.Pt(50, 118)},
		{name: "vertical detour", start: image.Pt(50, 110), end: image.Pt(90, 110), motion: &image.Point{X: 50, Y: 150}},
		{name: "release outside", start: image.Pt(50, 110), end: image.Pt(130, 110),
			want: app.SeekTo{TrackID: "current", Fraction: 10000}},
		{name: "track changed", start: image.Pt(50, 110), end: image.Pt(60, 110), stale: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := &Window{size: image.Pt(240, 320), logicalSize: image.Pt(240, 320), frame: image.NewRGBA(image.Rect(0, 0, 240, 320)), controls: []ui.Control{control}}
			send := func(pt image.Point, direction mouse.Direction) app.Event {
				return w.pointerEvent(mouse.Event{X: float32(pt.X), Y: float32(pt.Y), Button: mouse.ButtonLeft, Direction: direction})
			}
			if got := send(tc.start, mouse.DirPress); got != nil {
				t.Fatalf("press emitted %v", got)
			}
			if tc.motion != nil {
				if got := send(*tc.motion, mouse.DirNone); got != tc.motionWant {
					t.Fatalf("motion emitted %#v, want %#v", got, tc.motionWant)
				}
			}
			if tc.stale {
				w.controls[0].Event = app.SeekTo{TrackID: "replacement"}
			}
			if got := send(tc.end, mouse.DirRelease); got != tc.want {
				t.Fatalf("got %#v want %#v", got, tc.want)
			}
		})
	}
}

func TestHomeSeekPreviewsLatestPositionAndCommitsOnce(t *testing.T) {
	w, _ := newTestWindow(t)
	s := app.AppState{Screen: app.ScreenHome, Settings: app.DefaultSettings()}
	s.Player.Track = music.Track{ID: "preview", Duration: 100 * time.Second}
	s.Player.HasTrack, s.Player.Status = true, app.StatusPlaying
	if err := w.Render(s); err != nil {
		t.Fatal(err)
	}
	var bar image.Rectangle
	for _, c := range w.controls {
		if _, ok := c.Event.(app.SeekTo); ok {
			bar = c.Bounds
			break
		}
	}
	if bar.Empty() {
		t.Fatal("missing Home timeline")
	}
	start := image.Pt(bar.Min.X, bar.Min.Y+bar.Dy()/2)
	end := image.Pt(bar.Max.X-1, start.Y)
	if got := w.pointerEvent(logicalMouseEvent(start, mouse.DirPress)); got != nil {
		t.Fatalf("press emitted %v", got)
	}
	if got := w.pointerEvent(logicalMouseEvent(start.Add(image.Pt(12, 0)), mouse.DirNone)); got != (app.FrameRequested{}) {
		t.Fatalf("drag emitted %v", got)
	}
	if got := w.pointerEvent(logicalMouseEvent(end, mouse.DirNone)); got != nil {
		t.Fatalf("extra drag event = %v", got)
	}
	if w.frameState().Player.Position != s.Player.Track.Duration || w.lastState.Player.Position != 0 {
		t.Fatal("drag must preview the latest position without changing playback")
	}
	want := app.SeekTo{TrackID: "preview", Fraction: app.SeekFractionMax}
	if got := w.pointerEvent(logicalMouseEvent(end, mouse.DirRelease)); got != want {
		t.Fatalf("release emitted %#v, want %#v", got, want)
	}
	if w.frameState().Player.Position != 0 {
		t.Fatal("preview survived release")
	}
}
