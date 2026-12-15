package ui

import (
	"image"
	"image/draw"
	"math"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
)

type vinylPlatterLayer struct {
	region image.Rectangle
	pixels *image.RGBA
}

func (layer *vinylPlatterLayer) draw(img *image.RGBA, platter *image.NRGBA, region image.Rectangle, cx, cy float64) {
	if layer.pixels == nil || layer.region != region {
		source := platter.Bounds()
		scale := math.Min(float64(region.Dx())/float64(source.Dx()), float64(region.Dy())/float64(source.Dy())) * vinylPlatterScale
		centerX, centerY := float64(source.Min.X+source.Max.X)/2, float64(source.Min.Y+source.Max.Y)/2
		transform := f64.Aff3{scale, 0, cx - scale*centerX, 0, scale, cy - scale*centerY}
		bounds := vinylTransformBounds(transform, source)
		pixels := image.NewRGBA(bounds)
		xdraw.ApproxBiLinear.Transform(pixels, transform, platter, source, xdraw.Over, nil)
		*layer = vinylPlatterLayer{region: region, pixels: pixels}
	}
	pixels := layer.pixels
	draw.Draw(img, pixels.Bounds(), pixels, pixels.Bounds().Min, draw.Over)
}

type vinylDiscLayer struct {
	stillSource    *image.RGBA
	stillTransform f64.Aff3
	stillRegion    image.Rectangle
	stillPixels    *image.RGBA
	grooveSource   *image.RGBA
	grooves        *image.RGBA
	highlight      vinylHighlight
}

func (layer *vinylDiscLayer) draw(img, record *image.RGBA, transform f64.Aff3, radius float64, region image.Rectangle, offsetX float64, rotating bool) {
	cx, cy := float64(region.Min.X+region.Max.X)/2, float64(region.Min.Y+region.Max.Y)/2
	lightRadius := float64(min(region.Dx(), region.Dy()))/2 - 1
	// Leave room for the fractional center and the bilinear filter at the rim.
	half := int(math.Ceil((radius+math.Sqrt2)*math.Hypot(transform[0], transform[3]))) + 1
	origin := image.Pt(int(math.Floor(cx))-half, int(math.Floor(cy))-half)
	side := 2*half + 1
	bounds := image.Rectangle{Min: origin, Max: origin.Add(image.Pt(side, side))}
	source := record.Bounds()
	if !rotating {
		if layer.stillPixels == nil || layer.stillSource != record || layer.stillTransform != transform || layer.stillRegion != region {
			pixels := image.NewRGBA(bounds.Union(region))
			transformVinyl(pixels, transform, record, source, radius)
			layer.highlight.draw(pixels, cx, cy, lightRadius)
			layer.stillSource, layer.stillTransform, layer.stillRegion, layer.stillPixels = record, transform, region, pixels
		}
		pixels := layer.stillPixels
		translateVinylTexture(img, pixels, offsetX)
		return
	}

	// Sample a smaller texture in the low-contrast grooves at phone resolution.
	// Keep the contrasting label and record edge on the full-resolution path.
	const movingNativeLimit = 520
	var grooves *image.RGBA
	if side > movingNativeLimit {
		samples := min(source.Dx(), (side*2+1)/3)
		lowBounds := image.Rect(0, 0, samples, samples)
		if layer.grooveSource != record || layer.grooves.Bounds() != lowBounds {
			if layer.grooves == nil || layer.grooves.Bounds() != lowBounds {
				layer.grooves = image.NewRGBA(lowBounds)
			}
			xdraw.ApproxBiLinear.Scale(layer.grooves, lowBounds, record, source, draw.Src, nil)
			layer.grooveSource = record
		}
		grooves = layer.grooves
	}
	transform[2] += offsetX
	transformVinylWithGrooves(img, transform, record, source, radius, grooves)
	layer.highlight.draw(img, cx+offsetX, cy, lightRadius)
}
