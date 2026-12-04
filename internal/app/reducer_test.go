package app

import (
	"errors"
	"fmt"
	"image"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/music"
)

func TestScrollClampsSelection(t *testing.T) {
	for _, tc := range []struct {
		name   string
		screen Screen
		start  int
		delta  int
		want   int
	}{
		{"home moves down", ScreenHome, 0, 1, 1},
		{"home lower bound", ScreenHome, 0, -1, 0},
		{"home reaches settings", ScreenHome, 1, 1, 2},
		{"home upper bound", ScreenHome, 2, 1, 2},
		{"tracks move down", ScreenTracks, 0, 1, 1},
		{"tracks lower bound", ScreenTracks, 0, -3, 0},
		{"tracks upper bound", ScreenTracks, 1, 5, 1},
		{"empty tracks", ScreenTracks, 0, 1, 0},
		{"settings reaches equalizer", ScreenSettings, 0, 1, 1},
		{"settings lower bound", ScreenSettings, 0, -2, 0},
		{"settings upper bound", ScreenSettings, 1, 5, SettingsShuffle},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := AppState{
				Screen:     tc.screen,
				Navigation: NavigationState{HomeIndex: tc.start, TrackIndex: tc.start, SettingsIndex: tc.start},
			}
			if tc.name != "empty tracks" {
				state.Library.Tracks = []music.Track{{ID: "one"}, {ID: "two"}}
			}
			got, _ := Reduce(state, Scroll{Delta: tc.delta})
			selection := got.Navigation.HomeIndex
			if tc.screen == ScreenTracks {
				selection = got.Navigation.TrackIndex
			} else if tc.screen == ScreenSettings {
				selection = got.Navigation.SettingsIndex
			}
			if selection != tc.want {
				t.Fatalf("selection = %d, want %d", selection, tc.want)
			}
		})
	}
}

func TestTrackScrollKeepsViewportInPlaceWhenReversing(t *testing.T) {
	tracks := make([]music.Track, 8)
	for i := range tracks {
		tracks[i].ID = music.TrackID(fmt.Sprintf("track-%d", i))
	}
	state := AppState{
		Screen:  ScreenTracks,
		Library: LibraryState{Tracks: tracks},
	}

	state, _ = Reduce(state, Scroll{Delta: 7, VisibleRows: 3})
	if state.Navigation.TrackIndex != 7 || state.Navigation.TrackScrollOffset != 5 {
		t.Fatalf("at list end: selection=%d offset=%d, want 7 and 5",
			state.Navigation.TrackIndex, state.Navigation.TrackScrollOffset)
	}

	for _, want := range []struct {
		index  int
		offset int
	}{
		{6, 5},
		{5, 5},
		{4, 4},
	} {
		state, _ = Reduce(state, Scroll{Delta: -1, VisibleRows: 3})
		if state.Navigation.TrackIndex != want.index || state.Navigation.TrackScrollOffset != want.offset {
			t.Fatalf("after moving up: selection=%d offset=%d, want %d and %d",
				state.Navigation.TrackIndex, state.Navigation.TrackScrollOffset, want.index, want.offset)
		}
	}
}

func TestOpenNowPlayingRequiresCurrentTrack(t *testing.T) {
	for _, tc := range []struct {
		name     string
		hasTrack bool
		want     Screen
	}{
		{"opens current track", true, ScreenNowPlaying},
		{"no track", false, ScreenTracks},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := AppState{Screen: ScreenTracks, Player: PlayerState{HasTrack: tc.hasTrack}}
			got, commands := Reduce(state, OpenNowPlaying{})
			if got.Screen != tc.want || len(commands) != 0 {
				t.Fatalf("screen=%v commands=%v, want screen %v without commands", got.Screen, commands, tc.want)
			}
		})
	}
}

func TestTrackListTransportKeepsMiniPlayerOpen(t *testing.T) {
	tracks := []music.Track{{ID: "one"}, {ID: "two"}}
	state := AppState{
		Screen:     ScreenTracks,
		Library:    LibraryState{Tracks: tracks},
		Player:     PlayerState{Track: tracks[0], HasTrack: true, Status: StatusPlaying},
		Navigation: NavigationState{TrackIndex: 0},
	}
	for _, event := range []Event{NextPressed{}, PreviousPressed{}} {
		got, commands := Reduce(state, event)
		if got.Screen != ScreenTracks || got.Player.Status != StatusStarting || len(commands) != 1 {
			t.Fatalf("%T changed mini-player screen or did not start a track: state=%+v commands=%v", event, got, commands)
		}
	}
}

