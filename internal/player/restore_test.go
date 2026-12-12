package player

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/music"
)

func TestRestorePausedRealTrackDoesNotAdvanceUntilResume(t *testing.T) {
	for _, name := range []string{"valid.mp3", "valid.flac"} {
		t.Run(name, func(t *testing.T) {
			p := newPlayer(nil)
			t.Cleanup(func() {
				if err := p.Close(); err != nil {
					t.Error(err)
				}
			})
			track := music.Track{
				ID:       music.TrackID(name),
				Path:     filepath.Join("..", "library", "testdata", name),
				Title:    "Saved title",
				Duration: time.Hour, // Must be replaced by the decoded duration.
			}
			ctx := context.Background()
			got, position, err := p.RestorePaused(ctx, track, 50*time.Millisecond)
			if err != nil {
				t.Fatal(err)
			}
			if got.ID != track.ID || got.Path != track.Path || got.Title != track.Title ||
				got.Duration <= 0 || got.Duration == track.Duration {
				t.Fatalf("restored track = %+v", got)
			}
			if p.track != got || p.streamer == nil || !p.ctrl.Paused || p.playbackFinished {
				t.Fatal("restored track was not installed paused")
			}
			actual := p.streamRate.D(p.streamer.Position())
			if position != actual || position < 49*time.Millisecond || position > 51*time.Millisecond {
				t.Fatalf("actual restore position = %s, expected near 50 ms", position)
			}
			if p.mixer.Len() != 1 {
				t.Fatal("paused stream was not installed in the mixer")
			}

			for i := 0; i < 3; i++ {
				buf := make([][2]float64, 256)
				p.audioMu.Lock()
				n, ok := p.mixer.Stream(buf)
				still := p.streamer.Position()
				p.audioMu.Unlock()
				if n != len(buf) || !ok {
					t.Fatalf("paused pull = (%d, %t)", n, ok)
				}
				if got := p.streamRate.D(still); got != position {
					t.Fatalf("paused stream advanced to %s from %s", got, position)
				}
				for _, frame := range buf {
					if frame != ([2]float64{}) {
						t.Fatalf("paused stream produced sound: %v", frame)
					}
				}
			}
			// A paused restoration must also suppress periodic position events.
			select {
			case event := <-p.Events():
				t.Fatalf("restore emitted event %#v; no playback transition should be sent", event)
			case <-time.After(positionInterval + 20*time.Millisecond):
			}

			if err := p.Resume(ctx); err != nil {
				t.Fatal(err)
			}
			awaitPlaybackEvent[app.PlaybackResumed](t, p)
			p.audioMu.Lock()
			_, ok := p.volume.Stream(make([][2]float64, 128))
			after := p.streamer.Position()
			p.audioMu.Unlock()
			if !ok || after <= p.streamRate.N(position) {
				t.Fatalf("resumed stream did not advance: %d from %s", after, position)
			}
			if err := p.Pause(ctx); err != nil {
				t.Fatal(err)
			}
			pausedPosition := awaitPlaybackEvent[app.PlaybackPositionChanged](t, p)
			if pausedPosition.TrackID != track.ID || pausedPosition.Position != p.streamRate.D(after) {
				t.Fatalf("pause position = %#v, want track %q at %s", pausedPosition, track.ID, p.streamRate.D(after))
			}
			awaitPlaybackEvent[app.PlaybackPaused](t, p)
		})
	}
}

