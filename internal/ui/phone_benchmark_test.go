package ui

import (
	"image"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/theme"
)

// Measure full updates and animation ticks separately on a phone-sized buffer.
func BenchmarkPhoneFrame(b *testing.B) {
	for _, tc := range []struct {
		name   string
		theme  theme.Theme
		screen app.Screen
	}{
		{"Vinyl", theme.Default(), app.ScreenNowPlaying},
		{"Cassette", theme.Cassette(), app.ScreenNowPlaying},
		{"Home", theme.Default(), app.ScreenHome},
		{"Tracks", theme.Default(), app.ScreenTracks},
	} {
		b.Run(tc.name, func(b *testing.B) {
			d, err := NewDisplay()
			if err != nil {
				b.Fatal(err)
			}
			defer d.Close()
			s := themeUITestState(tc.theme, tc.screen)
			canvas, pixels := image.Pt(240, 406), image.Pt(720, 1218)
			frame := d.RenderPixels(s, canvas, pixels)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				s.Player.Position += time.Second / 30
				frame = d.RenderPixelsInto(frame, s, canvas, pixels)
				_ = d.ControlsForSize(s, canvas)
			}
		})
		if tc.screen == app.ScreenTracks {
			continue
		}
		b.Run(tc.name+"Animation", func(b *testing.B) {
			d, err := NewDisplay()
			if err != nil {
				b.Fatal(err)
			}
			defer d.Close()
			s := themeUITestState(tc.theme, tc.screen)
			canvas := image.Pt(240, 406)
			frame := d.RenderPixels(s, canvas, image.Pt(720, 1218))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				d.RedrawAnimation(frame, s, canvas)
			}
		})
	}
}
