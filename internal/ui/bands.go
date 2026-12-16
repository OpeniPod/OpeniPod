package ui

import (
	"encoding/binary"
	"image"
	"runtime"
	"sync"
)

// overArtwork composes a premultiplied transparent layer. The needle,
// highlight and bezel all have large fully clear areas. Skip those pixels
// instead of reading and writing the background for every animation frame.
func overArtwork(dst, src *image.RGBA, at image.Point) {
	offset := at.Sub(src.Bounds().Min)
	area := src.Bounds().Add(offset).Intersect(dst.Bounds())
	drawBands(area, func(b image.Rectangle) {
		for y := b.Min.Y; y < b.Max.Y; y++ {
			s := src.PixOffset(b.Min.X-offset.X, y-offset.Y)
			d := dst.PixOffset(b.Min.X, y)
			row := src.Pix[s : s+b.Dx()*4]
			out := dst.Pix[d : d+b.Dx()*4]
			for x := 0; x < len(row); x += 4 {
				p := binary.LittleEndian.Uint32(row[x:])
				if p != 0 {
					blendVinylTexturePixel(out[x:], p)
				}
			}
		}
	})
}

// drawBands splits expensive, independent scan lines, leaving headroom for
// audio and the compositor. All writes finish before the frame is published.
func drawBands(bounds image.Rectangle, draw func(image.Rectangle)) {
	if bounds.Empty() {
		return
	}
	n := min(4, runtime.GOMAXPROCS(0), bounds.Dy(), bounds.Dx()*bounds.Dy()/32000)
	if n < 2 {
		draw(bounds)
		return
	}
	var wg sync.WaitGroup
	wg.Add(n - 1)
	for i := 0; i < n; i++ {
		band := bounds
		band.Min.Y = bounds.Min.Y + i*bounds.Dy()/n
		band.Max.Y = bounds.Min.Y + (i+1)*bounds.Dy()/n
		if i == n-1 {
			draw(band)
			break
		}
		go func() {
			defer wg.Done()
			draw(band)
		}()
	}
	wg.Wait()
}
