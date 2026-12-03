package library

import (
	"bytes"
	"context"
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"os"

	"github.com/OpeniPod/OpeniPod/internal/music"
	"github.com/dhowden/tag"
	xdraw "golang.org/x/image/draw"
)

// ReadArtwork decodes optional embedded artwork. Missing or malformed art is
// not an audio or library error. The returned small image is immutable.
func ReadArtwork(ctx context.Context, track music.Track) (result image.Image) {
	defer func() {
		if recover() != nil {
			result = nil
		}
	}()
	if ctx.Err() != nil {
		return nil
	}
	f, err := os.Open(track.Path)
	if err != nil {
		return nil
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	source := &metadataReadSeeker{source: &audioReadSeeker{ctx: ctx, source: f}, remaining: maxMetadataBytes}
	metadata, err := tag.ReadFrom(source)
	if err != nil {
		return nil
	}
	picture := metadata.Picture()
	if picture == nil || len(picture.Data) == 0 || len(picture.Data) > 8<<20 {
		return nil
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(picture.Data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 4096 || cfg.Height > 4096 || ctx.Err() != nil {
		return nil
	}
	decoded, _, err := image.Decode(bytes.NewReader(picture.Data))
	if err != nil || ctx.Err() != nil {
		return nil
	}
	size := decoded.Bounds().Size()
	scale := max(1.0, float64(max(size.X, size.Y))/256)
	out := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(size.X)/scale)), max(1, int(float64(size.Y)/scale))))
	xdraw.BiLinear.Scale(out, out.Bounds(), decoded, decoded.Bounds(), draw.Src, nil)
	return out
}
