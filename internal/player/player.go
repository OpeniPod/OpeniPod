package player

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/music"

	"github.com/gopxl/beep"
	"github.com/gopxl/beep/effects"
)

const sampleRate beep.SampleRate = 48000
const positionInterval = 250 * time.Millisecond

var ErrClosed = errors.New("player is closed")

type Player struct {
	mu         sync.Mutex
	events     chan app.Event
	eventMu    sync.Mutex
	eventQueue []app.Event
	eventReady chan struct{}
	eventWG    sync.WaitGroup
	shutdown   chan struct{}
	closeDone  chan struct{}
	closeErr   error
	closed     bool
	callbackWG sync.WaitGroup

	audioMu           sync.Mutex
	mixer             beep.Mixer
	audioRevision     uint64
	audioEnd          chan struct{}
	streamReady       chan struct{}
	openOutput        func() (pcmDevice, error)
	outputCancel      context.CancelFunc
	outputWG          sync.WaitGroup
	outputUnavailable bool

	streamer   beep.StreamSeekCloser
	streamRate beep.SampleRate
	resampler  *beep.Resampler
	ctrl       *beep.Ctrl
	volume     *effects.Volume
	equalizer  *equalizer

	track            music.Track
	volumeLevel      int
	equalizerPreset  app.EqualizerPreset
	playbackID       uint64
	playbackStop     chan struct{}
	playbackFinished bool
}

// resetTrackLocked clears the current playback state. The caller must hold p.mu.
func (p *Player) resetTrackLocked() {
	p.streamer = nil
	p.streamRate = 0
	p.resampler = nil
	p.ctrl = nil
	p.volume = nil
	p.equalizer = nil
	p.track = music.Track{}
}

func newPlayer(openOutput func() (pcmDevice, error)) *Player {
	p := &Player{
		events:      make(chan app.Event, 16),
		eventReady:  make(chan struct{}, 1),
		shutdown:    make(chan struct{}),
		closeDone:   make(chan struct{}),
		volumeLevel: 50,
		streamReady: make(chan struct{}, 1),
		openOutput:  openOutput,
	}
	if err := p.ensureOutputLocked(); err != nil {
		p.outputUnavailable = true
		p.queueEvent(app.AudioOutputLost{Err: err})
	}
	p.eventWG.Add(1)
	go p.dispatchEvents()
	return p
}

// openDecodedTrack transfers ownership of the opened file to the decoder.
func openDecodedTrack(track music.Track) (beep.StreamSeekCloser, beep.Format, music.Track, error) {
	file, err := os.Open(track.Path)
	if err != nil {
		return nil, beep.Format{}, track, fmt.Errorf("open track %q: %w", track.Path, err)
	}
	streamer, format, err := decodeTrack(file)
	if err != nil {
		decodeErr := fmt.Errorf("decode track %q: %w", track.Path, err)
		if closeErr := file.Close(); closeErr != nil {
			decodeErr = errors.Join(decodeErr, fmt.Errorf("close track file: %w", closeErr))
		}
		return nil, beep.Format{}, track, decodeErr
	}
	track.Duration = format.SampleRate.D(streamer.Len())
	return streamer, format, track, nil
}

func (p *Player) Play(ctx context.Context, track music.Track) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	streamer, format, decoded, err := openDecodedTrack(track)
	if err != nil {
		if stopErr := p.stopCurrentPlayback(); stopErr != nil {
			err = errors.Join(err, fmt.Errorf("stop current playback: %w", stopErr))
		}
		return p.reportPlaybackError(ctx, err)
	}

	if err := ctx.Err(); err != nil {
		return errors.Join(err, streamer.Close())
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return errors.Join(ErrClosed, streamer.Close())
	}
	if err := ctx.Err(); err != nil {
		return errors.Join(err, streamer.Close())
	}

	// A startup output failure is a device-status error, not a playback error.
	// Notify the app when the first successful Play opens the device.
	retryStartup := p.outputCancel == nil && p.outputUnavailable
	if err := p.ensureOutputLocked(); err != nil {
		p.queueEvent(app.PlaybackError{Err: errors.Join(err, streamer.Close())})
		return nil
	}
	if retryStartup {
		p.outputUnavailable = false
		p.queueEvent(app.AudioOutputRestored{})
	}
	_, err = p.installTrackLocked(ctx, decoded, streamer, format, false, true)
	return err
}

