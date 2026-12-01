//go:build !linux

package player

import (
	"context"
	"sync"
	"time"

	"github.com/ebitengine/oto/v3"
)

var nativeOutput = sync.OnceValues(func() (*oto.Context, error) {
	output, ready, err := oto.NewContext(&oto.NewContextOptions{
		SampleRate:   int(sampleRate),
		ChannelCount: 2,
		Format:       oto.FormatSignedInt16LE,
		BufferSize:   200 * time.Millisecond,
	})
	if err != nil {
		return nil, err
	}
	<-ready
	return output, output.Err()
})

// NewPlayer uses the native output provided by Oto on desktop platforms other
// than Linux. Oto owns a single process-wide device context.
func NewPlayer() *Player {
	output, err := nativeOutput()
	if err != nil {
		return newPlayer(func() (pcmDevice, error) { return nil, err })
	}

	p := newPlayer(nil)
	device := output.NewPlayer(&nativeReader{player: p})
	device.SetBufferSize(sampleRate.N(200*time.Millisecond) * pcmBytesPerFrame)
	ctx, cancel := context.WithCancel(context.Background())
	p.outputCancel = cancel
	p.outputWG.Add(1)
	device.Play()
	go func() {
		defer p.outputWG.Done()
		<-ctx.Done()
		err := device.Close()
		p.mu.Lock()
		p.closeErr = err
		p.mu.Unlock()
	}()
	return p
}

type nativeReader struct {
	player *Player
	frames [][2]float64
}

func (r *nativeReader) Read(buffer []byte) (int, error) {
	frames := len(buffer) / pcmBytesPerFrame
	if cap(r.frames) < frames {
		r.frames = make([][2]float64, frames)
	} else {
		r.frames = r.frames[:frames]
	}

	r.player.audioMu.Lock()
	batch := r.player.mixAudioLocked(r.frames)
	r.player.completeAudioLocked(batch)
	r.player.audioMu.Unlock()
	return len(encodePCM(buffer, r.frames)), nil
}
