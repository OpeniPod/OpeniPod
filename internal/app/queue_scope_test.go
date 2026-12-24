package app

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/OpeniPod/OpeniPod/internal/music"
)

func queuedCollection(t *testing.T, source PlaybackSource, shuffle bool, repeat RepeatMode) AppState {
	t.Helper()
	settings := SettingsState{Volume: 50, Shuffle: shuffle, Repeat: repeat}
	if source == PlaybackAlbum {
		return startAlbumPlayback(t, browseLibrary(), settings, 0)
	}
	s := loadedBrowseState(browseLibrary())
	s.Settings = settings
	for _, id := range []music.TrackID{"a-3", "a-1", "a-2"} {
		s, _ = Reduce(s, TrackLikeChanged{TrackID: id, Liked: true})
	}
	s, commands := Reduce(s, PlayLikes{TrackID: "a-1"})
	return confirmPlayback(t, s, commands)
}

func TestExplicitQueueReturnsToSavedCollectionCursor(t *testing.T) {
	for _, source := range []PlaybackSource{PlaybackAlbum, PlaybackLikes} {
		for _, shuffle := range []bool{false, true} {
			for _, manual := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/shuffle=%t/manual=%t", source, shuffle, manual), func(t *testing.T) {
					s := queuedCollection(t, source, shuffle, RepeatAll)
					var advance Event = TrackFinished{}
					if manual {
						advance = NextPressed{}
					}
					normal, commands := Reduce(s, advance)
					normal = confirmPlayback(t, normal, commands)
					s.Screen = ScreenQueue
					for _, id := range []music.TrackID{"b-1", "a-other", "b-1"} {
						s, _ = Reduce(s, TrackQueued{TrackID: id})
					}
					original := s.clone()
					entries := s.QueueEntries()
					if !reflect.DeepEqual(s.clone(), original) || len(entries) < 3 {
						t.Fatalf("preview consumed requests or lost next entry: %+v", entries)
					}
					for i, id := range []music.TrackID{"b-1", "a-other", normal.Player.Track.ID} {
						if entries[i].Track.ID != id || entries[i].Manual != (i < 2) {
							t.Fatalf("entry %d = %+v, want %s", i, entries[i], id)
						}
						s, commands = Reduce(s, advance)
						s = confirmPlayback(t, s, commands)
						if s.Player.Track.ID != id || s.PlaybackSource != source || s.Screen != ScreenQueue {
							t.Fatalf("step %d played %q from %q on screen %d", i, s.Player.Track.ID, s.PlaybackSource, s.Screen)
						}
						if i < 2 && s.Settings.LastPlaybackSource == PlaybackLikes {
							t.Fatal("an outside request must not be persisted as a favorite")
						}
					}
					if s.Queue.playing || !slices.Equal(s.playbackOrder, normal.playbackOrder) {
						t.Fatal("manual requests changed the automatic pass")
					}
				})
			}
		}
	}
}

func TestQueuedOutsideTrackResumesAndRepeatOneReturnsToSource(t *testing.T) {
	for _, source := range []PlaybackSource{PlaybackAlbum, PlaybackLikes} {
		s := queuedCollection(t, source, false, RepeatOne)
		anchor := s.Player.Track.ID
		s, _ = Reduce(s, TrackQueued{TrackID: "b-1"})
		s, commands := Reduce(s, TrackFinished{})
		s = confirmPlayback(t, s, commands)
		s.Player.Status = StatusPaused
		if !s.CanContinueListening() {
			t.Fatal("cannot resume paused explicit request")
		}
		resuming, commands := Reduce(s, PlayPausePressed{})
		if !resuming.resumePending || len(commands) != 1 || resuming.Player.Track.ID != "b-1" {
			t.Fatalf("Play skipped queued song in %s", source)
		}
		s.Player.Status = StatusPlaying
		for _, event := range []Event{PreviousPressed{}, TrackFinished{}} {
			next, commands := Reduce(s, event)
			next = confirmPlayback(t, next, commands)
			if next.Player.Track.ID != anchor || next.Queue.playing {
				t.Fatalf("%T returned to %s, expected %s", event, next.Player.Track.ID, anchor)
			}
		}
	}
}

