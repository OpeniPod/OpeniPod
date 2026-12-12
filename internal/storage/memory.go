package storage

import (
	"context"
	"slices"

	"github.com/OpeniPod/OpeniPod/internal/app"
)

// Memory stores settings for one process lifetime.
type Memory struct {
	settings app.SettingsState
}

func NewMemory(volume int) *Memory {
	settings := app.DefaultSettings()
	settings.Volume = volume
	return &Memory{settings: settings}
}

func (m *Memory) LoadSettings(ctx context.Context) (app.SettingsState, error) {
	if err := ctx.Err(); err != nil {
		return app.SettingsState{}, err
	}
	settings := m.settings
	settings.LikedTrackIDs = slices.Clone(settings.LikedTrackIDs)
	return settings, nil
}

func (m *Memory) SaveSettings(ctx context.Context, settings app.SettingsState) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	settings.LikedTrackIDs = slices.Clone(settings.LikedTrackIDs)
	m.settings = settings
	return nil
}
