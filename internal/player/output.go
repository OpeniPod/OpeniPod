package player

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
)

// pcmDevice belongs to one output worker, which closes it after the last write.
type pcmDevice interface {
	Write(ctx context.Context, frames [][2]float64) error
	Close() error
}

// ensureOutputLocked opens the default device on startup and retries on Play.
// Test players without an opener consume the audio stream themselves.
func (p *Player) ensureOutputLocked() error {
	if p.openOutput == nil || p.outputCancel != nil {
		return nil
	}
	device, err := p.openOutput()
	if err != nil {
		return fmt.Errorf("audio output unavailable: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	p.outputCancel = cancel
	p.outputWG.Add(1)
	go p.runOutput(ctx, device)
	return nil
}

func (p *Player) clearMixer() {
	p.audioMu.Lock()
	p.mixer.Clear()
	p.audioMu.Unlock()
}

func (p *Player) runOutput(ctx context.Context, device pcmDevice) {
	defer p.outputWG.Done()

	err := p.writeOutput(ctx, device)
	closeErr := device.Close()

	p.mu.Lock()
	defer p.mu.Unlock()
	p.outputCancel()
	p.outputCancel = nil
	if p.closed {
		p.closeErr = closeErr
		return
	}

	stream := p.clearTrackLocked()
	p.playbackFinished = true
	if stream != nil {
		closeErr = errors.Join(closeErr, stream.Close())
	}
	p.queueEvent(app.PlaybackError{Err: fmt.Errorf("audio output unavailable: %w", errors.Join(err, closeErr))})
}

func (p *Player) writeOutput(ctx context.Context, device pcmDevice) error {
	frames := make([][2]float64, sampleRate.N(20*time.Millisecond))
	for ctx.Err() == nil {
		p.audioMu.Lock()
		active := p.mixer.Len() > 0
		if active {
			p.mixer.Stream(frames)
		}
		p.audioMu.Unlock()
		if active {
			if err := device.Write(ctx, frames); err != nil {
				return err
			}
			continue
		}

		select {
		case <-ctx.Done():
		case <-p.streamReady:
		}
	}
	return ctx.Err()
}