// RestorePaused decodes and seeks a saved track without starting audio or
// emitting playback transition events. It works even without an audio device.
func (p *Player) RestorePaused(ctx context.Context, track music.Track, position time.Duration) (music.Track, time.Duration, error) {
	if err := ctx.Err(); err != nil {
		return music.Track{}, 0, err
	}
	streamer, format, decoded, err := openDecodedTrack(track)
	if err != nil {
		return music.Track{}, 0, err
	}
	if err := ctx.Err(); err != nil {
		return music.Track{}, 0, errors.Join(err, streamer.Close())
	}
	target := seekTarget(format.SampleRate, 0, streamer.Len(), decoded.Duration, position)
	if err := streamer.Seek(target); err != nil {
		return music.Track{}, 0, errors.Join(fmt.Errorf("restore track %q at %s: %w", track.Path, position, err), streamer.Close())
	}
	if err := ctx.Err(); err != nil {
		return music.Track{}, 0, errors.Join(err, streamer.Close())
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return music.Track{}, 0, errors.Join(ErrClosed, streamer.Close())
	}
	if err := ctx.Err(); err != nil {
		return music.Track{}, 0, errors.Join(err, streamer.Close())
	}
	actual, err := p.installTrackLocked(ctx, decoded, streamer, format, true, false)
	if err != nil {
		return music.Track{}, 0, err
	}
	return decoded, actual, nil
}

// installTrackLocked replaces the previous audio chain. The decoder already
// owns its file. A restored chain enters the mixer paused from the outset.
func (p *Player) installTrackLocked(ctx context.Context, track music.Track, streamer beep.StreamSeekCloser, format beep.Format, paused, emitStarted bool) (time.Duration, error) {
	p.playbackID++
	playbackID := p.playbackID
	if p.playbackStop != nil {
		close(p.playbackStop)
		p.playbackStop = nil
	}
	p.clearMixer()
	if p.streamer != nil {
		if err := p.streamer.Close(); err != nil {
			p.resetTrackLocked()
			return 0, errors.Join(fmt.Errorf("close previous track: %w", err), streamer.Close())
		}
	}
	p.streamer = streamer
	p.streamRate = format.SampleRate
	p.track = track
	p.playbackFinished = false

	resampled := beep.Resample(4, format.SampleRate, sampleRate, streamer)
	p.resampler = resampled
	p.equalizer = newEqualizer(resampled, p.equalizerPreset)
	p.ctrl = &beep.Ctrl{Streamer: p.equalizer, Paused: paused}
	p.volume = &effects.Volume{
		Streamer: p.ctrl,
		Base:     2,
		Volume:   volumeToBeep(p.volumeLevel),
		Silent:   p.volumeLevel == 0,
	}
	if err := ctx.Err(); err != nil {
		p.resetTrackLocked()
		return 0, errors.Join(err, streamer.Close())
	}

	position := format.SampleRate.D(streamer.Position())
	if emitStarted {
		p.queueEvent(app.PlaybackStarted{Track: track})
	}
	completed := make(chan struct{})
	playbackStop := make(chan struct{})
	p.playbackStop = playbackStop
	p.callbackWG.Add(1)
	go func() {
		defer p.callbackWG.Done()
		ticker := time.NewTicker(positionInterval)
		defer ticker.Stop()
		for {
			select {
			case <-completed:
				p.finishPlayback(playbackID, streamer)
				return
			case <-playbackStop:
				return
			case <-ticker.C:
				p.reportPosition(playbackID, streamer, format.SampleRate)
			case <-p.shutdown:
				return
			}
		}
	}()
	p.audioMu.Lock()
	p.mixer.Add(p.volume)
	p.audioEnd = completed
	p.audioMu.Unlock()
	if !paused {
		p.wakeOutput()
	}
	return position, nil
}

func (p *Player) stopCurrentPlayback() error {
	p.mu.Lock()

	if p.closed {
		p.mu.Unlock()
		return ErrClosed
	}

	streamer := p.clearTrackLocked()
	p.mu.Unlock()

	if streamer != nil {
		return streamer.Close()
	}

	return nil
}

// clearTrackLocked stops reads before releasing the decoder to its caller.
func (p *Player) clearTrackLocked() beep.StreamSeekCloser {
	p.playbackID++
	if p.playbackStop != nil {
		close(p.playbackStop)
		p.playbackStop = nil
	}
	p.clearMixer()
	streamer := p.streamer
	p.resetTrackLocked()
	p.playbackFinished = false
	return streamer
}

func (p *Player) reportPlaybackError(ctx context.Context, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return ErrClosed
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if !p.queueEvent(app.PlaybackError{Err: err}) {
		return ErrClosed
	}
	return nil
}

