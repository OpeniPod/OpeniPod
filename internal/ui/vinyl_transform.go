package ui

import (
	"encoding/binary"
	"image"
	"math"

	"golang.org/x/image/math/f64"
)

// transformVinyl blends premultiplied artwork using bilinear sampling. The
// record and tonearm transforms use uniform scale and rotation.
func transformVinyl(dst *image.RGBA, transform f64.Aff3, src *image.RGBA, sourceBounds image.Rectangle, discRadius float64) {
	transformVinylWithGrooves(dst, transform, src, sourceBounds, discRadius, nil)
}

func transformVinylWithGrooves(dst *image.RGBA, transform f64.Aff3, src *image.RGBA, sourceBounds image.Rectangle, discRadius float64, grooves *image.RGBA) {
	if sourceBounds.Empty() {
		return
	}
	bounds := vinylTransformBounds(transform, sourceBounds).Intersect(dst.Bounds())
	drawBands(bounds, func(band image.Rectangle) {
		drawVinylBand(dst, transform, src, sourceBounds, discRadius, grooves, band)
	})
}

func drawVinylBand(dst *image.RGBA, transform f64.Aff3, src *image.RGBA, sourceBounds image.Rectangle, discRadius float64, grooves *image.RGBA, bounds image.Rectangle) {
	a, b, tx := transform[0], transform[3], transform[2]
	ty := transform[5]

	// Invert the transform once. Fixed-point steps avoid recomputing floating
	// point coordinates, filters and straight alpha for every destination pixel.
	const fractionalBits = 24
	const unit = 1 << fractionalBits
	const weightShift = fractionalBits - 8
	scaleSquared := a*a + b*b
	if scaleSquared == 0 {
		return
	}
	stepX := int64(math.Round(a / scaleSquared * unit))
	stepY := int64(math.Round(-b / scaleSquared * unit))
	minSourceX, minSourceY := int64(sourceBounds.Min.X)*unit, int64(sourceBounds.Min.Y)*unit
	maxSourceX, maxSourceY := int64(sourceBounds.Max.X)*unit, int64(sourceBounds.Max.Y)*unit
	centerX, centerY := 0.0, 0.0
	if discRadius > 0 {
		x, y := float64(sourceBounds.Min.X+sourceBounds.Max.X)/2, float64(sourceBounds.Min.Y+sourceBounds.Max.Y)/2
		centerX, centerY = a*x-b*y+tx, b*x+a*y+ty
		// Include any neighbouring texels used by the bilinear filter.
		discRadius = (discRadius + math.Sqrt2) * math.Sqrt(scaleSquared)
	}
	if discRadius > 0 {
		circleBounds := image.Rect(int(math.Floor(centerX-discRadius)), int(math.Floor(centerY-discRadius)),
			int(math.Ceil(centerX+discRadius)), int(math.Ceil(centerY+discRadius)))
		bounds = bounds.Intersect(circleBounds)
	}
	var grooveRatio, grooveRadius float64
	var grooveStepX, grooveStepY int64
	if grooves != nil {
		grooveRadius = float64(min(sourceBounds.Dx(), sourceBounds.Dy())) / 2 * math.Sqrt(scaleSquared)
		grooveRatio = float64(grooves.Bounds().Dx()) / float64(sourceBounds.Dx())
		grooveStepX = int64(math.Round(float64(stepX) * grooveRatio))
		grooveStepY = int64(math.Round(float64(stepY) * grooveRatio))
	}
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		leftEdge, rightEdge := bounds.Min.X, bounds.Max.X
		if discRadius > 0 {
			dy := float64(y) + .5 - centerY
			squared := discRadius*discRadius - dy*dy
			if squared <= 0 {
				continue
			}
			halfWidth := math.Sqrt(squared)
			leftEdge = max(leftEdge, int(math.Ceil(centerX-halfWidth-.5)))
			rightEdge = min(rightEdge, int(math.Floor(centerX+halfWidth-.5))+1)
			if leftEdge >= rightEdge {
				continue
			}
		}
		dx, dy := float64(leftEdge)+.5-tx, float64(y)+.5-ty
		sx := int64(math.Round((a*dx + b*dy) / scaleSquared * unit))
		sy := int64(math.Round((-b*dx + a*dy) / scaleSquared * unit))
		offset := dst.PixOffset(leftEdge, y)
		outerLeft, outerRight, innerLeft, innerRight := 0, 0, 0, 0
		var grooveX, grooveY int64
		if grooves != nil {
			verticalDistance := float64(y) + .5 - centerY
			outerLeft, outerRight = vinylCircleSpan(centerX, verticalDistance, grooveRadius*.89)
			innerLeft, innerRight = vinylCircleSpan(centerX, verticalDistance, grooveRadius*.41)
			grooveX = int64(math.Round(float64(sx-minSourceX) * grooveRatio))
			grooveY = int64(math.Round(float64(sy-minSourceY) * grooveRatio))
		}
		for x := leftEdge; x < rightEdge; x, sx, sy, offset = x+1, sx+stepX, sy+stepY, offset+4 {
			if grooves != nil && x >= outerLeft && x < outerRight && (x < innerLeft || x >= innerRight) {
				gx := int((grooveX + int64(x-leftEdge)*grooveStepX) >> fractionalBits)
				gy := int((grooveY + int64(x-leftEdge)*grooveStepY) >> fractionalBits)
				i := grooves.PixOffset(gx, gy)
				pixel := binary.LittleEndian.Uint32(grooves.Pix[i:])
				blendVinylTexturePixel(dst.Pix[offset:], pixel)
				continue
			}
			if sx < minSourceX || sx >= maxSourceX || sy < minSourceY || sy >= maxSourceY {
				continue
			}
			filterX, filterY := sx-unit/2, sy-unit/2
			left, top := int(filterX>>fractionalBits), int(filterY>>fractionalBits)
			right, bottom := min(left+1, sourceBounds.Max.X-1), min(top+1, sourceBounds.Max.Y-1)
			left, top = max(left, sourceBounds.Min.X), max(top, sourceBounds.Min.Y)
			topLeft, bottomLeft := src.PixOffset(left, top), src.PixOffset(left, bottom)
			horizontal := (right - left) * 4
			p00 := binary.LittleEndian.Uint32(src.Pix[topLeft:])
			p10 := binary.LittleEndian.Uint32(src.Pix[topLeft+horizontal:])
			p01 := binary.LittleEndian.Uint32(src.Pix[bottomLeft:])
			p11 := binary.LittleEndian.Uint32(src.Pix[bottomLeft+horizontal:])
			if (p00|p10|p01|p11)>>24 == 0 {
				continue
			}

			wx, wy := uint32(filterX>>weightShift)&255, uint32(filterY>>weightShift)&255
			pixel := lerpVinylPixel(lerpVinylPixel(p00, p10, wx), lerpVinylPixel(p01, p11, wx), wy)
			alpha := pixel >> 24
			if alpha < 255 {
				pixel = overVinylPixel(pixel, binary.LittleEndian.Uint32(dst.Pix[offset:]), 255-alpha)
			}
			binary.LittleEndian.PutUint32(dst.Pix[offset:], pixel)
		}
	}
}

