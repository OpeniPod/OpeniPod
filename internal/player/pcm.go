package player

import (
	"encoding/binary"
	"math"
)

const pcmBytesPerFrame = 4

// encodePCM converts stereo float samples to little-endian signed 16-bit PCM.
// It reuses buffer capacity when possible.
func encodePCM(buffer []byte, frames [][2]float64) []byte {
	required := len(frames) * pcmBytesPerFrame
	if cap(buffer) < required {
		buffer = make([]byte, required)
	} else {
		buffer = buffer[:required]
	}

	for i, frame := range frames {
		binary.LittleEndian.PutUint16(buffer[i*pcmBytesPerFrame:], uint16(pcmSample(frame[0])))
		binary.LittleEndian.PutUint16(buffer[i*pcmBytesPerFrame+2:], uint16(pcmSample(frame[1])))
	}
	return buffer
}

func pcmSample(sample float64) int16 {
	if math.IsNaN(sample) {
		return 0
	}
	if sample <= -1 {
		return -32768
	}
	if sample >= 1 {
		return 32767
	}
	return int16(sample * 32768)
}
