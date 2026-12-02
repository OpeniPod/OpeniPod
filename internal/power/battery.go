package power

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/OpeniPod/OpeniPod/internal/app"
)

const powerSupplyPath = "/sys/class/power_supply"

// ReadBattery reads battery state from Linux sysfs. On systems without the
// Linux power-supply interface, it returns an unknown state.
func ReadBattery() app.BatteryState {
	if runtime.GOOS != "linux" {
		return app.BatteryState{}
	}
	return readBattery(powerSupplyPath)
}

func readBattery(root string) app.BatteryState {
	entries, err := os.ReadDir(root)
	if err != nil {
		return app.BatteryState{}
	}

	for _, entry := range entries {
		devicePath := filepath.Join(root, entry.Name())
		deviceType, err := readAttribute(devicePath, "type")
		if err != nil || deviceType != "Battery" {
			continue
		}

		if present, err := readAttribute(devicePath, "present"); err == nil && present == "0" {
			continue
		}

		return readBatteryState(devicePath)
	}

	return app.BatteryState{}
}

func readBatteryState(devicePath string) app.BatteryState {
	var state app.BatteryState

	if capacity, err := readAttribute(devicePath, "capacity"); err == nil {
		if percent, err := strconv.Atoi(capacity); err == nil && percent >= 0 && percent <= 100 {
			state.Percent = percent
			state.Known = true
		}
	}

	if status, err := readAttribute(devicePath, "status"); err == nil {
		switch status {
		case "Charging":
			state.Charging = true
			state.StatusKnown = true
		case "Discharging", "Full", "Not charging":
			state.StatusKnown = true
		}
	}

	return state
}

func readAttribute(devicePath, attribute string) (string, error) {
	data, err := os.ReadFile(filepath.Join(devicePath, attribute))
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}