func vinylCircleSpan(cx, dy, radius float64) (left, right int) {
	squared := radius*radius - dy*dy
	if squared <= 0 {
		return 0, 0
	}
	width := math.Sqrt(squared)
	return int(math.Ceil(cx - width - .5)), int(math.Floor(cx+width-.5)) + 1
}

func vinylTransformBounds(transform f64.Aff3, sourceBounds image.Rectangle) image.Rectangle {
	a, b, tx, ty := transform[0], transform[3], transform[2], transform[5]
	minX, maxX := math.Inf(1), math.Inf(-1)
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, y := range []int{sourceBounds.Min.Y, sourceBounds.Max.Y} {
		for _, x := range []int{sourceBounds.Min.X, sourceBounds.Max.X} {
			px, py := a*float64(x)-b*float64(y)+tx, b*float64(x)+a*float64(y)+ty
			minX, maxX = min(minX, px), max(maxX, px)
			minY, maxY = min(minY, py), max(maxY, py)
		}
	}
	return image.Rect(int(math.Floor(minX)), int(math.Floor(minY)),
		int(math.Ceil(maxX)), int(math.Ceil(maxY)))
}

const vinylPixelLanes = 0x00ff00ff

func lerpVinylPixel(left, right, weight uint32) uint32 {
	// Two channels fit in separate 16-bit lanes. With weights summing to
	// 256 the sum (including rounding) cannot carry into the next lane.
	lerp := func(a, b uint32) uint32 {
		return (((a&vinylPixelLanes)*(256-weight) + (b&vinylPixelLanes)*weight + 0x00800080) >> 8) & vinylPixelLanes
	}
	return lerp(left, right) | lerp(left>>8, right>>8)<<8
}