func TestRestorePausedClampsToDecoderBounds(t *testing.T) {
	for _, filename := range []string{"valid.mp3", "valid.flac"} {
		for _, tc := range []struct {
			name  string
			saved time.Duration
			end   bool
		}{
			{name: "negative", saved: -time.Hour},
			{name: "past end", saved: time.Hour, end: true},
		} {
			t.Run(filename+"/"+tc.name, func(t *testing.T) {
				p := newPlayer(nil)
				defer p.Close()
				track := music.Track{ID: "track", Path: filepath.Join("../library/testdata", filename)}
				decoded, actual, err := p.RestorePaused(context.Background(), track, tc.saved)
				if err != nil {
					t.Fatal(err)
				}
				wantIndex := 0
				if tc.end {
					wantIndex = p.streamer.Len() - 1
				}
				if p.streamer.Position() != wantIndex || actual != p.streamRate.D(wantIndex) || !p.ctrl.Paused {
					t.Fatalf("restored sample=%d, actual=%s, paused=%t, want sample=%d", p.streamer.Position(), actual, p.ctrl.Paused, wantIndex)
				}
				if decoded.Duration != p.streamRate.D(p.streamer.Len()) {
					t.Fatalf("duration = %s, want decoder duration %s", decoded.Duration, p.streamRate.D(p.streamer.Len()))
				}
			})
		}
	}
}

