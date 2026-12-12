package app

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/music"
)

type tonearmTestPlayer struct {
	Player
	plays   int
	pauses  int
	resumes int
	seeks   int
	seekTo  time.Duration
}

func (p *tonearmTestPlayer) Play(context.Context, music.Track) error {
	p.plays++
	return nil
}

func (p *tonearmTestPlayer) Pause(context.Context) error {
	p.pauses++
	return nil
}

func (p *tonearmTestPlayer) Resume(context.Context) error {
	p.resumes++
	return nil
}

func (p *tonearmTestPlayer) SeekTo(_ context.Context, _ music.TrackID, position time.Duration) error {
	p.seeks++
	p.seekTo = position
	return nil
}

type tonearmTestRenderer struct {
	animating bool
}

func (tonearmTestRenderer) Render(AppState) error { return nil }
func (r tonearmTestRenderer) Animating() bool     { return r.animating }

func TestPlaybackWaitsForTonearmTransition(t *testing.T) {
	track := music.Track{ID: "test-track", Title: "Test"}
	player := &tonearmTestPlayer{}
	renderer := tonearmTestRenderer{animating: true}
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	application := &App{
		state:         AppState{Player: PlayerState{Track: track, HasTrack: true, Status: StatusStopped}},
		player:        player,
		ui:            renderer,
		logger:        slog.New(slog.NewTextHandler(io.Discard, nil)),
		playbackTimer: timer,
	}

	t.Cleanup(func() { timer.Stop() })
	ctx := context.Background()

	if err := application.apply(ctx, PlayPausePressed{}); err != nil {
		t.Fatal(err)
	}
	if player.plays != 0 || application.state.TonearmTarget != TonearmOnRecord {
		t.Fatalf("play started before the needle landed: plays=%d target=%v", player.plays, application.state.TonearmTarget)
	}
	renderer.animating = false
	application.ui = renderer
	if err := application.apply(ctx, Scroll{}); err != nil {
		t.Fatal(err)
	}
	if player.plays != 1 {
		t.Fatalf("play calls after landing = %d, want 1", player.plays)
	}
	if err := application.apply(ctx, PlaybackStarted{Track: track}); err != nil {
		t.Fatal(err)
	}

	renderer.animating = true
	application.ui = renderer
	if err := application.apply(ctx, PlayPausePressed{}); err != nil {
		t.Fatal(err)
	}
	if player.pauses != 1 || application.state.TonearmTarget != TonearmOffRecord {
		t.Fatalf("pause was not immediate: pauses=%d target=%v", player.pauses, application.state.TonearmTarget)
	}
	if err := application.apply(ctx, PlaybackPaused{}); err != nil {
		t.Fatal(err)
	}

	renderer.animating = true
	application.ui = renderer
	if err := application.apply(ctx, PlayPausePressed{}); err != nil {
		t.Fatal(err)
	}
	if player.resumes != 0 || application.state.TonearmTarget != TonearmOnRecord {
		t.Fatalf("resume started before the needle landed: resumes=%d target=%v", player.resumes, application.state.TonearmTarget)
	}
	renderer.animating = false
	application.ui = renderer
	if err := application.apply(ctx, Scroll{}); err != nil {
		t.Fatal(err)
	}
	if player.resumes != 1 {
		t.Fatalf("resume calls after landing = %d, want 1", player.resumes)
	}
}

func TestAbsoluteSeekStartsTonearmTransition(t *testing.T) {
	track := music.Track{ID: "test-track", Title: "Test", Duration: 100 * time.Second}
	player := &tonearmTestPlayer{}
	application := &App{
		state: AppState{
			Screen: ScreenNowPlaying,
			Player: PlayerState{Track: track, HasTrack: true, Status: StatusPlaying},
		},
		player: player,
		ui:     tonearmTestRenderer{},
		logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	if err := application.apply(context.Background(), SeekTo{TrackID: track.ID, Fraction: 7500}); err != nil {
		t.Fatal(err)
	}
	if player.seeks != 1 || player.seekTo != 75*time.Second {
		t.Fatalf("seek command = %d at %s, want one seek to 1m15s", player.seeks, player.seekTo)
	}
	if got := application.state.TonearmSeek; got.TrackID != track.ID ||
		got.Position != 75*time.Second || got.Sequence != 1 {
		t.Fatalf("tonearm seek state = %+v, want target track at 1m15s, sequence 1", got)
	}
}