func (p *Player) Close() error {
	p.mu.Lock()
	if p.closed {
		closeDone := p.closeDone
		p.mu.Unlock()
		<-closeDone
		return p.closeErr
	}

	p.closed = true
	close(p.shutdown)
	if p.outputCancel != nil {
		p.outputCancel()
	}
	streamer := p.clearTrackLocked()
	p.mu.Unlock()

	var closeErr error
	if streamer != nil {
		closeErr = streamer.Close()
	}
	p.outputWG.Wait()
	p.callbackWG.Wait()
	p.eventWG.Wait()

	if closeErr != nil {
		closeErr = fmt.Errorf("close current audio stream: %w", closeErr)
	}
	p.mu.Lock()
	p.closeErr = errors.Join(closeErr, p.closeErr)
	close(p.closeDone)
	p.mu.Unlock()
	return p.closeErr
}

func (p *Player) Pause(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed {
		return ErrClosed
	}
	if p.ctrl == nil {
		if p.playbackFinished {
			return nil
		}
		return errors.New("no track is playing")
	}

	wasPaused := p.ctrl.Paused
	p.audioMu.Lock()
	p.ctrl.Paused = true
	position := p.streamRate.D(p.streamer.Position())
	p.audioMu.Unlock()

	if err := ctx.Err(); err != nil {
		p.audioMu.Lock()
		p.ctrl.Paused = wasPaused
		p.audioMu.Unlock()
		return err
	}
	// Capture the exact paused sample, rather than the previous ticker update.
	p.queueEvent(app.PlaybackPositionChanged{TrackID: p.track.ID, Position: position})
	p.queueEvent(app.PlaybackPaused{})
	return nil
}

func (p *Player) Resume(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed {
		return ErrClosed
	}
	if p.ctrl == nil {
		if p.playbackFinished {
			return nil
		}
		return errors.New("no track is playing")
	}

	// A restored paused track may have no output device because startup failed.
	// Keep it paused until the device can actually be opened.
	retryStartup := p.outputCancel == nil
	if retryStartup {
		if err := p.ensureOutputLocked(); err != nil {
			p.outputUnavailable = true
			p.queueEvent(app.AudioOutputLost{Err: err})
			return nil
		}
		if p.outputUnavailable {
			p.outputUnavailable = false
			p.queueEvent(app.AudioOutputRestored{})
		}
	}
	wasPaused := p.ctrl.Paused
	p.audioMu.Lock()
	p.ctrl.Paused = false
	p.audioMu.Unlock()

	if err := ctx.Err(); err != nil {
		p.audioMu.Lock()
		p.ctrl.Paused = wasPaused
		p.audioMu.Unlock()
		return err
	}
	p.queueEvent(app.PlaybackResumed{})
	p.wakeOutput()
	return nil
}

// Seek moves the current stream relative to its current position. It preserves
// playback and pause state and clamps the target to the track boundaries.
func (p *Player) Seek(ctx context.Context, delta time.Duration) error {
	return p.seek(ctx, "", delta, false)
}

// SeekTo moves the identified track to an absolute position, without relying
// on the last reported playback position.
func (p *Player) SeekTo(ctx context.Context, id music.TrackID, position time.Duration) error {
	return p.seek(ctx, id, position, true)
}

