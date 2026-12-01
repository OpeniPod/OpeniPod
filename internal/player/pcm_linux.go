//go:build linux && cgo

package player

/*
#cgo pkg-config: alsa
#include <alsa/asoundlib.h>
#include <errno.h>

static int open_default_pcm(snd_pcm_t **handle) {
	return snd_pcm_open(handle, "default", SND_PCM_STREAM_PLAYBACK,
		SND_PCM_NONBLOCK);
}

static int configure_pcm(snd_pcm_t *handle, unsigned int rate) {
	int result = snd_pcm_set_params(handle, SND_PCM_FORMAT_S16_LE,
		SND_PCM_ACCESS_RW_INTERLEAVED, 2, rate, 1, 400000);
	if (result < 0) {
		return result;
	}

	snd_pcm_sw_params_t *params;
	snd_pcm_sw_params_alloca(&params);
	result = snd_pcm_sw_params_current(handle, params);
	if (result < 0) {
		return result;
	}
	// Start as soon as any frames are queued, so short tracks are audible.
	result = snd_pcm_sw_params_set_start_threshold(handle, params, 1);
	if (result < 0) {
		return result;
	}
	return snd_pcm_sw_params(handle, params);
}
*/
import "C"

import (
	"context"
	"fmt"
	"unsafe"
)

const pcmWaitMillis = 50

type alsaPCM struct {
	handle *C.snd_pcm_t
	buffer []byte
}

func openPCM() (pcmDevice, error) {
	var handle *C.snd_pcm_t
	if result := C.open_default_pcm(&handle); result < 0 {
		return nil, alsaError("open default playback device", result)
	}

	if result := C.configure_pcm(handle, C.uint(sampleRate)); result < 0 {
		closeResult := C.snd_pcm_close(handle)
		configureErr := alsaError("configure playback device", result)
		if closeResult < 0 {
			return nil, fmt.Errorf("%w; close playback device: %s",
				configureErr, C.GoString(C.snd_strerror(closeResult)))
		}
		return nil, configureErr
	}

	return &alsaPCM{handle: handle}, nil
}

func (p *alsaPCM) Write(ctx context.Context, frames [][2]float64) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if len(frames) == 0 {
		return 0, nil
	}

	if p.handle == nil {
		return 0, fmt.Errorf("write audio: playback device is closed")
	}

	p.buffer = encodePCM(p.buffer, frames)

	remaining := len(frames)
	frameOffset := 0
	for remaining > 0 {
		if err := ctx.Err(); err != nil {
			return frameOffset, err
		}

		written := C.snd_pcm_writei(p.handle,
			unsafe.Pointer(&p.buffer[frameOffset*pcmBytesPerFrame]),
			C.snd_pcm_uframes_t(remaining))
		if written > 0 {
			count := int(written)
			frameOffset += count
			remaining -= count
			continue
		}
		if written == 0 || written == -C.EAGAIN {
			if err := p.waitWritable(ctx); err != nil {
				return frameOffset, err
			}
			continue
		}
		if written == -C.EINTR {
			continue
		}
		if err := p.recover(C.int(written)); err != nil {
			return frameOffset, err
		}
	}
	return frameOffset, nil
}

func (p *alsaPCM) waitWritable(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		result := C.snd_pcm_wait(p.handle, pcmWaitMillis)
		if result >= 0 {
			return nil
		}
		if result == -C.EINTR {
			continue
		}
		if err := p.recover(result); err != nil {
			return err
		}
		return nil
	}
}

func (p *alsaPCM) recover(result C.int) error {
	if result == -C.EPIPE || result == -C.ESTRPIPE {
		if prepared := C.snd_pcm_prepare(p.handle); prepared < 0 {
			return alsaError("prepare playback device after underrun or suspend", prepared)
		}
		return nil
	}
	if recovered := C.snd_pcm_recover(p.handle, result, 1); recovered < 0 {
		return alsaError("recover playback device", recovered)
	}
	return nil
}

func (p *alsaPCM) Close() error {
	if p.handle == nil {
		return nil
	}

	result := C.snd_pcm_close(p.handle)
	p.handle = nil
	p.buffer = nil
	if result < 0 {
		return alsaError("close playback device", result)
	}
	return nil
}

func alsaError(operation string, result C.int) error {
	return fmt.Errorf("%s: %s", operation, C.GoString(C.snd_strerror(result)))
}