func TestQueueBrowseAndRefreshPreserveUpcomingSource(t *testing.T) {
	s := queuedCollection(t, PlaybackAlbum, false, RepeatOff)
	s.TrackOptions = TrackOptionsMenu
	s, _ = Reduce(s, TrackQueued{TrackID: "b-1"})
	if s.TrackOptions != TrackOptionsClosed {
		t.Fatal("queue action left popup open")
	}
	s, _ = Reduce(s, TrackQueued{TrackID: "a-other"})
	s = selectHomeBrowse(s, HomeQueue)
	if s.Screen != ScreenQueue || s.PlaybackSource != PlaybackAlbum {
		t.Fatal("opening Queue changed the source or opened the wrong screen")
	}
	s, _ = Reduce(s, Scroll{Delta: 100})
	if s.Navigation.QueueIndex != len(s.QueueEntries())-1 {
		t.Fatal("Queue did not clamp scrolling")
	}
	s, commands := Reduce(s, NextPressed{})
	s = confirmPlayback(t, s, commands)
	s, _ = Reduce(s, LibraryLoaded{Tracks: browseLibrary()[:3]})
	if len(s.Queue.TrackIDs) != 0 {
		t.Fatal("kept removed song")
	}
	s, commands = Reduce(s, TrackFinished{})
	s = confirmPlayback(t, s, commands)
	if s.Player.Track.ID != "a-2" || s.PlaybackSource != PlaybackAlbum {
		t.Fatal("refresh lost the saved album position")
	}
}

func TestQueueManualRequestDoesNotDuplicateAutomaticChoice(t *testing.T) {
	s := queuedCollection(t, PlaybackAlbum, false, RepeatOff)
	s, _ = Reduce(s, TrackQueued{TrackID: "a-2"})
	entries := s.QueueEntries()
	if len(entries) != 2 || entries[0].Track.ID != "a-2" || !entries[0].Manual ||
		entries[1].Track.ID != "a-3" || entries[1].Manual {
		t.Fatalf("unexpected preview: %+v", entries)
	}
	s, commands := Reduce(s, NextPressed{})
	s = confirmPlayback(t, s, commands)
	s, commands = Reduce(s, TrackFinished{})
	s = confirmPlayback(t, s, commands)
	if s.Player.Track.ID != "a-3" {
		t.Fatal("automatic order replayed the manual choice")
	}
}

func TestQueueScrollUsesVisibleIndexAfterPlaybackShortensList(t *testing.T) {
	s := queuedCollection(t, PlaybackAlbum, false, RepeatOff)
	s.Screen = ScreenQueue
	s.Navigation.QueueIndex = 99
	if got := len(s.QueueEntries()); got != 2 {
		t.Fatalf("expected two automatic choices, got %d", got)
	}
	s, _ = Reduce(s, Scroll{Delta: -1})
	if s.Navigation.QueueIndex != 0 {
		t.Fatalf("first scroll from the last visible row stopped at %d", s.Navigation.QueueIndex)
	}
}

func TestQueuePlayedIDsStayPrivateToTheSnapshot(t *testing.T) {
	s := queuedCollection(t, PlaybackAlbum, true, RepeatOff)
	for _, id := range []music.TrackID{"a-2", "b-1"} {
		s, _ = Reduce(s, TrackQueued{TrackID: id})
	}
	s, commands := Reduce(s, NextPressed{})
	s = confirmPlayback(t, s, commands)
	if !s.Queue.played["a-2"] {
		t.Fatal("first request was not recorded")
	}
	_ = s.QueueEntries()
	next, _ := Reduce(s, NextPressed{})
	if s.Queue.played["b-1"] || !next.Queue.played["b-1"] {
		t.Fatal("preview or advancing modified a previous snapshot")
	}
	rendered := next.clone()
	delete(rendered.Queue.played, "a-2")
	after, _ := Reduce(next, LibraryLoaded{Tracks: browseLibrary()[:3]})
	if !next.Queue.played["a-2"] || !next.Queue.played["b-1"] || after.Queue.played["b-1"] {
		t.Fatal("refresh or rendering mutated an earlier snapshot")
	}
}

func BenchmarkQueueWholeLibrary(b *testing.B) {
	for _, shuffle := range []bool{false, true} {
		b.Run(fmt.Sprintf("shuffle=%v", shuffle), func(b *testing.B) {
			s := playbackState(12000, shuffle, RepeatOff)
			s.Player.HasTrack = true
			s.Player.Track = s.Library.Tracks[0]
			s = rebuildOrder(s, s.Player.Track.ID, "")
			for _, track := range s.Library.Tracks[1:] {
				s.Queue.TrackIDs = append(s.Queue.TrackIDs, track.ID)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if got := len(s.QueueEntries()); got != len(s.Queue.TrackIDs) {
					b.Fatalf("preview contains repeated automatic choices: %d", got)
				}
			}
		})
	}
}

