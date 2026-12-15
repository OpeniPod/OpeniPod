package player

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
)

const outputRetryInterval = 300 * time.Millisecond

// pcmDevice belongs to one output worker. Write returns the number of frames
// accepted by the device even if it cannot finish writing the whole batch.
type pcmDevice interface {
	Write(ctx context.Context, frames [][2]float64) (int, error)
	Close() error
}

type audioBatch struct {
	samples  [][2]float64
	revision uint64
	finished bool
}

// ensureOutputLocked opens the default device on startup and retries on Play or Resume.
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

func (p *Player) wakeOutput() {
	select {
	case p.streamReady <- struct{}{}:
	default:
	}
}

func (p *Player) clearMixer() {
	p.audioMu.Lock()
	p.mixer.Clear()
	p.audioEnd = nil
	p.audioRevision++
	p.audioMu.Unlock()
}

// mixAudioLocked can also supply silence to the native pull-based backend.
func (p *Player) mixAudioLocked(frames [][2]float64) audioBatch {
	p.mixer.Stream(frames)
	return audioBatch{
		samples:  frames,
		revision: p.audioRevision,
		finished: p.mixer.Len() == 0,
	}
}

func (p *Player) completeAudioLocked(batch audioBatch) {
	if batch.finished && batch.revision == p.audioRevision && p.audioEnd != nil {
		close(p.audioEnd)
		p.audioEnd = nil
	}
}

func (p *Player) nextOutputBatch(buffer [][2]float64) audioBatch {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.audioMu.Lock()
	defer p.audioMu.Unlock()
	if p.mixer.Len() == 0 || p.ctrl.Paused {
		return audioBatch{}
	}
	return p.mixAudioLocked(buffer)
}

func (p *Player) runOutput(ctx context.Context, device pcmDevice) {
	defer p.outputWG.Done()
	buffer := make([][2]float64, sampleRate.N(20*time.Millisecond))
	var batch audioBatch
	var interrupted bool
	var closeErr error
	for ctx.Err() == nil {
		if device == nil {
			device = p.reopenOutput(ctx)
			if device == nil {
				break
			}
			closeErr = nil
			p.setOutputError(nil)
		}

		if len(batch.samples) > 0 {
			status := p.pendingOutputStatus(batch.revision)
			if status == outputOutdated {
				batch = audioBatch{}
				interrupted = false
			} else if interrupted && status == outputPaused {
				p.waitForStream(ctx)
				continue
			}
		}

		if len(batch.samples) == 0 {
			batch = p.nextOutputBatch(buffer)
			if len(batch.samples) == 0 {
				p.waitForStream(ctx)
				continue
			}
		}

		written, err := device.Write(ctx, batch.samples)
		batch.samples = batch.samples[written:]
		if len(batch.samples) == 0 {
			p.audioMu.Lock()
			p.completeAudioLocked(batch)
			p.audioMu.Unlock()
		}
		interrupted = err != nil
		if err != nil {
			closeErr = device.Close()
			device = nil
			if ctx.Err() == nil {
				p.setOutputError(errors.Join(err, closeErr))
			}
		}
	}

	if device != nil {
		closeErr = device.Close()
	}
	p.mu.Lock()
	p.closeErr = closeErr
	p.mu.Unlock()
}

func (p *Player) waitForStream(ctx context.Context) {
	select {
	case <-ctx.Done():
	case <-p.streamReady:
	}
}

type outputStatus uint8

const (
	outputCurrent outputStatus = iota
	outputOutdated
	outputPaused
)

func (p *Player) pendingOutputStatus(revision uint64) outputStatus {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.audioMu.Lock()
	defer p.audioMu.Unlock()
	if revision != p.audioRevision {
		return outputOutdated
	}
	if p.ctrl != nil && p.ctrl.Paused {
		return outputPaused
	}
	return outputCurrent
}

func (p *Player) reopenOutput(ctx context.Context) pcmDevice {
	timer := time.NewTicker(outputRetryInterval)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-timer.C:
			device, err := p.openOutput()
			if err == nil {
				return device
			}
		}
	}
}

func (p *Player) setOutputError(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	p.outputUnavailable = err != nil
	if err != nil {
		p.queueEvent(app.AudioOutputLost{Err: fmt.Errorf("audio output unavailable: %w", err)})
	} else {
		p.queueEvent(app.AudioOutputRestored{})
	}
}
