package power

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/OpeniPod/OpeniPod/internal/app"
)

func TestBacklightRead(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  app.BrightnessState
	}{
		{
			name: "rounds percentage to nearest integer",
			files: map[string]string{
				"backlight0/brightness":     "2\n",
				"backlight0/max_brightness": "3\n",
			},
			want: app.BrightnessState{Percent: 67, Known: true},
		},
		{
			name: "clamps readings above maximum",
			files: map[string]string{
				"backlight0/brightness":     "12\n",
				"backlight0/max_brightness": "10\n",
			},
			want: app.BrightnessState{Percent: 100, Known: true},
		},
		{
			name: "missing and malformed devices are unknown",
			files: map[string]string{
				"backlight0/brightness":     "bad\n",
				"backlight0/max_brightness": "10\n",
				"backlight1/brightness":     "5\n",
				"backlight1/max_brightness": "0\n",
			},
			want: app.BrightnessState{},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			writeSysfsFiles(t, root, test.files)

			adapter := newBacklight(root, func(context.Context, string, uint32) error {
				t.Fatal("Read called the writer")
				return nil
			})
			if got := adapter.Read(); got != test.want {
				t.Fatalf("Read() = %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestBacklightReadKeepsSelectedDeviceWhileAvailable(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"backlight0/brightness":     "1\n",
		"backlight0/max_brightness": "3\n",
		"backlight1/brightness":     "2\n",
		"backlight1/max_brightness": "3\n",
	}
	writeSysfsFiles(t, root, files)
	adapter := newBacklight(root, func(context.Context, string, uint32) error { return nil })

	if got, want := adapter.Read(), (app.BrightnessState{Percent: 33, Known: true}); got != want {
		t.Fatalf("first Read() = %+v, want %+v", got, want)
	}

	if err := os.WriteFile(filepath.Join(root, "backlight0", "brightness"), []byte("bad\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, want := adapter.Read(), (app.BrightnessState{Percent: 67, Known: true}); got != want {
		t.Fatalf("Read() after selected device became invalid = %+v, want %+v", got, want)
	}

	if err := os.WriteFile(filepath.Join(root, "backlight0", "brightness"), []byte("0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, want := adapter.Read(), (app.BrightnessState{Percent: 67, Known: true}); got != want {
		t.Fatalf("Read() after original device returned = %+v, want %+v", got, want)
	}
}

func TestBacklightSetClampsAndUsesSelectedDevice(t *testing.T) {
	tests := []struct {
		name       string
		percent    int
		max        string
		wantDevice string
		wantValue  uint32
	}{
		{name: "clamps zero and prevents screen off", percent: 0, max: "3", wantDevice: "backlight0", wantValue: 1},
		{name: "rounds to nearest brightness step", percent: 50, max: "3", wantDevice: "backlight0", wantValue: 2},
		{name: "clamps above one hundred", percent: 150, max: "10", wantDevice: "backlight0", wantValue: 10},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			writeSysfsFiles(t, root, map[string]string{
				"backlight0/brightness":     "1\n",
				"backlight0/max_brightness": test.max + "\n",
				"backlight1/brightness":     "1\n",
				"backlight1/max_brightness": "10\n",
			})

			var gotDevice string
			var gotValue uint32
			adapter := newBacklight(root, func(_ context.Context, device string, value uint32) error {
				gotDevice = device
				gotValue = value
				return nil
			})
			if err := adapter.Set(context.Background(), test.percent); err != nil {
				t.Fatalf("Set() error = %v", err)
			}
			if gotDevice != test.wantDevice || gotValue != test.wantValue {
				t.Fatalf("writer got (%q, %d), want (%q, %d)", gotDevice, gotValue, test.wantDevice, test.wantValue)
			}
		})
	}
}

func TestBacklightSetErrors(t *testing.T) {
	t.Run("no usable device", func(t *testing.T) {
		adapter := newBacklight(filepath.Join(t.TempDir(), "missing"), func(context.Context, string, uint32) error {
			t.Fatal("writer called without a usable device")
			return nil
		})
		if err := adapter.Set(context.Background(), 20); err == nil {
			t.Fatal("Set() error = nil, want an error")
		}
	})

	t.Run("writer error is wrapped", func(t *testing.T) {
		root := t.TempDir()
		writeSysfsFiles(t, root, map[string]string{
			"backlight0/brightness":     "1\n",
			"backlight0/max_brightness": "10\n",
		})
		wantErr := errors.New("logind unavailable")
		adapter := newBacklight(root, func(context.Context, string, uint32) error { return wantErr })
		if err := adapter.Set(context.Background(), 20); !errors.Is(err, wantErr) {
			t.Fatalf("Set() error = %v, want wrapped %v", err, wantErr)
		}
	})
}
