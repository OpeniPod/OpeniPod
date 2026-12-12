package ui

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/music"
	"github.com/OpeniPod/OpeniPod/internal/theme"
)

func TestTrackScrollbarUsesThemeMutedColor(t *testing.T) {
	for _, palette := range []theme.Theme{theme.Default(), theme.Cassette()} {
		t.Run(palette.Name, func(t *testing.T) {
			state := themeUITestState(palette, app.ScreenTracks)
			layout := layoutFor(state)
			display := &Display{scrollbar: &trackScrollbarAnimation{}, scrollbarHeld: true, palette: &palette.Colors}
			img := image.NewRGBA(image.Rect(0, 0, ScreenWidth, ScreenHeight))
			display.renderTrackScrollbar(img, layout, len(state.Library.Tracks), time.Unix(1, 0))
			mid := layout.trackThumb.Min.Add(layout.trackThumb.Size().Div(2))
			muted := parseThemeColor(palette.Colors.Muted)
			want := color.RGBAModel.Convert(color.NRGBA{R: muted.R, G: muted.G, B: muted.B, A: scrollbarThumbAlpha})
			if got := img.RGBAAt(mid.X+1, mid.Y); got != want {
				t.Fatalf("thumb color = %v, want %v", got, want)
			}
		})
	}
}

func TestTrackScrollbarFadesAndResumesWithoutChangingHitArea(t *testing.T) {
	s := app.AppState{Screen: app.ScreenTracks, Library: app.LibraryState{Tracks: make([]music.Track, 11)}}
	d := &Display{scrollbar: &trackScrollbarAnimation{}, backHover: &backHoverAnimation{}}
	now := time.Unix(1, 0)
	bg := color.RGBA{R: 10, G: 12, B: 18, A: 255}
	var paintedWidth int
	sampleThumb := func(at time.Time) color.RGBA {
		layout := layoutFor(s)
		img := image.NewRGBA(image.Rect(0, 0, ScreenWidth, ScreenHeight))
		draw.Draw(img, img.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)
		d.renderTrackScrollbar(img, layout, len(s.Library.Tracks), at)
		mid := layout.trackThumb.Min.Add(layout.trackThumb.Size().Div(2))
		paintedWidth = 0
		for x := layout.trackThumb.Min.X; x < layout.trackThumb.Max.X; x++ {
			if img.RGBAAt(x, mid.Y) != bg {
				paintedWidth++
			}
		}
		return img.RGBAAt(mid.X, mid.Y)
	}
	if got := sampleThumb(now); got != bg || !d.NextFrameDeadline().IsZero() {
		t.Fatalf("idle list drew a thumb or requested a redraw: %v", got)
	}
	s.Navigation.TrackIndex, s.Navigation.TrackScrollOffset = 1, 1
	peak := sampleThumb(now)
	if peak == bg || peak == colorAccent || paintedWidth != 4 || d.NextFrameDeadline() != now.Add(scrollbarHold) {
		t.Fatalf("want a four-pixel translucent thumb before the fade, got color %v and width %d", peak, paintedWidth)
	}
	middle := now.Add(scrollbarHold + scrollbarFade/2)
	if got := sampleThumb(middle); got == bg || got == peak || !d.NextFrameDeadline().After(middle) {
		t.Fatalf("thumb did not fade: %v", got)
	}
	s.Navigation.TrackIndex, s.Navigation.TrackScrollOffset = 2, 2
	if got := sampleThumb(middle); got != peak {
		t.Fatalf("scrolling during the fade did not restore the normal opacity: %v", got)
	}
	d.SetTrackScrollbarHeld(true)
	late := middle.Add(2 * scrollbarHold)
	if got := sampleThumb(late); got != peak {
		t.Fatalf("held thumb disappeared: %v", got)
	}
	d.SetTrackScrollbarHeld(false)
	if got := sampleThumb(late.Add(scrollbarHold + scrollbarFade)); got != bg || !d.NextFrameDeadline().IsZero() {
		t.Fatalf("fade did not finish in the idle state: %v", got)
	}
	for _, control := range Controls(s) {
		if _, ok := control.Event.(app.TrackListScrolledTo); ok {
			return
		}
	}
	t.Fatal("the hidden scrollbar lost its drag target")
}
