package app

import (
	"fmt"
	"slices"
	"testing"

	"github.com/OpeniPod/OpeniPod/internal/music"
)

func TestTrackLikesUseStableIDsAndKeepSnapshotsIndependent(t *testing.T) {
	state := playbackState(4, false, RepeatOff)
	add := TrackLikeChanged{TrackID: "2", Liked: true}
	liked, commands := Reduce(state, add)
	if !liked.IsLiked("2") || state.IsLiked("2") || len(commands) != 1 {
		t.Fatalf("adding a like produced membership %v and commands %v", liked.Settings.LikedTrackIDs, commands)
	}
	for _, event := range []Event{add, TrackLikeChanged{TrackID: "missing", Liked: true}, TrackLikeChanged{Liked: true}} {
		next, commands := Reduce(liked, event)
		if !next.Settings.Equal(liked.Settings) || len(commands) != 0 {
			t.Fatalf("unexpected change for %v: settings=%+v commands=%v", event, next.Settings, commands)
		}
	}
	changed, _ := Reduce(liked, LibraryLoaded{Tracks: []music.Track{{ID: "1"}}})
	if !changed.IsLiked("2") || len(changed.LikedTracks()) != 0 {
		t.Fatal("refresh lost saved membership or exposed an unavailable track")
	}
	removed, commands := Reduce(changed, TrackLikeChanged{TrackID: "2"})
	if removed.IsLiked("2") || !changed.IsLiked("2") || len(commands) != 1 {
		t.Fatalf("removing an unavailable like produced %v, %v", removed.Settings.LikedTrackIDs, commands)
	}
}

func TestLikesPlaybackKeepsManualAndAutomaticNavigationInCategory(t *testing.T) {
	for _, shuffle := range []bool{false, true} {
		for _, mode := range []RepeatMode{RepeatOff, RepeatAll, RepeatOne} {
			t.Run(fmt.Sprintf("shuffle=%t/repeat=%s", shuffle, mode), func(t *testing.T) {
				state := playbackState(5, shuffle, mode)
				for _, id := range []music.TrackID{"1", "3"} {
					state, _ = Reduce(state, TrackLikeChanged{TrackID: id, Liked: true})
				}
				started, commands := Reduce(state, PlayLikes{TrackID: "1"})
				state = confirmPlayback(t, started, commands)
				if state.PlaybackSource != PlaybackLikes || state.Settings.LastPlaybackSource != PlaybackLikes {
					t.Fatalf("playback source was not set or saved: %+v", state)
				}
				play := func(event Event, want music.TrackID) {
					t.Helper()
					next, commands := Reduce(state, event)
					state = confirmPlayback(t, next, commands)
					if state.Player.Track.ID != want {
						t.Fatalf("%T played %q, want %q", event, state.Player.Track.ID, want)
					}
				}
				play(NextPressed{}, "3")
				play(PreviousPressed{}, "1")
				if mode == RepeatOne {
					play(TrackFinished{}, "1")
					return
				}
				play(TrackFinished{}, "3")
				if mode == RepeatAll {
					play(TrackFinished{}, "1")
					return
				}
				state, commands = Reduce(state, TrackFinished{})
				if state.Player.Status != StatusStopped || len(commands) != 0 {
					t.Fatalf("RepeatOff did not end the Likes pass: %v", commands)
				}
			})
		}
	}
}

func TestLikesPlaybackHandlesRemovedTracksAndCanReturnToLibrary(t *testing.T) {
	state := playbackState(5, true, RepeatOne)
	for _, id := range []music.TrackID{"1", "3"} {
		state, _ = Reduce(state, TrackLikeChanged{TrackID: id, Liked: true})
	}
	started, commands := Reduce(state, PlayLikes{TrackID: "1"})
	state = confirmPlayback(t, started, commands)
	state, commands = Reduce(state, TrackLikeChanged{TrackID: "1"})
	if len(commands) != 1 || state.Player.Track.ID != "1" || state.Player.Status != StatusPlaying ||
		!slices.Equal(state.playbackOrder, []music.TrackID{"3"}) {
		t.Fatal("removing the current like interrupted playback or retained it in the queue")
	}
	started, commands = Reduce(state, TrackFinished{})
	state = confirmPlayback(t, started, commands)
	if state.Player.Track.ID != "3" {
		t.Fatalf("RepeatOne replayed a removed like: %q", state.Player.Track.ID)
	}
	state, _ = Reduce(state, TrackLikeChanged{TrackID: "3"})
	for _, event := range []Event{PlayLikes{}, PlayLikes{TrackID: "2"}, NextPressed{}, PreviousPressed{}, TrackFinished{}, PlayPausePressed{}} {
		state, commands = Reduce(state, event)
		if len(commands) != 0 || state.PlaybackSource != PlaybackLikes {
			t.Fatalf("empty Likes reacted to %T with %v", event, commands)
		}
	}
	state.Screen = ScreenTracks
	state.Navigation.TrackIndex = 2
	started, commands = Reduce(state, SelectPressed{})
	state = confirmPlayback(t, started, commands)
	if state.PlaybackSource != PlaybackLibrary || state.Player.Track.ID != "2" ||
		len(state.playbackOrder) != len(state.Library.Tracks) {
		t.Fatal("selecting a library track did not leave the Likes queue")
	}
}

func TestAddingLikeKeepsTheCurrentShufflePass(t *testing.T) {
	state := playbackState(5, true, RepeatOff)
	for _, id := range []music.TrackID{"1", "3"} {
		state, _ = Reduce(state, TrackLikeChanged{TrackID: id, Liked: true})
	}
	started, commands := Reduce(state, PlayLikes{TrackID: "1"})
	state = confirmPlayback(t, started, commands)
	changed, _ := Reduce(state, TrackLikeChanged{TrackID: "4", Liked: true})
	if !slices.Equal(changed.playbackOrder, []music.TrackID{"1", "3", "4"}) ||
		!slices.Equal(state.playbackOrder, []music.TrackID{"1", "3"}) {
		t.Fatal("liking a track reordered or mutated the active shuffle pass")
	}
}