func (p *Player) seek(ctx context.Context, id music.TrackID, value time.Duration, absolute bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed {
		return ErrClosed
	}
	if absolute && (id == "" || p.track.ID != id) {
		return nil
	}
	if p.streamer == nil || p.ctrl == nil || p.streamRate <= 0 {
		if p.playbackFinished {
			return nil
		}
		return errors.New("no track is playing")
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	p.audioMu.Lock()
	position := p.streamer.Position()
	delta := value
	if absolute {
		value = min(max(0, value), p.track.Duration)
		delta = value - p.streamRate.D(position)
	}
	finalBatchPending := p.audioEnd != nil && p.mixer.Len() == 0
	if position >= p.streamer.Len() && (!finalBatchPending || delta >= 0) {
		p.audioMu.Unlock()
		return nil
	}
	target := seekTarget(p.streamRate, position, p.streamer.Len(), p.track.Duration, delta)
	if absolute {
		target = seekTarget(p.streamRate, 0, p.streamer.Len(), p.track.Duration, value)
	}
	err := p.streamer.Seek(target)
	if err != nil {
		p.audioMu.Unlock()
		return fmt.Errorf("seek current track: %w", err)
	}
	p.resampler = beep.Resample(4, p.streamRate, sampleRate, p.streamer)
	p.equalizer.source = p.resampler
	p.equalizer.state = [2]biquadState{}
	p.audioRevision++
	if finalBatchPending {
		p.mixer.Add(p.volume)
	}
	p.audioMu.Unlock()
	p.wakeOutput()
	if !p.queueEvent(app.PlaybackPositionChanged{TrackID: p.track.ID, Position: p.streamRate.D(target)}) {
		return ErrClosed
	}
	return nil
}

func seekTarget(rate beep.SampleRate, position, length int, duration, delta time.Duration) int {
	current := rate.D(position)
	targetTime := current
	switch {
	case delta > 0 && (duration <= current || delta >= duration-current):
		targetTime = duration
	case delta < 0 && delta <= -current:
		targetTime = 0
	default:
		targetTime += delta
	}
	target := rate.N(targetTime)
	if length > 0 && target >= length {
		return length - 1
	}
	if target < 0 {
		return 0
	}
	return target
}

func (p *Player) SetVolume(ctx context.Context, vol int) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed {
		return ErrClosed
	}
	if vol < 0 {
		vol = 0
	}

	if vol > 100 {
		vol = 100
	}

	p.volumeLevel = vol

	if p.volume != nil {
		p.audioMu.Lock()
		p.volume.Volume = volumeToBeep(vol)
		p.volume.Silent = vol == 0
		p.audioMu.Unlock()
	}

	return nil
}

// SetEqualizer changes tone without restarting or resuming the current track.
func (p *Player) SetEqualizer(ctx context.Context, preset app.EqualizerPreset) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !preset.Valid() {
		return fmt.Errorf("unknown equalizer preset %q", string(preset))
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return ErrClosed
	}
	p.equalizerPreset = preset
	if p.equalizer != nil {
		p.audioMu.Lock()
		p.equalizer.setPreset(preset)
		p.audioMu.Unlock()
	}
	return nil
}

func (p *Player) finishPlayback(playbackID uint64, streamer beep.StreamSeekCloser) {
	p.mu.Lock()
	if p.closed || p.playbackID != playbackID || p.streamer == nil {
		p.mu.Unlock()
		return
	}

	p.resetTrackLocked()
	p.playbackStop = nil
	p.playbackFinished = true
	p.mu.Unlock()

	closeErr := errors.Join(streamer.Err(), streamer.Close())

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed || p.playbackID != playbackID {
		return
	}

	var event app.Event = app.TrackFinished{}
	if closeErr != nil {
		event = app.PlaybackError{Err: fmt.Errorf("complete track: %w", closeErr)}
	}

	p.queueEvent(event)
}

func (p *Player) reportPosition(playbackID uint64, streamer beep.StreamSeekCloser, rate beep.SampleRate) {
	p.mu.Lock()
	if p.closed || p.outputUnavailable || p.playbackID != playbackID || p.streamer == nil || p.ctrl == nil {
		p.mu.Unlock()
		return
	}

	p.audioMu.Lock()
	paused := p.ctrl.Paused
	position := streamer.Position()
	p.audioMu.Unlock()
	if !paused {
		p.queueEvent(app.PlaybackPositionChanged{TrackID: p.track.ID, Position: rate.D(position)})
	}
	p.mu.Unlock()
}

func (p *Player) queueEvent(event app.Event) bool {
	select {
	case <-p.shutdown:
		return false
	default:
	}

	p.eventMu.Lock()
	select {
	case <-p.shutdown:
		p.eventMu.Unlock()
		return false
	default:
	}
	p.eventQueue = append(p.eventQueue, event)
	p.eventMu.Unlock()

	select {
	case p.eventReady <- struct{}{}:
	default:
	}
	return true
}

func (p *Player) dispatchEvents() {
	defer p.eventWG.Done()
	for {
		p.eventMu.Lock()
		if len(p.eventQueue) > 0 {
			event := p.eventQueue[0]
			p.eventQueue[0] = nil
			p.eventQueue = p.eventQueue[1:]
			if len(p.eventQueue) == 0 {
				p.eventQueue = nil
			}
			p.eventMu.Unlock()

			select {
			case p.events <- event:
			case <-p.shutdown:
				return
			}
			continue
		}
		p.eventMu.Unlock()

		select {
		case <-p.eventReady:
		case <-p.shutdown:
			return
		}
	}
}

func volumeToBeep(vol int) float64 {
	// 0: -6.0, 25: -4.5, 50: -3.0, 75: -1.5, 100: 0.0
	return -6.0 + 6.0*float64(vol)/100.0
}

func (p *Player) Events() <-chan app.Event {
	return p.events
}
