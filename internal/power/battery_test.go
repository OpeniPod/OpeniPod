package power

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/OpeniPod/OpeniPod/internal/app"
)

func TestReadBattery(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  app.BatteryState
	}{
		{
			name: "charging battery",
			files: map[string]string{
				"BAT0/type":     "Battery\n",
				"BAT0/capacity": "73\n",
				"BAT0/status":   "Charging\n",
			},
			want: app.BatteryState{Percent: 73, Known: true, Charging: true, StatusKnown: true},
		},
		{
			name: "not charging statuses are known",
			files: map[string]string{
				"BAT0/type":     "Battery\n",
				"BAT0/capacity": "100\n",
				"BAT0/status":   "Not charging\n",
			},
			want: app.BatteryState{Percent: 100, Known: true, StatusKnown: true},
		},
		{
			name: "missing attributes are independently unknown",
			files: map[string]string{
				"BAT0/type":   "Battery\n",
				"BAT0/status": "Discharging\n",
			},
			want: app.BatteryState{StatusKnown: true},
		},
		{
			name: "malformed and out of range values are unknown",
			files: map[string]string{
				"BAT0/type":     "Battery\n",
				"BAT0/capacity": "101\n",
				"BAT0/status":   "Unknown\n",
			},
			want: app.BatteryState{},
		},
		{
			name: "skips absent battery",
			files: map[string]string{
				"BAT0/type":     "Battery\n",
				"BAT0/present":  "0\n",
				"BAT0/capacity": "10\n",
				"BAT0/status":   "Charging\n",
				"BAT1/type":     "Battery\n",
				"BAT1/capacity": "45\n",
				"BAT1/status":   "Full\n",
			},
			want: app.BatteryState{Percent: 45, Known: true, StatusKnown: true},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			writeSysfsFiles(t, root, test.files)

			if got := readBattery(root); got != test.want {
				t.Fatalf("readBattery() = %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestReadBatteryUsesSortedBatteryEntries(t *testing.T) {
	root := t.TempDir()
	writeSysfsFiles(t, root, map[string]string{
		"BAT1/type":     "Battery\n",
		"BAT1/capacity": "90\n",
		"BAT1/status":   "Charging\n",
		"BAT0/type":     "Battery\n",
		"BAT0/capacity": "20\n",
		"BAT0/status":   "Discharging\n",
	})

	want := app.BatteryState{Percent: 20, Known: true, StatusKnown: true}
	if got := readBattery(root); got != want {
		t.Fatalf("readBattery() = %+v, want %+v", got, want)
	}
}

func TestReadBatteryFollowsSysfsSymlinks(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(t.TempDir(), "battery")
	writeSysfsFiles(t, target, map[string]string{
		"type":     "Battery\n",
		"capacity": "62\n",
		"status":   "Discharging\n",
	})
	if err := os.Symlink(target, filepath.Join(root, "BAT0")); err != nil {
		t.Fatal(err)
	}

	want := app.BatteryState{Percent: 62, Known: true, StatusKnown: true}
	if got := readBattery(root); got != want {
		t.Fatalf("readBattery() = %+v, want %+v", got, want)
	}
}

func TestReadBatteryMissingRootIsUnknown(t *testing.T) {
	if got := readBattery(filepath.Join(t.TempDir(), "missing")); got != (app.BatteryState{}) {
		t.Fatalf("readBattery() = %+v, want unknown state", got)
	}
}

func writeSysfsFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()

	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
