package ui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"testing"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/music"
	"github.com/OpeniPod/OpeniPod/internal/theme"
)

func BenchmarkRenderPixels(b *testing.B) {
	cases := []struct {
		name  string
		state app.AppState
	}{
		{"vinyl", themeUITestState(theme.Default(), app.ScreenNowPlaying)},
		{"cassette", themeUITestState(theme.Cassette(), app.ScreenNowPlaying)},
		{"tracks", themeUITestState(theme.Default(), app.ScreenTracks)},
	}
	logical := image.Pt(ScreenWidth, ScreenHeight)
	for _, tc := range cases {
		for _, scale := range []int{1, 3} {
			b.Run(fmt.Sprintf("%s/%dx", tc.name, scale), func(b *testing.B) {
				display, err := NewDisplay()
				if err != nil {
					b.Fatal(err)
				}
				b.Cleanup(func() {
					if err := display.Close(); err != nil {
						b.Error(err)
					}
				})
				pixels := logical.Mul(scale)
				display.RenderPixels(tc.state, logical, pixels)
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					display.RenderPixels(tc.state, logical, pixels)
				}
			})
		}
	}
}

func BenchmarkScrollTracksWithArtwork(b *testing.B) {
	state := themeUITestState(theme.Default(), app.ScreenTracks)
	state.Library.Tracks = make([]music.Track, 1000)
	state.Library.Artwork = make(map[music.TrackID]image.Image, 24)
	for i := range state.Library.Tracks {
		id := music.TrackID(fmt.Sprint(i))
		state.Library.Tracks[i] = themeUITestTrack(string(id))
		if i < 24 {
			cover := image.NewRGBA(image.Rect(0, 0, 256, 256))
			draw.Draw(cover, cover.Bounds(), image.NewUniform(color.RGBA{R: uint8(i * 10), G: 80, B: 160, A: 255}), image.Point{}, draw.Src)
			state.Library.Artwork[id] = cover
		}
	}
	display, err := NewDisplay()
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		if err := display.Close(); err != nil {
			b.Error(err)
		}
	})
	logical := image.Pt(ScreenWidth, 480)
	pixels := logical.Mul(3)
	visibleRows := len(layoutForSize(state, logical.Y).trackRows)
	display.RenderPixels(state, logical, pixels)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		offset := i % (24 - visibleRows + 1)
		state.Navigation.TrackIndex = offset
		state.Navigation.TrackScrollOffset = offset
		display.RenderPixels(state, logical, pixels)
	}
}