func TestTrackArtworkLoadedOnlyForLibraryTracks(t *testing.T) {
	cover := image.NewRGBA(image.Rect(0, 0, 2, 2))
	state := AppState{Library: LibraryState{Tracks: []music.Track{{ID: "one"}}}}
	got, _ := Reduce(state, TrackArtworkLoaded{TrackID: "one", Artwork: cover})
	if got.Library.Artwork["one"] != cover || state.Library.Artwork != nil {
		t.Fatal("track artwork was not added to a copied library snapshot")
	}
	stale, _ := Reduce(state, TrackArtworkLoaded{TrackID: "removed", Artwork: cover})
	if len(stale.Library.Artwork) != 0 {
		t.Fatal("artwork for a removed track was retained")
	}
}

func TestVolumeClampsAndRequestsEffects(t *testing.T) {
	for _, tc := range []struct {
		name   string
		start  int
		delta  int
		want   int
		change bool
	}{
		{"increase", 50, 10, 60, true},
		{"upper bound", 95, 10, 100, true},
		{"lower bound", 5, -10, 0, true},
		{"already at bound", 100, 10, 100, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := AppState{Settings: SettingsState{Volume: tc.start}}
			got, commands := Reduce(state, VolumeChanged{Delta: tc.delta})
			if got.Settings.Volume != tc.want {
				t.Fatalf("volume = %d, want %d", got.Settings.Volume, tc.want)
			}
			if tc.change && len(commands) != 2 {
				t.Fatalf("got %d commands, want set volume and save settings", len(commands))
			}
			if !tc.change && len(commands) != 0 {
				t.Fatalf("got %d commands at bound, want none", len(commands))
			}
		})
	}
}

func TestSettingsLoaded(t *testing.T) {
	for _, tc := range []struct{ volume, want int }{
		{-10, 0}, {0, 0}, {65, 65}, {110, 100},
	} {
		settings := DefaultSettings()
		settings.Volume = tc.volume
		got, commands := Reduce(AppState{Settings: DefaultSettings()}, SettingsLoaded{Settings: settings})
		want := settings
		want.Volume = tc.want
		if got.Settings != want || len(commands) != 0 {
			t.Fatalf("loaded %d: settings=%+v, commands=%v; want %+v and no commands", tc.volume, got.Settings, commands, want)
		}
	}
}

func TestPlaybackEvents(t *testing.T) {
	track := music.Track{ID: "digital-love", Title: "Digital Love"}
	state, _ := Reduce(AppState{}, PlaybackStarted{Track: track})
	if !state.Player.HasTrack || state.Player.Track.ID != track.ID || state.Player.Status != StatusPlaying {
		t.Fatalf("playback start state = %+v", state.Player)
	}
	state, _ = Reduce(state, PlaybackPaused{})
	if state.Player.Status != StatusPaused {
		t.Fatalf("status after pause = %v", state.Player.Status)
	}
	state, _ = Reduce(state, PlaybackResumed{})
	if state.Player.Status != StatusPlaying {
		t.Fatalf("status after resume = %v", state.Player.Status)
	}
}

func TestAudioOutputLossPreservesPlaybackState(t *testing.T) {
	track := music.Track{ID: "digital-love", Title: "Digital Love"}
	state := AppState{
		Error: "existing application error",
		Player: PlayerState{
			Track:    track,
			HasTrack: true,
			Status:   StatusPaused,
			Position: 42 * time.Second,
		},
	}

	lost, commands := Reduce(state, AudioOutputLost{Err: errors.New("device disconnected")})
	if len(commands) != 0 {
		t.Fatalf("output loss commands = %#v, want none", commands)
	}
	if lost.Player.OutputError != "device disconnected" {
		t.Fatalf("output error = %q, want device disconnected", lost.Player.OutputError)
	}
	if lost.Player.Track != state.Player.Track || lost.Player.HasTrack != state.Player.HasTrack ||
		lost.Player.Status != state.Player.Status || lost.Player.Position != state.Player.Position ||
		lost.Error != state.Error {
		t.Fatalf("output loss changed unrelated state: got %+v, want %+v", lost, state)
	}

	restored, commands := Reduce(lost, AudioOutputRestored{})
	if len(commands) != 0 {
		t.Fatalf("output restoration commands = %#v, want none", commands)
	}
	if restored.Player.OutputError != "" {
		t.Fatalf("restored output error = %q, want empty", restored.Player.OutputError)
	}
	if restored.Player.Track != state.Player.Track || restored.Player.HasTrack != state.Player.HasTrack ||
		restored.Player.Status != state.Player.Status || restored.Player.Position != state.Player.Position ||
		restored.Error != state.Error {
		t.Fatalf("output restoration changed unrelated state: got %+v, want %+v", restored, state)
	}
}

