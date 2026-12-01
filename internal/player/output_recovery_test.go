package player

import (
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/music"
)

type interruptedDevice struct {
	started   chan int
	interrupt chan struct{}
	closed    chan struct{}
	err       error
}

func (d *interruptedDevice) Write(ctx context.Context, frames [][2]float64) (int, error) {
	d.started <- len(frames)
	select {
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-d.interrupt:
		return len(frames) / 2, d.err
	}
}

func (d *interruptedDevice) Close() error {
	close(d.closed)
	return nil
}

func TestPlayerRecoversOutputAndRetainsPause(t *testing.T) {
	for _, tt := range []struct {
		name  string
		pause bool
	}{
		{name: "playing"},
		{name: "paused", pause: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			disconnected := errors.New("device disconnected")
			oldDevice := &interruptedDevice{
				started:   make(chan int, 1),
				interrupt: make(chan struct{}),
				closed:    make(chan struct{}),
				err:       disconnected,
			}
			newDevice := &testPCMDevice{
				writes: make(chan int, 1),
				closed: make(chan struct{}),
			}
			var returned atomic.Bool
			retries := make(chan struct{}, 1)
			attempts := 0
			p := newPlayer(func() (pcmDevice, error) {
				attempts++
				if attempts == 1 {
					return oldDevice, nil
				}
				if !returned.Load() {
					select {
					case retries <- struct{}{}:
					default:
					}
					return nil, disconnected
				}
				return newDevice, nil
			})
			t.Cleanup(func() {
				if err := p.Close(); err != nil {
					t.Error(err)
				}
			})
			ctx := context.Background()
			track := music.Track{
				ID:   "track-1",
				Path: filepath.Join("..", "library", "testdata", "valid.mp3"),
			}
			if err := p.Play(ctx, track); err != nil {
				t.Fatal(err)
			}
			awaitPlaybackEvent[app.PlaybackStarted](t, p)
			frames := waitForFrames(t, oldDevice.started)
			if tt.pause {
				if err := p.Pause(ctx); err != nil {
					t.Fatal(err)
				}
				awaitPlaybackEvent[app.PlaybackPaused](t, p)
			}
			p.mu.Lock()
			p.audioMu.Lock()
			decoder, position := p.streamer, p.streamer.Position()
			p.audioMu.Unlock()
			p.mu.Unlock()
			close(oldDevice.interrupt)
			lost := awaitPlaybackEvent[app.AudioOutputLost](t, p)
			if !errors.Is(lost.Err, disconnected) {
				t.Fatalf("lost error = %v, want %v", lost.Err, disconnected)
			}
			select {
			case <-retries:
			case <-time.After(2 * time.Second):
				t.Fatal("output reopen was not attempted")
			}
			select {
			case <-oldDevice.closed:
			default:
				t.Fatal("old device is still open")
			}
			p.mu.Lock()
			p.audioMu.Lock()
			preserved := p.track.ID == track.ID && p.streamer == decoder &&
				p.streamer.Position() == position && p.ctrl.Paused == tt.pause
			p.audioMu.Unlock()
			p.mu.Unlock()
			if !preserved {
				t.Fatal("output loss changed the decoder, position or pause state")
			}

			returned.Store(true)
			awaitPlaybackEvent[app.AudioOutputRestored](t, p)
			if tt.pause {
				select {
				case <-newDevice.writes:
					t.Fatal("restoring output resumed a paused track")
				case <-time.After(60 * time.Millisecond):
				}
				if err := p.Resume(ctx); err != nil {
					t.Fatal(err)
				}
				awaitPlaybackEvent[app.PlaybackResumed](t, p)
			}
			if got, want := waitForFrames(t, newDevice.writes), frames-frames/2; got != want {
				t.Fatalf("reopened device got %d frames, want remaining %d", got, want)
			}
		})
	}
}

func waitForFrames(t *testing.T, writes <-chan int) int {
	t.Helper()
	select {
	case frames := <-writes:
		return frames
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for audio frames")
		return 0
	}
}

func TestSeekWhileFinalBatchIsPending(t *testing.T) {
	p := newPlayer(nil)
	t.Cleanup(func() {
		if err := p.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx := context.Background()
	track := music.Track{Path: filepath.Join("..", "library", "testdata", "valid.mp3")}
	if err := p.Play(ctx, track); err != nil {
		t.Fatal(err)
	}
	awaitPlaybackEvent[app.PlaybackStarted](t, p)

	buffer := make([][2]float64, sampleRate.N(20*time.Millisecond))
	var batch audioBatch
	for i := 0; i < 100; i++ {
		batch = p.nextOutputBatch(buffer)
		if batch.finished {
			break
		}
	}
	if !batch.finished {
		t.Fatal("track did not reach its final batch")
	}
	for _, delta := range []time.Duration{0, time.Second} {
		if err := p.Seek(ctx, delta); err != nil {
			t.Fatal(err)
		}
		if got := p.nextOutputBatch(buffer); len(got.samples) != 0 {
			t.Fatalf("seek by %v restarted playback at EOF", delta)
		}
	}
	if err := p.Seek(ctx, -time.Second); err != nil {
		t.Fatal(err)
	}
	if got := p.nextOutputBatch(buffer); len(got.samples) == 0 || got.finished || got.revision == batch.revision {
		t.Fatal("the pending final batch prevented playback from restarting after seek")
	}
}
