//go:build linux && cgo

package player

// NewPlayer opens the default ALSA device and keeps the player usable if it fails.
func NewPlayer() *Player {
	return newPlayer(openPCM)
}