func TestSeekInputsRequestRelativeSeek(t *testing.T) {
	for _, playback := range []struct {
		name   string
		status PlaybackStatus
	}{
		{name: "playing", status: StatusPlaying},
		{name: "paused", status: StatusPaused},
	} {
		for _, tc := range []struct {
			name  string
			event Event
			delta time.Duration
		}{
			{name: "keyboard forward", event: SeekBy{Delta: SeekStep}, delta: SeekStep},
			{name: "keyboard backward", event: SeekBy{Delta: -SeekStep}, delta: -SeekStep},
		} {
			t.Run(tc.name+"/"+playback.name, func(t *testing.T) {
				state := AppState{
					Screen: ScreenNowPlaying,
					Player: PlayerState{HasTrack: true, Status: playback.status},
				}
				got, commands := Reduce(state, tc.event)
				if len(commands) != 1 {
					t.Fatalf("commands = %#v, want one seek command", commands)
				}
				seek, ok := commands[0].(seekPlayback)
				if !ok || seek.delta != tc.delta {
					t.Fatalf("command = %#v, want seek by %s", commands[0], tc.delta)
				}
				if got.Player.Position != state.Player.Position || got.Screen != state.Screen {
					t.Fatalf("seek input directly changed playback state: %+v", got)
				}
			})
		}
	}
}

func TestSeekIgnoredWithoutActiveTrack(t *testing.T) {
	for _, state := range []AppState{
		{Screen: ScreenNowPlaying},
		{Player: PlayerState{HasTrack: true, Status: StatusStarting}},
		{Player: PlayerState{HasTrack: true, Status: StatusStopped}},
	} {
		for _, event := range []Event{SeekBy{Delta: SeekStep}, SeekBy{}, Scroll{Delta: 1}} {
			_, commands := Reduce(state, event)
			if len(commands) != 0 {
				t.Fatalf("state %+v event %#v produced commands %#v, want none", state, event, commands)
			}
		}
	}
}

func TestScrollInNowPlayingDoesNotSeek(t *testing.T) {
	state := AppState{
		Screen: ScreenNowPlaying,
		Player: PlayerState{HasTrack: true, Status: StatusPlaying},
	}
	got, commands := Reduce(state, Scroll{Delta: 1})
	if len(commands) != 0 {
		t.Fatalf("Scroll produced commands %#v, want none", commands)
	}
	if got.Player.Position != state.Player.Position {
		t.Fatalf("Scroll changed position from %s to %s", state.Player.Position, got.Player.Position)
	}
}

func TestLibraryLoadedCopiesTracks(t *testing.T) {
	tracks := []music.Track{{ID: "one", Title: "One"}}
	state, _ := Reduce(AppState{Error: "old failure"}, LibraryLoaded{Tracks: tracks})
	tracks[0].Title = "Changed outside App"
	if len(state.Library.Tracks) != 1 || state.Library.Tracks[0].Title != "One" || state.Error != "" {
		t.Fatalf("library state = %+v", state.Library)
	}
}

func TestHomeTracksBack(t *testing.T) {
	state, _ := Reduce(AppState{Screen: ScreenHome}, SelectPressed{})
	if state.Screen != ScreenTracks {
		t.Fatalf("select from home led to %v", state.Screen)
	}
	state, _ = Reduce(state, BackPressed{})
	if state.Screen != ScreenHome {
		t.Fatalf("back led to %v", state.Screen)
	}
}

func TestHomeSettingsDoesNotRefresh(t *testing.T) {
	state := AppState{
		Screen:     ScreenHome,
		Navigation: NavigationState{HomeIndex: 2},
	}
	got, commands := Reduce(state, SelectPressed{})
	if got.Screen != ScreenSettings {
		t.Fatalf("select from home led to %v, want settings", got.Screen)
	}
	if len(commands) != 0 {
		t.Fatalf("entering settings changed commands: state=%+v commands=%v", got, commands)
	}
}

