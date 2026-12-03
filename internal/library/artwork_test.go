package library

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/OpeniPod/OpeniPod/internal/music"
)

func TestReadArtworkMP3(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 320, 160))
	for y := 0; y < 160; y++ {
		for x := 0; x < 320; x++ {
			src.SetRGBA(x, y, color.RGBA{R: 220, G: 32, B: 18, A: 255})
		}
	}
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, src); err != nil {
		t.Fatal(err)
	}
	payload := append([]byte{0}, []byte("image/png\x00\x03\x00")...)
	payload = append(payload, pngData.Bytes()...)
	frame := make([]byte, 10)
	copy(frame, "APIC")
	binary.BigEndian.PutUint32(frame[4:8], uint32(len(payload)))
	file := append(id3Tag(3, append(frame, payload...)), firstMP3Frames(t, 3)...)
	path := filepath.Join(t.TempDir(), "cover.mp3")
	if err := os.WriteFile(path, file, 0600); err != nil {
		t.Fatal(err)
	}
	got := ReadArtwork(context.Background(), music.Track{Path: path})
	if got == nil || got.Bounds().Size() != image.Pt(256, 128) {
		t.Fatalf("artwork=%v", got)
	}
	if color.RGBAModel.Convert(got.At(64, 64)) != (color.RGBA{R: 220, G: 32, B: 18, A: 255}) {
		t.Fatal("cover colors changed")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := ReadArtwork(ctx, music.Track{Path: path}); got != nil {
		t.Fatal("cancelled artwork read")
	}
	if got := ReadArtwork(context.Background(), music.Track{Path: path + ".missing"}); got != nil {
		t.Fatal("missing cover accepted")
	}
}
