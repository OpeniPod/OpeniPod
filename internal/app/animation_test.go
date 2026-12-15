package app

import (
	"errors"
	"testing"
	"time"
)

type retainedRenderer struct {
	full, ticks int
	err         error
}

func (r *retainedRenderer) Render(AppState) error  { r.full++; return nil }
func (r *retainedRenderer) Animating() bool        { return r.ticks == 0 }
func (r *retainedRenderer) RenderAnimation() error { r.ticks++; return r.err }

func TestAnimationUsesLastSnapshotUntilStateChanges(t *testing.T) {
	r := &retainedRenderer{}
	a := App{ui: r, frameTicker: time.NewTicker(time.Hour)}
	defer a.frameTicker.Stop()
	if err := a.render(); err != nil || r.full != 1 || a.frameTicks == nil {
		t.Fatalf("first render = %v, frames %d", err, r.full)
	}
	if err := a.renderAnimation(); err != nil || r.full != 1 || r.ticks != 1 || a.frameTicks != nil {
		t.Fatalf("animation = %v, renderer %+v, ticker %v", err, r, a.frameTicks)
	}
	if err := a.render(); err != nil || r.full != 2 {
		t.Fatalf("state render = %v, frames %d", err, r.full)
	}
	r.err = errors.New("paint failed")
	if err := a.renderAnimation(); !errors.Is(err, r.err) {
		t.Fatalf("animation failure = %v", err)
	}
}