func TestSelectingTrackRequestsPlayback(t *testing.T) {
	track := music.Track{ID: "one", Title: "One"}
	state := AppState{Screen: ScreenTracks, Library: LibraryState{Tracks: []music.Track{track}}}
	got, commands := Reduce(state, SelectPressed{})
	if got.Screen != ScreenNowPlaying || got.Player.Status != StatusStarting {
		t.Fatalf("selected track state = %+v", got)
	}
	if len(commands) != 1 {
		t.Fatalf("got %d commands, want one", len(commands))
	}
	play, ok := commands[0].(playTrack)
	if !ok || play.track.ID != track.ID {
		t.Fatalf("command = %#v, want play track", commands[0])
	}
}

func TestLibraryFailureIsVisible(t *testing.T) {
	state, _ := Reduce(AppState{}, LibraryLoadFailed{Err: errors.New("sample error")})
	if state.Error != "sample error" {
		t.Fatalf("error = %q", state.Error)
	}
}

func TestSelectingUpdateLibraryRequestsRefresh(t *testing.T) {
	state := AppState{
		Screen:     ScreenSettings,
		Navigation: NavigationState{SettingsIndex: 0},
		Library:    LibraryState{Tracks: []music.Track{{ID: "old"}}},
		Error:      "previous failure",
	}
	got, commands := Reduce(state, SelectPressed{})
	if got.Error != "" || got.Screen != ScreenSettings || len(got.Library.Tracks) != 1 || !got.Library.Refreshing {
		t.Fatalf("refresh request state = %+v", got)
	}
	if len(commands) != 1 {
		t.Fatalf("commands = %v, want one refresh command", commands)
	}
	if _, ok := commands[0].(refreshLibrary); !ok {
		t.Fatalf("command = %#v, want library refresh", commands[0])
	}
	duplicate, commands := Reduce(got, SelectPressed{})
	if !duplicate.Library.Refreshing || len(commands) != 0 {
		t.Fatalf("duplicate refresh request = %+v, commands=%v", duplicate.Library, commands)
	}
}

func TestSettingsNavigationSelectsAndCyclesEqualizer(t *testing.T) {
	state := AppState{Screen: ScreenSettings}
	state, _ = Reduce(state, Scroll{Delta: 1})
	if state.Navigation.SettingsIndex != 1 {
		t.Fatalf("settings index = %d, want equalizer at 1", state.Navigation.SettingsIndex)
	}
	state, commands := Reduce(state, SelectPressed{})
	if state.Settings.Equalizer != EqualizerBassBoost {
		t.Fatalf("selected equalizer = %q, want Bass boost", state.Settings.Equalizer)
	}
	if len(commands) != 2 {
		t.Fatalf("commands = %#v, want set equalizer and save settings", commands)
	}
	if _, ok := commands[0].(setEqualizer); !ok {
		t.Fatalf("first command = %#v, want set equalizer", commands[0])
	}
	state, _ = Reduce(state, Scroll{Delta: -1})
	if state.Navigation.SettingsIndex != 0 {
		t.Fatalf("settings index after moving back = %d, want Update Library at 0", state.Navigation.SettingsIndex)
	}
}

func TestLibraryRefreshResults(t *testing.T) {
	oldTrack := music.Track{ID: "old", Title: "Old"}
	state := AppState{
		Library:    LibraryState{Tracks: []music.Track{oldTrack, {ID: "second"}}, Refreshing: true},
		Navigation: NavigationState{TrackIndex: 1},
		Player:     PlayerState{Track: oldTrack, HasTrack: true, Status: StatusPlaying},
	}
	failed, _ := Reduce(state, LibraryLoadFailed{Err: errors.New("scan failed")})
	if len(failed.Library.Tracks) != 2 || failed.Error != "scan failed" || failed.Navigation.TrackIndex != 1 || failed.Library.Refreshing {
		t.Fatalf("failed refresh state = %+v", failed)
	}

	loaded, _ := Reduce(failed, LibraryLoaded{Tracks: []music.Track{{ID: "new"}}})
	if loaded.Error != "" || len(loaded.Library.Tracks) != 1 || loaded.Library.Tracks[0].ID != "new" || loaded.Navigation.TrackIndex != 0 {
		t.Fatalf("successful refresh state = %+v", loaded)
	}
	if loaded.Player != state.Player {
		t.Fatalf("refresh changed current playback: %+v", loaded.Player)
	}
	loaded, _ = Reduce(loaded, LibraryLoaded{})
	if len(loaded.Library.Tracks) != 0 || loaded.Navigation.TrackIndex != 0 {
		t.Fatalf("empty refresh state = %+v", loaded)
	}
}