func TestQueueResumesAtRemovedFavorite(t *testing.T) {
	for _, shuffle := range []bool{false, true} {
		for _, during := range []bool{false, true} {
			for _, repeat := range []RepeatMode{RepeatOff, RepeatOne} {
				t.Run(fmt.Sprintf("shuffle=%t/during=%t/repeat=%s", shuffle, during, repeat), func(t *testing.T) {
					checkQueueAfterRemoval(t, shuffle, during, repeat)
				})
			}
		}
	}
}

func checkQueueAfterRemoval(t *testing.T, shuffle, during bool, repeat RepeatMode) {
	s := playbackState(5, shuffle, repeat)
	s.Settings.LikedTrackIDs = []music.TrackID{"0", "1", "2", "3"}
	s, commands := Reduce(s, PlayLikes{TrackID: "1"})
	s = confirmPlayback(t, s, commands)
	var prev, next music.TrackID = "0", "2"
	if shuffle {
		s.playbackOrder = []music.TrackID{"2", "1", "0", "3"}
		prev, next = next, prev
	}
	if !during {
		s, _ = Reduce(s, TrackLikeChanged{TrackID: "1"})
	}
	s, _ = Reduce(s, TrackQueued{TrackID: "4"})
	s, commands = Reduce(s, NextPressed{})
	s = confirmPlayback(t, s, commands)
	s, _ = Reduce(s, TrackQueued{TrackID: "4"})
	if during {
		s, _ = Reduce(s, TrackLikeChanged{TrackID: "1"})
	}
	if s.Player.Track.ID != "4" {
		t.Fatalf("first request played %q, want 4", s.Player.Track.ID)
	}
	before := s.clone()
	entries := s.QueueEntries()
	if !reflect.DeepEqual(s, before) {
		t.Fatal("preview mutated playback")
	}
	if len(entries) < 2 || !entries[0].Manual || entries[0].Track.ID != "4" ||
		entries[1].Manual || entries[1].Track.ID != next {
		t.Errorf("preview = %+v, want request 4 followed by %s", entries, next)
	}
	back, commands := Reduce(s, PreviousPressed{})
	back = confirmPlayback(t, back, commands)
	if back.Player.Track.ID != prev || !slices.Equal(back.Queue.TrackIDs, []music.TrackID{"4"}) {
		t.Errorf("Previous played %q, pending %v, want %q with 4 pending", back.Player.Track.ID, back.Queue.TrackIDs, prev)
	}
	for _, want := range []music.TrackID{"4", next} {
		s, commands = Reduce(s, TrackFinished{})
		s = confirmPlayback(t, s, commands)
		if s.Player.Track.ID != want {
			t.Fatalf("played %q, want %q", s.Player.Track.ID, want)
		}
	}
}

func TestQueueStopsAfterRemovedFinalFavorite(t *testing.T) {
	for _, shuffle := range []bool{false, true} {
		s := playbackState(4, shuffle, RepeatOff)
		s.Settings.LikedTrackIDs = []music.TrackID{"0", "1", "2"}
		s, commands := Reduce(s, PlayLikes{TrackID: "2"})
		s = confirmPlayback(t, s, commands)
		if shuffle {
			s.playbackOrder = []music.TrackID{"1", "0", "2"}
		}
		s, _ = Reduce(s, TrackQueued{TrackID: "3"})
		s, _ = Reduce(s, TrackLikeChanged{TrackID: "2"})
		if entries := s.QueueEntries(); len(entries) != 1 || entries[0].Track.ID != "3" {
			t.Errorf("shuffle=%t: preview wrapped past last favorite: %+v", shuffle, entries)
		}
		s, commands = Reduce(s, TrackFinished{})
		s = confirmPlayback(t, s, commands)
		s, commands = Reduce(s, TrackFinished{})
		if len(commands) != 0 || s.Player.Status != StatusStopped || s.Player.Track.ID != "3" {
			t.Errorf("shuffle=%t: playback did not stop after the request", shuffle)
		}
	}
}
