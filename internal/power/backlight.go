package power

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/OpeniPod/OpeniPod/internal/app"
)

const backlightPath = "/sys/class/backlight"

var errBacklightUnsupported = errors.New("backlight brightness is supported on Linux only")

// Backlight reads and adjusts the Linux system backlight through logind.
type Backlight struct {
	root   string
	write  func(context.Context, string, uint32) error
	mu     sync.Mutex
	device string
}

// NewBacklight creates an adapter for the system backlight.
func NewBacklight() *Backlight {
	return newBacklight(backlightPath, writeLogindBrightness)
}

func newBacklight(root string, write func(context.Context, string, uint32) error) *Backlight {
	return &Backlight{root: root, write: write}
}

// Read returns the current brightness percentage, or an unknown state when it
// cannot be read from sysfs.
func (b *Backlight) Read() app.BrightnessState {
	if runtime.GOOS != "linux" {
		return app.BrightnessState{}
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	device, ok := b.selectDevice()
	if !ok {
		return app.BrightnessState{}
	}

	brightness := device.brightness
	if brightness > device.max {
		brightness = device.max
	}
	percent := int(math.Round(float64(brightness) * 100 / float64(device.max)))
	return app.BrightnessState{Percent: percent, Known: true}
}

// Set asks logind to set brightness. Values are clamped to 1..100 so this
// adapter never turns the display fully off.
func (b *Backlight) Set(ctx context.Context, percent int) error {
	if runtime.GOOS != "linux" {
		return errBacklightUnsupported
	}

	if percent < 1 {
		percent = 1
	} else if percent > 100 {
		percent = 100
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	device, ok := b.selectDevice()
	if !ok {
		return errors.New("no usable backlight device found")
	}

	value := uint32((device.max*int64(percent) + 50) / 100)
	if value == 0 {
		value = 1
	}
	if err := b.write(ctx, device.name, value); err != nil {
		return fmt.Errorf("set backlight %q brightness: %w", device.name, err)
	}
	return nil
}

type backlightDevice struct {
	name       string
	brightness int64
	max        int64
}

func (b *Backlight) selectDevice() (backlightDevice, bool) {
	devices := readBacklightDevices(b.root)
	for _, device := range devices {
		if device.name == b.device {
			return device, true
		}
	}
	if len(devices) == 0 {
		b.device = ""
		return backlightDevice{}, false
	}

	b.device = devices[0].name
	return devices[0], true
}

func readBacklightDevices(root string) []backlightDevice {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}

	devices := make([]backlightDevice, 0, len(entries))
	for _, entry := range entries {
		devicePath := filepath.Join(root, entry.Name())
		brightnessText, err := readAttribute(devicePath, "brightness")
		if err != nil {
			continue
		}
		brightness, err := strconv.ParseInt(brightnessText, 10, 64)
		if err != nil || brightness < 0 {
			continue
		}

		maxText, err := readAttribute(devicePath, "max_brightness")
		if err != nil {
			continue
		}
		max, err := strconv.ParseInt(maxText, 10, 64)
		if err != nil || max <= 0 || max > int64(^uint32(0)) {
			continue
		}

		devices = append(devices, backlightDevice{name: entry.Name(), brightness: brightness, max: max})
	}
	return devices
}

func writeLogindBrightness(ctx context.Context, device string, brightness uint32) error {
	cmd := exec.CommandContext(ctx, "busctl",
		"--system", "--timeout=2s", "call",
		"org.freedesktop.login1",
		"/org/freedesktop/login1/session/self",
		"org.freedesktop.login1.Session",
		"SetBrightness", "ssu", "backlight", device,
		strconv.FormatUint(uint64(brightness), 10),
	)
	output, err := cmd.CombinedOutput()
	if err != nil {
		if detail := strings.TrimSpace(string(output)); detail != "" {
			return fmt.Errorf("busctl: %s: %w", detail, err)
		}
		return fmt.Errorf("run busctl: %w", err)
	}
	return nil
}
