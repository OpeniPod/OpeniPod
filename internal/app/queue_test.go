package app

import (
	"slices"
	"testing"

	"github.com/OpeniPod/OpeniPod/internal/music"
)

func TestManualQueueTakesPriorityAndResumesSequentialPass(t *testing.T) {
	state := playbackState(5, false, RepeatOff)
	started, commands := Reduce(state, SelectPressed{})
	state = confirmPlayback(t, started, commands)
	state, _ = Reduce(state, TrackQueued{TrackID: "3"})
	snapshot := state
	state, _ = Reduce(state, TrackQueued{TrackID: "1"})
	if !slices.Equal(snapshot.Queue.TrackIDs, []music.TrackID{"3"}) ||
		!slices.Equal(state.Queue.TrackIDs, []music.TrackID{"3", "1"}) ||
		state.Player.Track.ID != "0" {
		t.Fatal("queue append changed playback or an earlier snapshot")
	}
	state.Screen = ScreenSettings
	for i, want := range []music.TrackID{"3", "1", "2", "4"} {
		var event Event = TrackFinished{}
		if i == 1 {
			event = NextPressed{}
		}
		next, commands := Reduce(state, event)
		state = confirmPlayback(t, next, commands)
		if got := state.Player.Track.ID; got != want {
			t.Fatalf("%T played %q, want %q", event, got, want)
		}
		if i == 0 && state.Screen != ScreenSettings {
			t.Fatal("automatic queued playback navigated away from Settings")
		}
	}
	stopped, commands := Reduce(state, TrackFinished{})
	if stopped.Player.Status != StatusStopped || len(commands) != 0 || len(stopped.Queue.TrackIDs) != 0 {
		t.Fatal("RepeatOff did not end the automatic pass after draining the queue")
	}
}

func TestQueuePreviewAndShuffleResumeOriginalPass(t *testing.T) {
	state := playbackState(5, true, RepeatOff)
	started, commands := Reduce(state, SelectPressed{})
	state = confirmPlayback(t, started, commands)
	state.playbackOrder = []music.TrackID{"0", "4", "2", "3", "1"}
	state, _ = Reduce(state, TrackQueued{TrackID: "3"})
	want := []music.TrackID{"3", "4", "2", "1"}
	preview := state.UpcomingTracks(10)
	got := make([]music.TrackID, 0, len(preview))
	for _, track := range preview {
		got = append(got, track.ID)
	}
	if !slices.Equal(got, want) || !slices.Equal(state.Queue.TrackIDs, []music.TrackID{"3"}) {
		t.Fatalf("preview = %v, live queue = %v", got, state.Queue.TrackIDs)
	}
	for _, id := range want {
		next, commands := Reduce(state, TrackFinished{})
		state = confirmPlayback(t, next, commands)
		if state.Player.Track.ID != id {
			t.Fatalf("shuffled playback chose %q, want %q", state.Player.Track.ID, id)
		}
	}
	if _, commands := Reduce(state, TrackFinished{}); len(commands) != 0 {
		t.Fatalf("shuffled pass replayed a manually queued track: %v", commands)
	}
}

func TestManualQueueIgnoresDuplicatesAndTakesPriorityOverRepeatOne(t *testing.T) {
	state := playbackState(3, false, RepeatOne)
	for _, id := range []music.TrackID{"2", "2", "1"} {
		state, _ = Reduce(state, TrackQueued{TrackID: id})
	}
	started, commands := Reduce(state, PlayPausePressed{})
	state = confirmPlayback(t, started, commands)
	if state.Player.Track.ID != "2" {
		t.Fatalf("Play from stopped opened %q instead of the queue", state.Player.Track.ID)
	}
	if !slices.Equal(state.Queue.TrackIDs, []music.TrackID{"1"}) {
		t.Fatalf("duplicate request remained: %v", state.Queue.TrackIDs)
	}
	state, _ = Reduce(state, TrackQueued{TrackID: "2"})
	for _, id := range []music.TrackID{"1", "2", "2"} {
		next, commands := Reduce(state, TrackFinished{})
		state = confirmPlayback(t, next, commands)
		if state.Player.Track.ID != id {
			t.Fatalf("queued/repeated track = %q, want %q", state.Player.Track.ID, id)
		}
	}
}

func TestQueuePrunesUnavailableTracksAndPreviousKeepsRequests(t *testing.T) {
	state := playbackState(4, false, RepeatAll)
	started, commands := Reduce(state, SelectPressed{})
	state = confirmPlayback(t, started, commands)
	for _, id := range []music.TrackID{"1", "2", "missing", ""} {
		state, _ = Reduce(state, TrackQueued{TrackID: id})
	}
	copy := state.clone()
	copy.Queue.TrackIDs[0] = "changed"
	if !slices.Equal(state.Queue.TrackIDs, []music.TrackID{"1", "2"}) {
		t.Fatalf("invalid IDs or aliased render snapshot: %v", state.Queue.TrackIDs)
	}
	state, _ = Reduce(state, LibraryLoaded{Tracks: []music.Track{{ID: "0"}, {ID: "2"}, {ID: "3"}}})
	previous, commands := Reduce(state, PreviousPressed{})
	state = confirmPlayback(t, previous, commands)
	if state.Player.Track.ID != "3" || !slices.Equal(state.Queue.TrackIDs, []music.TrackID{"2"}) {
		t.Fatalf("Previous consumed a queued request or refresh retained a missing track: %v", state.Queue.TrackIDs)
	}
	state.sleepExpired = true
	state, commands = Reduce(state, TrackFinished{})
	if len(commands) != 0 || !slices.Equal(state.Queue.TrackIDs, []music.TrackID{"2"}) {
		t.Fatal("sleep timer expiry consumed the pending queue")
	}
}
