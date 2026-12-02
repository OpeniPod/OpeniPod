package main

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"time"
)

var pulseVolumePercent = regexp.MustCompile(`([0-9]+)%`)

func changeSystemVolume(ctx context.Context, delta int) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	out, err := exec.CommandContext(ctx, "pactl", "get-sink-volume", "@DEFAULT_SINK@").Output()
	if err != nil {
		return fmt.Errorf("read system volume: %w", err)
	}
	volume := pulseVolumePercent.FindSubmatch(out)
	if volume == nil {
		return fmt.Errorf("system volume percentage missing")
	}
	percent, err := strconv.Atoi(string(volume[1]))
	if err != nil {
		return fmt.Errorf("parse system volume: %w", err)
	}
	target := fmt.Sprintf("%d%%", min(100, max(0, percent+delta)))
	if err := exec.CommandContext(ctx, "pactl", "set-sink-volume", "@DEFAULT_SINK@", target).Run(); err != nil {
		return fmt.Errorf("set system volume: %w", err)
	}
	return nil
}