func TestRefreshSuccessPreservesConcurrentPlaybackError(t *testing.T) {
	state := AppState{Library: LibraryState{Refreshing: true}}
	state, _ = Reduce(state, PlaybackError{Err: errors.New("decoder failed")})
	state, _ = Reduce(state, LibraryLoaded{Tracks: []music.Track{{ID: "new"}}})
	if state.Library.Refreshing || len(state.Library.Tracks) != 1 || state.Error != "decoder failed" {
		t.Fatalf("refresh replaced unrelated playback error: %+v", state)
	}
}

func TestRefreshPreservesSelectedTrackWhenRowsShift(t *testing.T) {
	state := AppState{
		Screen:     ScreenTracks,
		Navigation: NavigationState{TrackIndex: 1},
		Library:    LibraryState{Tracks: []music.Track{{ID: "a"}, {ID: "b"}}, Refreshing: true},
	}
	state, _ = Reduce(state, LibraryLoaded{Tracks: []music.Track{{ID: "new"}, {ID: "a"}, {ID: "b"}}})
	if state.Navigation.TrackIndex != 2 || state.Library.Tracks[state.Navigation.TrackIndex].ID != "b" {
		t.Fatalf("refresh moved selection to another track: %+v", state)
	}
}

func TestStaleProgressDoesNotOverwriteSavedTrack(t *testing.T) {
	track := music.Track{ID: "current", Duration: time.Minute}
	state, _ := Reduce(AppState{}, PlaybackStarted{Track: track})
	state, _ = Reduce(state, PlaybackPositionChanged{TrackID: track.ID, Position: 10 * time.Second})
	state, _ = Reduce(state, PlaybackPositionChanged{TrackID: "old", Position: 50 * time.Second})
	if state.Settings.LastTrackID != track.ID || state.Settings.LastPosition != 10*time.Second || state.Player.Position != 10*time.Second {
		t.Fatalf("stale progress overwrote current track: %+v", state)
	}
	state, _ = Reduce(state, TrackFinished{})
	if state.Settings.LastPosition != 0 {
		t.Fatalf("completed track should restore from its start: %+v", state.Settings)
	}
}

func TestContinueListeningHomeAction(t *testing.T) {
	track := music.Track{ID: "saved", Duration: time.Minute}
	state, _ := Reduce(AppState{Library: LibraryState{Tracks: []music.Track{track}}}, PlaybackRestored{Track: track, Position: 15 * time.Second})
	if state.Screen != ScreenHome || state.Navigation.HomeIndex != HomeContinueListening || !state.CanContinueListening() {
		t.Fatalf("restore did not select Continue listening: %+v", state)
	}
	for _, event := range []Event{SelectPressed{}, ItemActivated{Screen: ScreenHome, Index: HomeContinueListening, TrackID: track.ID}} {
		got, commands := Reduce(state, event)
		if got.Screen != ScreenNowPlaying || got.Player.Position != state.Player.Position || len(commands) != 1 {
			t.Fatalf("continue: state=%+v commands=%+v", got, commands)
		}
		if _, ok := commands[0].(resumePlayback); !ok {
			t.Fatalf("continue should resume existing decoder, got %T", commands[0])
		}
	}
	removed, _ := Reduce(state, LibraryLoaded{})
	if removed.CanContinueListening() || removed.HomeItemCount() != 3 || removed.Navigation.HomeIndex > 2 {
		t.Fatalf("removed track still offered: %+v", removed)
	}
	got, commands := Reduce(removed, ItemActivated{Screen: ScreenHome, Index: HomeContinueListening, TrackID: track.ID})
	if got.Screen != ScreenHome || len(commands) != 0 {
		t.Fatalf("stale click resumed removed track: %+v %v", got, commands)
	}
	got, commands = Reduce(state, ItemActivated{Screen: ScreenHome, Index: HomeContinueListening, TrackID: "other"})
	if got.Screen != ScreenHome || len(commands) != 0 {
		t.Fatalf("stale click resumed wrong track: %+v %v", got, commands)
	}
}
