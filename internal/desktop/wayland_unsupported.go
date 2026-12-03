//go:build !linux || (!amd64 && !arm64)

package desktop

import (
	"context"

	"github.com/OpeniPod/OpeniPod/internal/app"
)

func RunWayland(context.Context, int, bool, func(context.Context, app.Input, app.Renderer) error) error {
	return ErrWaylandUnavailable
}