func overVinylPixel(foreground, background, inverseAlpha uint32) uint32 {
	scale := func(x uint32) uint32 {
		// Dividing a rounded 16-bit product by 255 in each lane.
		x = (x&vinylPixelLanes)*inverseAlpha + 0x00800080
		return ((x + ((x >> 8) & vinylPixelLanes)) >> 8) & vinylPixelLanes
	}
	return foreground + (scale(background) | scale(background>>8)<<8)
}

func vinylAlphaBounds(img *image.RGBA) image.Rectangle {
	minX, minY, maxX, maxY := img.Bounds().Max.X, img.Bounds().Max.Y, img.Bounds().Min.X, img.Bounds().Min.Y
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			if img.Pix[img.PixOffset(x, y)+3] != 0 {
				minX, minY = min(minX, x), min(minY, y)
				maxX, maxY = max(maxX, x+1), max(maxY, y+1)
			}
		}
	}
	if minX >= maxX || minY >= maxY {
		return image.Rectangle{}
	}
	// Include transparent neighbours needed by bilinear sampling.
	return image.Rect(minX, minY, maxX, maxY).Inset(-1).Intersect(img.Bounds())
}

// Ignore isolated one-level alpha specks around the embedded record. They
// change an output channel by at most one level but inflate its draw bounds.
func vinylDiscRadius(src *image.NRGBA) float64 {
	bounds := src.Bounds()
	cx, cy := float64(bounds.Min.X+bounds.Max.X)/2, float64(bounds.Min.Y+bounds.Max.Y)/2
	var squared float64
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		dy := float64(y) + .5 - cy
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if src.Pix[src.PixOffset(x, y)+3] > 1 {
				dx := float64(x) + .5 - cx
				squared = max(squared, dx*dx+dy*dy)
			}
		}
	}
	return math.Sqrt(squared)
}

type vinylNeedleLayer struct {
	transform, shadowTransform f64.Aff3
	shadow                     *image.RGBA
	pixels                     *image.RGBA
}

func (layer *vinylNeedleLayer) draw(img, needle, shadow *image.RGBA, bounds image.Rectangle, transform, shadowTransform f64.Aff3) {
	if layer.pixels == nil || layer.transform != transform || layer.shadowTransform != shadowTransform || layer.shadow != shadow {
		rect := vinylTransformBounds(transform, bounds).Union(vinylTransformBounds(shadowTransform, bounds))
		pixels := image.NewRGBA(rect)
		transformVinyl(pixels, shadowTransform, shadow, bounds, 0)
		transformVinyl(pixels, transform, needle, bounds, 0)
		*layer = vinylNeedleLayer{transform: transform, shadowTransform: shadowTransform, shadow: shadow, pixels: pixels}
	}
	overArtwork(img, layer.pixels, layer.pixels.Bounds().Min)
}
