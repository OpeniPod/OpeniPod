package player

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/music"
)

type testPCMDevice struct {
	writes chan int
	closed chan struct{}
}

func (d *testPCMDevice) Write(ctx context.Context, frames [][2]float64) (int, error) {
	select {
	case d.writes <- len(frames):
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	<-ctx.Done()
	return 0, ctx.Err()
}

func (d *testPCMDevice) Close() error {
	close(d.closed)
	return nil
}

func TestPlayerRetriesUnavailableOutputOnPlay(t *testing.T) {
	openErr := errors.New("device is unavailable")
	device := &testPCMDevice{
		writes: make(chan int, 1),
		closed: make(chan struct{}),
	}
	openCalls := 0
	p := newPlayer(func() (pcmDevice, error) {
		openCalls++
		if openCalls <= 2 {
			return nil, openErr
		}
		return device, nil
	})
	t.Cleanup(func() {
		if err := p.Close(); err != nil {
			t.Errorf("close player: %v", err)
		}
	})

	startupErr := awaitPlaybackEvent[app.AudioOutputLost](t, p)
	if !errors.Is(startupErr.Err, openErr) {
		t.Fatalf("startup error = %v, want it to wrap %v", startupErr.Err, openErr)
	}

	ctx := context.Background()
	track := music.Track{
		ID:    "valid-track",
		Path:  filepath.Join("..", "library", "testdata", "valid.mp3"),
		Title: "Valid track",
	}
	if err := p.Play(ctx, track); err != nil {
		t.Fatalf("play with no output: %v", err)
	}
	if event := awaitPlaybackEvent[app.PlaybackError](t, p); !errors.Is(event.Err, openErr) {
		t.Fatalf("playback error = %v, want it to wrap %v", event.Err, openErr)
	}
	if err := p.Play(ctx, track); err != nil {
		t.Fatalf("play after restoring output: %v", err)
	}
	awaitPlaybackEvent[app.AudioOutputRestored](t, p)
	started := awaitPlaybackEvent[app.PlaybackStarted](t, p)
	if started.Track.ID != track.ID {
		t.Fatalf("started track ID = %q, want %q", started.Track.ID, track.ID)
	}
	select {
	case frames := <-device.writes:
		if frames == 0 {
			t.Fatal("output received no PCM frames")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for PCM")
	}

	if openCalls != 3 {
		t.Fatalf("output open attempts = %d, want startup and two retries", openCalls)
	}
	if err := p.Close(); err != nil {
		t.Fatalf("close player: %v", err)
	}
	select {
	case <-device.closed:
	default:
		t.Fatal("Close returned before closing the PCM device")
	}
}