func TestRestorePausedReturnsRecoverableErrorsWithoutPlaybackEvents(t *testing.T) {
	p := newPlayer(nil)
	defer p.Close()
	for _, path := range []string{
		filepath.Join(t.TempDir(), "missing.mp3"),
		filepath.Join(t.TempDir(), "broken.mp3"),
	} {
		if filepath.Base(path) == "broken.mp3" {
			if err := os.WriteFile(path, []byte("bad audio"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if _, _, err := p.RestorePaused(context.Background(), music.Track{ID: "bad", Path: path}, time.Second); err == nil {
			t.Fatalf("RestorePaused(%q) succeeded, expected recoverable error", path)
		}
		if p.streamer != nil {
			t.Fatal("failed restore installed a decoder")
		}
		select {
		case event := <-p.Events():
			t.Fatalf("failed restore emitted %#v", event)
		default:
		}
	}
}

func TestRestorePausedReportsSeekFailure(t *testing.T) {
	// Damage the second FLAC frame's CRC so opening works but restoring into
	// the damaged frame fails synchronously.
	encoded := encodeTestFLAC(t, flacDecodeCase{channels: 1, bits: 16}, 48000,
		flacTestSamples(1, 16, 64))
	encoded[len(encoded)-1] ^= 1
	path := filepath.Join(t.TempDir(), "corrupt.flac")
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	p := newPlayer(nil)
	defer p.Close()
	_, _, err := p.RestorePaused(context.Background(),
		music.Track{ID: "corrupt", Path: path}, 45*time.Second/48000)
	if err == nil || p.streamer != nil {
		t.Fatalf("bad seek: error=%v, installed=%v", err, p.streamer != nil)
	}
}

func TestRestorePausedCancellationLeavesPlayerUnchanged(t *testing.T) {
	p := newPlayer(nil)
	defer p.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err := p.RestorePaused(ctx,
		music.Track{ID: "track", Path: filepath.Join("../library/testdata", "valid.mp3")}, time.Second)
	if !errors.Is(err, context.Canceled) || p.streamer != nil {
		t.Fatalf("cancelled restore: err=%v, installed=%v", err, p.streamer != nil)
	}
}

func TestRestorePausedDoesNotWriteToReadyOutputUntilResume(t *testing.T) {
	device := &testPCMDevice{writes: make(chan int, 1), closed: make(chan struct{})}
	p := newPlayer(func() (pcmDevice, error) { return device, nil })
	defer p.Close()

	track := music.Track{ID: "ready", Path: filepath.Join("../library/testdata", "valid.mp3")}
	if _, _, err := p.RestorePaused(context.Background(), track, 50*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	// Exercise the paused mixer even if the output worker is already waiting.
	p.wakeOutput()
	select {
	case frames := <-device.writes:
		t.Fatalf("paused restoration wrote %d PCM frames before Resume", frames)
	case <-time.After(60 * time.Millisecond):
	}
	if err := p.Resume(context.Background()); err != nil {
		t.Fatal(err)
	}
	awaitPlaybackEvent[app.PlaybackResumed](t, p)
	if frames := waitForFrames(t, device.writes); frames <= 0 {
		t.Fatalf("resume wrote %d frames", frames)
	}
}

func TestRestorePausedRetriesUnavailableOutputOnResume(t *testing.T) {
	unavailable := errors.New("device not ready")
	device := &testPCMDevice{writes: make(chan int, 1), closed: make(chan struct{})}
	attempts := 0
	p := newPlayer(func() (pcmDevice, error) {
		attempts++
		if attempts <= 2 {
			return nil, unavailable
		}
		return device, nil
	})
	defer p.Close()
	lost := awaitPlaybackEvent[app.AudioOutputLost](t, p)
	if !errors.Is(lost.Err, unavailable) {
		t.Fatalf("startup loss: %v", lost.Err)
	}
	track := music.Track{ID: "track", Path: filepath.Join("../library/testdata", "valid.flac")}
	decoded, at, err := p.RestorePaused(context.Background(), track, 60*time.Millisecond)
	if err != nil || at <= 0 || decoded.ID != track.ID {
		t.Fatalf("restored while output unavailable: track=%v at=%s err=%v", decoded, at, err)
	}
	if attempts != 1 || !p.ctrl.Paused || !p.outputUnavailable {
		t.Fatalf("restore opened output or resumed: attempts=%d paused=%t lost=%t", attempts, p.ctrl.Paused, p.outputUnavailable)
	}
	select {
	case event := <-p.Events():
		t.Fatalf("restore emitted %#v", event)
	default:
	}
	if err := p.Resume(context.Background()); err != nil {
		t.Fatal(err)
	}
	lost = awaitPlaybackEvent[app.AudioOutputLost](t, p)
	if !errors.Is(lost.Err, unavailable) || attempts != 2 || !p.ctrl.Paused {
		t.Fatalf("failed retry changed playback: attempts=%d paused=%t lost=%v", attempts, p.ctrl.Paused, lost.Err)
	}
	select {
	case event := <-p.Events():
		t.Fatalf("failed retry emitted unexpected event %#v", event)
	default:
	}
	if err := p.Resume(context.Background()); err != nil {
		t.Fatal(err)
	}
	awaitPlaybackEvent[app.AudioOutputRestored](t, p)
	awaitPlaybackEvent[app.PlaybackResumed](t, p)
	if attempts != 3 || p.outputUnavailable || p.ctrl.Paused {
		t.Fatalf("successful retry: attempts=%d unavailable=%t paused=%t", attempts, p.outputUnavailable, p.ctrl.Paused)
	}
	waitForFrames(t, device.writes)
}

func TestFakeRestorePausedClampsWithoutEvents(t *testing.T) {
	for _, tc := range []struct {
		name, id string
		saved    time.Duration
		want     time.Duration
	}{
		{name: "start", id: "one", saved: -time.Second},
		{name: "middle", id: "two", saved: 3 * time.Second, want: 3 * time.Second},
		{name: "end", id: "three", saved: time.Minute, want: 10 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := NewFake()
			track := music.Track{ID: music.TrackID(tc.id), Duration: 10 * time.Second}
			decoded, at, err := fake.RestorePaused(context.Background(), track, tc.saved)
			if err != nil || decoded != track || at != tc.want {
				t.Fatalf("restore = track=%+v at=%s err=%v", decoded, at, err)
			}
			if fake.Track != track || fake.Position != tc.want || !fake.HasTrack || !fake.Paused || fake.Playing {
				t.Fatalf("fake state after restore: %+v", fake)
			}
			select {
			case event := <-fake.Events():
				t.Fatalf("fake restore emitted %#v", event)
			default:
			}
			if err := fake.Resume(context.Background()); err != nil {
				t.Fatal(err)
			}
			if event := <-fake.Events(); event != (app.PlaybackResumed{}) {
				t.Fatalf("fake resume event = %#v", event)
			}
		})
	}
	fake := NewFake()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := fake.RestorePaused(ctx, music.Track{ID: "other"}, time.Second); !errors.Is(err, context.Canceled) || fake.HasTrack {
		t.Fatalf("cancelled fake restore: err=%v state=%+v", err, fake)
	}
}
