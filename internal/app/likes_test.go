package app

import (
	"fmt"
	"reflect"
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

func TestFavoritesNavigationActivationAndStaleIdentity(t *testing.T) {
	state := playbackState(4, false, RepeatOff)
	for _, id := range []music.TrackID{"1", "3"} {
		state, _ = Reduce(state, TrackLikeChanged{TrackID: id, Liked: true})
	}
	state.Screen = ScreenFavorites
	state, _ = Reduce(state, Scroll{Delta: 1})
	if state.Navigation.FavoriteIndex != 1 {
		t.Fatalf("Favorites selection = %d, want second liked track", state.Navigation.FavoriteIndex)
	}
	before := state
	stale, commands := Reduce(state, ItemActivated{Screen: ScreenFavorites, Index: 1, TrackID: "1"})
	if len(commands) != 0 || !reflect.DeepEqual(stale, before) {
		t.Fatalf("stale favorite activation changed state: %+v, %v", stale, commands)
	}
	started, commands := Reduce(state, ItemActivated{Screen: ScreenFavorites, Index: 1, TrackID: "3"})
	if started.Screen != ScreenNowPlaying || started.nowPlayingReturn != ScreenFavorites ||
		started.PlaybackSource != PlaybackLikes || started.Player.Track.ID != "3" || len(commands) != 1 {
		t.Fatalf("favorite activation did not start the selected like: %+v, %v", started, commands)
	}
	started = confirmPlayback(t, started, commands)
	started, commands = Reduce(started, NextPressed{})
	started = confirmPlayback(t, started, commands)
	if started.Player.Track.ID != "1" || started.PlaybackSource != PlaybackLikes {
		t.Fatalf("Next escaped the Likes collection: track=%q source=%q", started.Player.Track.ID, started.PlaybackSource)
	}
	started, _ = Reduce(started, BackPressed{})
	if started.Screen != ScreenFavorites {
		t.Fatalf("Back from Now Playing returned to %v, want Favorites", started.Screen)
	}
}

func TestFavoriteSelectionSurvivesRefreshAndClampsWhenRemoved(t *testing.T) {
	state := playbackState(4, false, RepeatOff)
	for _, id := range []music.TrackID{"1", "3"} {
		state, _ = Reduce(state, TrackLikeChanged{TrackID: id, Liked: true})
	}
	state.Screen = ScreenFavorites
	state.Navigation.FavoriteIndex = 1
	state, _ = Reduce(state, LibraryLoaded{Tracks: []music.Track{{ID: "3"}, {ID: "1"}, {ID: "0"}}})
	if state.Navigation.FavoriteIndex != 0 || state.LikedTracks()[0].ID != "3" {
		t.Fatalf("refresh lost the selected favorite: index=%d tracks=%v", state.Navigation.FavoriteIndex, state.LikedTracks())
	}
	state, _ = Reduce(state, LibraryLoaded{Tracks: []music.Track{{ID: "1"}, {ID: "0"}}})
	if !state.IsLiked("3") || len(state.LikedTracks()) != 1 ||
		state.Navigation.FavoriteIndex != 0 || state.LikedTracks()[0].ID != "1" {
		t.Fatalf("missing favorite was discarded or selection not clamped: index=%d likes=%v", state.Navigation.FavoriteIndex, state.LikedTracks())
	}
}

func TestLikeChangesFromNowPlayingCloseTrackOptions(t *testing.T) {
	state := playbackState(2, false, RepeatOff)
	state.Screen = ScreenNowPlaying
	state.Player = PlayerState{Track: music.Track{ID: "playing"}, HasTrack: true, Status: StatusPlaying}
	state.Library.Tracks = nil
	state.TrackOptions = TrackOptionsEqualizer
	state.SleepEditor = SleepEditorState{Open: true}
	changed, commands := Reduce(state, TrackLikeChanged{TrackID: "playing", Liked: true})
	if !changed.IsLiked("playing") || changed.TrackOptions != TrackOptionsClosed || changed.SleepEditor.Open || len(commands) != 1 {
		t.Fatalf("Now Playing like did not persist and close options: %+v, %v", changed, commands)
	}
	if state.IsLiked("playing") {
		t.Fatal("like mutation changed the incoming state")
	}
}

func TestLikedIDsNormalizeCloneAndSurviveMissingLibraryTracks(t *testing.T) {
	state, _ := Reduce(AppState{}, SettingsLoaded{Settings: SettingsState{
		Volume: 50, LastTrackID: "1", LastPlaybackSource: PlaybackLikes,
		LikedTrackIDs: []music.TrackID{"3", "", "1", "3"},
	}})
	if !slices.Equal(state.Settings.LikedTrackIDs, []music.TrackID{"1", "3"}) ||
		state.Settings.LastTrackID != "1" || state.Settings.LastPlaybackSource != PlaybackLikes {
		t.Fatalf("loaded Likes settings were not normalized safely: %+v", state.Settings)
	}
	cloned := state.clone()
	cloned.Settings.LikedTrackIDs[0] = "changed"
	if state.Settings.LikedTrackIDs[0] != "1" {
		t.Fatal("snapshot clone shares the persisted liked ID slice")
	}
	state, _ = Reduce(state, LibraryLoaded{Tracks: []music.Track{{ID: "1"}}})
	if !state.IsLiked("3") || len(state.LikedTracks()) != 1 || state.LikedTracks()[0].ID != "1" {
		t.Fatalf("temporary missing track changed saved likes: %+v, available=%v", state.Settings, state.LikedTracks())
	}
	state, _ = Reduce(state, PlaybackRestoreFailed{Err: fmt.Errorf("track is temporarily unavailable")})
	if !state.IsLiked("3") || !slices.Equal(state.Settings.LikedTrackIDs, []music.TrackID{"1", "3"}) ||
		state.Settings.LastTrackID != "" || state.PlaybackSource != PlaybackLibrary {
		t.Fatalf("failed restore damaged liked membership or retained an invalid source: %+v", state)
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

func TestRemovingCurrentFavoriteContinuesFromItsFormerPosition(t *testing.T) {
	for _, shuffle := range []bool{false, true} {
		t.Run(fmt.Sprintf("shuffle=%t", shuffle), func(t *testing.T) {
			state := playbackState(3, shuffle, RepeatOff)
			for _, id := range []music.TrackID{"0", "1", "2"} {
				state, _ = Reduce(state, TrackLikeChanged{TrackID: id, Liked: true})
			}
			started, commands := Reduce(state, PlayLikes{TrackID: "1"})
			state = confirmPlayback(t, started, commands)
			if shuffle {
				state.playbackOrder = []music.TrackID{"0", "1", "2"}
			}
			state, _ = Reduce(state, TrackLikeChanged{TrackID: "1"})

			for _, tc := range []struct {
				event Event
				want  music.TrackID
			}{{NextPressed{}, "2"}, {PreviousPressed{}, "0"}} {
				next, commands := Reduce(state, tc.event)
				next = confirmPlayback(t, next, commands)
				if next.Player.Track.ID != tc.want {
					t.Fatalf("%T after removing current favorite played %q, want %q", tc.event, next.Player.Track.ID, tc.want)
				}
			}

			next, commands := Reduce(state, TrackFinished{})
			next = confirmPlayback(t, next, commands)
			if next.Player.Track.ID != "2" {
				t.Fatalf("completion after removing current favorite played %q, want 2", next.Player.Track.ID)
			}
		})
	}
}

func TestRemovingCurrentFavoriteWithRepeatOneDoesNotReplayIt(t *testing.T) {
	for _, shuffle := range []bool{false, true} {
		t.Run(fmt.Sprintf("shuffle=%t", shuffle), func(t *testing.T) {
			state := playbackState(3, shuffle, RepeatOne)
			for _, id := range []music.TrackID{"0", "1", "2"} {
				state, _ = Reduce(state, TrackLikeChanged{TrackID: id, Liked: true})
			}
			started, commands := Reduce(state, PlayLikes{TrackID: "1"})
			state = confirmPlayback(t, started, commands)
			if shuffle {
				state.playbackOrder = []music.TrackID{"0", "1", "2"}
			}
			state, _ = Reduce(state, TrackLikeChanged{TrackID: "1"})
			next, commands := Reduce(state, TrackFinished{})
			next = confirmPlayback(t, next, commands)
			if next.Player.Track.ID != "2" {
				t.Fatalf("RepeatOne replayed a removed favorite or skipped ahead: got %q, want 2", next.Player.Track.ID)
			}
		})
	}
}

func TestShuffleGapMovesWhenEarlierFavoriteIsRemoved(t *testing.T) {
	state := playbackState(4, true, RepeatOff)
	for _, id := range []music.TrackID{"0", "1", "2", "3"} {
		state, _ = Reduce(state, TrackLikeChanged{TrackID: id, Liked: true})
	}
	started, commands := Reduce(state, PlayLikes{TrackID: "2"})
	state = confirmPlayback(t, started, commands)
	state.playbackOrder = []music.TrackID{"0", "1", "2", "3"}
	state, _ = Reduce(state, TrackLikeChanged{TrackID: "2"})
	state, _ = Reduce(state, TrackLikeChanged{TrackID: "0"})
	next, commands := Reduce(state, TrackFinished{})
	next = confirmPlayback(t, next, commands)
	if next.Player.Track.ID != "3" {
		t.Fatalf("completion used stale shuffle gap: got %q, want 3", next.Player.Track.ID)
	}
}

func TestRemovingFinalFavoriteRespectsPassEndAndRepeatAllWraps(t *testing.T) {
	for _, shuffle := range []bool{false, true} {
		for _, repeat := range []RepeatMode{RepeatOff, RepeatAll} {
			t.Run(fmt.Sprintf("shuffle=%t/repeat=%s", shuffle, repeat), func(t *testing.T) {
				state := playbackState(3, shuffle, repeat)
				for _, id := range []music.TrackID{"0", "1", "2"} {
					state, _ = Reduce(state, TrackLikeChanged{TrackID: id, Liked: true})
				}
				started, commands := Reduce(state, PlayLikes{TrackID: "2"})
				state = confirmPlayback(t, started, commands)
				if shuffle {
					state.playbackOrder = []music.TrackID{"0", "1", "2"}
				}
				state, _ = Reduce(state, TrackLikeChanged{TrackID: "2"})
				next, commands := Reduce(state, TrackFinished{})
				if repeat == RepeatOff {
					if next.Player.Status != StatusStopped || len(commands) != 0 {
						t.Fatalf("final removed favorite did not stop at pass end: %+v, %v", next.Player, commands)
					}
					return
				}
				next = confirmPlayback(t, next, commands)
				if (!shuffle && next.Player.Track.ID != "0") ||
					(shuffle && !slices.Contains([]music.TrackID{"0", "1"}, next.Player.Track.ID)) {
					t.Fatalf("RepeatAll did not wrap after final removed favorite: got %q", next.Player.Track.ID)
				}
			})
		}
	}
}

func TestManualNavigationWrapsFromRemovedFinalFavorite(t *testing.T) {
	for _, shuffle := range []bool{false, true} {
		t.Run(fmt.Sprintf("shuffle=%t", shuffle), func(t *testing.T) {
			state := playbackState(3, shuffle, RepeatOff)
			for _, id := range []music.TrackID{"0", "1", "2"} {
				state, _ = Reduce(state, TrackLikeChanged{TrackID: id, Liked: true})
			}
			started, commands := Reduce(state, PlayLikes{TrackID: "2"})
			state = confirmPlayback(t, started, commands)
			if shuffle {
				state.playbackOrder = []music.TrackID{"0", "1", "2"}
			}
			state, _ = Reduce(state, TrackLikeChanged{TrackID: "2"})

			for _, tc := range []struct {
				event Event
				want  music.TrackID
			}{{NextPressed{}, "0"}, {PreviousPressed{}, "1"}} {
				next, commands := Reduce(state, tc.event)
				next = confirmPlayback(t, next, commands)
				if next.Player.Track.ID != tc.want {
					t.Fatalf("%T after removing final favorite played %q, want %q", tc.event, next.Player.Track.ID, tc.want)
				}
			}
		})
	}
}

func TestRestoringCurrentFavoritePreservesShuffleOrder(t *testing.T) {
	s := playbackState(4, true, RepeatOff)
	for _, id := range []music.TrackID{"0", "1", "2"} {
		s, _ = Reduce(s, TrackLikeChanged{TrackID: id, Liked: true})
	}
	s, commands := Reduce(s, PlayLikes{TrackID: "1"})
	s = confirmPlayback(t, s, commands)
	s.playbackOrder = []music.TrackID{"0", "1", "2"}
	s, _ = Reduce(s, TrackLikeChanged{TrackID: "1"})
	s, _ = Reduce(s, TrackLikeChanged{TrackID: "3", Liked: true})
	s, _ = Reduce(s, TrackLikeChanged{TrackID: "1", Liked: true})
	if !slices.Equal(s.playbackOrder, []music.TrackID{"0", "1", "2", "3"}) {
		t.Fatalf("re-adding the current track moved it to the end of the pass: %v", s.playbackOrder)
	}
	s, commands = Reduce(s, TrackFinished{})
	s = confirmPlayback(t, s, commands)
	if s.Player.Track.ID != "2" {
		t.Fatalf("expected to continue after restored favorite, got %q", s.Player.Track.ID)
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
