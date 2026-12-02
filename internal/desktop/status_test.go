package desktop

import (
	"testing"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"golang.org/x/mobile/event/mouse"
)

func TestStatusShadeGestures(t *testing.T) {
	for _, tt := range []struct {
		name       string
		open       bool
		x, y       float32
		endX, endY float32
		want       app.Event
	}{
		{"swipe down from status bar", false, 120, 8, 118, 63, app.OpenStatusShade{}},
		{"tap status bar", false, 120, 8, 120, 8, app.OpenStatusShade{}},
		{"horizontal drag", false, 120, 8, 200, 8, nil},
		{"swipe from content", false, 120, 70, 120, 130, nil},
		{"swipe up", true, 120, 85, 123, 32, app.CloseStatusShade{}},
		{"swipe down while open", true, 120, 85, 120, 145, nil},
		{"tap over transport", true, 140, 269, 140, 269, app.CloseStatusShade{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			window, _ := newTestWindow(t)
			if err := window.Render(app.AppState{StatusShadeOpen: tt.open}); err != nil {
				t.Fatal(err)
			}
			window.pointerEvent(mouse.Event{X: tt.x, Y: tt.y, Button: mouse.ButtonLeft, Direction: mouse.DirPress})
			window.pointerEvent(mouse.Event{X: tt.endX, Y: tt.endY, Direction: mouse.DirNone})
			got := window.pointerEvent(mouse.Event{X: tt.endX, Y: tt.endY, Button: mouse.ButtonLeft, Direction: mouse.DirRelease})
			if got != tt.want {
				t.Fatalf("release = %#v, want %#v", got, tt.want)
			}
		})
	}
}
