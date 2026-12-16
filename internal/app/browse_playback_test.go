package app

import (
	"reflect"
	"slices"
	"testing"

	"github.com/OpeniPod/OpeniPod/internal/music"
)

func browseLibrary() []music.Track {
	return []music.Track{
		{ID: "a-3", Path: "a/3.mp3", Title: "Third", Artist: "Artist A", Album: "Album A", TrackNum: 3},
		{ID: "a-1", Path: "a/1.mp3", Title: "First", Artist: "Artist A", Album: "Album A", TrackNum: 1},
		{ID: "a-2", Path: "a/2.mp3", Title: "Second", Artist: "Artist A", Album: "Album A", TrackNum: 2},
		{ID: "a-other", Path: "a/other.mp3", Artist: "Artist A", Album: "Album B", TrackNum: 1},
		{ID: "b-1", Path: "b/1.mp3", Artist: "Artist B", Album: "Album A", TrackNum: 1},
	}
}

func loadedBrowseState(tracks []music.Track) AppState {
	state, _ := Reduce(AppState{Screen: ScreenHome, Settings: DefaultSettings()}, LibraryLoaded{Tracks: tracks})
	return state
}

func selectHomeBrowse(state AppState, index int) AppState {
	state.Screen = ScreenHome
	state.Navigation.HomeIndex = index
	state, _ = Reduce(state, SelectPressed{})
	return state
}

func activateArtist(t *testing.T, state AppState, key string) AppState {
	t.Helper()
	index := slices.IndexFunc(state.Browse.Artists, func(group ArtistGroup) bool { return group.Key == key })
	if index < 0 {
		t.Fatalf("artist key %q not found in %+v", key, state.Browse.Artists)
	}
	state, commands := Reduce(state, BrowseItemActivated{Screen: ScreenArtists, Index: index, ArtistKey: key})
	if len(commands) != 0 {
		t.Fatalf("opening artist requested commands: %v", commands)
	}
	return state
}

func activateAlbum(t *testing.T, state AppState, key AlbumKey) AppState {
	t.Helper()
	index := slices.IndexFunc(state.Browse.Albums, func(group AlbumGroup) bool { return group.Key == key })
	if index < 0 {
		t.Fatalf("album key %+v not found in %+v", key, state.Browse.Albums)
	}
	state, commands := Reduce(state, BrowseItemActivated{Screen: ScreenAlbums, Index: index, AlbumKey: key})
	if len(commands) != 0 {
		t.Fatalf("opening album requested commands: %v", commands)
	}
	return state
}

func TestBrowseHomeRoutesAndFilteredNavigation(t *testing.T) {
	state := loadedBrowseState(browseLibrary())
	state = selectHomeBrowse(state, HomeArtists)
	if state.Screen != ScreenArtists || len(state.Browse.Artists) != 2 {
		t.Fatalf("Home Artists opened %+v", state)
	}
	state = activateArtist(t, state, metadataKey("artist a"))
	if state.Screen != ScreenAlbums || !state.Browse.FromArtist || len(state.Browse.Albums) != 2 {
		t.Fatalf("artist album list = screen %v, fromArtist=%t, albums=%+v", state.Screen, state.Browse.FromArtist, state.Browse.Albums)
	}
	state, _ = Reduce(state, BackPressed{})
	if state.Screen != ScreenArtists {
		t.Fatalf("Back from artist albums opened screen %v", state.Screen)
	}

	state = selectHomeBrowse(state, HomeAlbums)
	if state.Screen != ScreenAlbums || state.Browse.FromArtist || len(state.Browse.Albums) != 3 {
		t.Fatalf("Home Albums opened screen %v with %d albums (fromArtist=%t)", state.Screen, len(state.Browse.Albums), state.Browse.FromArtist)
	}
	state = activateAlbum(t, state, AlbumKey{Artist: metadataKey("artist a"), Title: metadataKey("album a")})
	if state.Screen != ScreenAlbumTracks || len(state.Browse.Tracks) != 3 || state.Browse.Tracks[0].ID != "a-1" {
		t.Fatalf("direct album tracks = screen %v, tracks %+v", state.Screen, state.Browse.Tracks)
	}
	state, _ = Reduce(state, BackPressed{})
	if state.Screen != ScreenAlbums {
		t.Fatalf("Back from album tracks opened screen %v", state.Screen)
	}
}

func TestBrowseScrollBoundsAndStaleActivation(t *testing.T) {
	state := selectHomeBrowse(loadedBrowseState(browseLibrary()), HomeArtists)
	state, _ = Reduce(state, Scroll{Delta: 100})
	if state.Browse.ArtistIndex != len(state.Browse.Artists)-1 {
		t.Fatalf("artist upper scroll bound = %d", state.Browse.ArtistIndex)
	}
	state, _ = Reduce(state, Scroll{Delta: -100})
	if state.Browse.ArtistIndex != 0 {
		t.Fatalf("artist lower scroll bound = %d", state.Browse.ArtistIndex)
	}

	before := state
	stale := BrowseItemActivated{Screen: ScreenArtists, Index: 0, ArtistKey: "no-longer-at-this-index"}
	got, commands := Reduce(state, stale)
	if len(commands) != 0 || !reflect.DeepEqual(got, before) {
		t.Fatalf("stale artist activation changed state: %+v, %v", got, commands)
	}
	wrongScreen := stale
	wrongScreen.Screen = ScreenAlbums
	got, commands = Reduce(state, wrongScreen)
	if len(commands) != 0 || !reflect.DeepEqual(got, before) {
		t.Fatalf("wrong-screen activation changed state: %+v, %v", got, commands)
	}
}

func TestBrowseRefreshRetainsStableSelectionAndRemovedAlbumHasNoFallback(t *testing.T) {
	state := selectHomeBrowse(loadedBrowseState(browseLibrary()), HomeAlbums)
	key := AlbumKey{Artist: metadataKey("artist a"), Title: metadataKey("album a")}
	state = activateAlbum(t, state, key)
	state, commands := Reduce(state, BrowseItemActivated{Screen: ScreenAlbumTracks, Index: 1, AlbumKey: key, TrackID: "a-2"})
	state = confirmPlayback(t, state, commands)
	if state.Player.Track.ID != "a-2" || state.PlaybackSource != PlaybackAlbum {
		t.Fatalf("track selection did not establish album playback: %+v", state)
	}

	retained, _ := Reduce(state, LibraryLoaded{Tracks: []music.Track{
		{ID: "a-3", Path: "a/3.mp3", Artist: "Artist A", Album: "Album A", TrackNum: 3},
		{ID: "a-2", Path: "a/2.mp3", Artist: "Artist A", Album: "Album A", TrackNum: 2},
		{ID: "other", Artist: "Artist B", Album: "Other"},
	}})
	if retained.Screen != ScreenNowPlaying || retained.Browse.AlbumKey != key || retained.Browse.TrackIndex != 0 || retained.Browse.Tracks[0].ID != "a-2" {
		t.Fatalf("refresh did not retain the selected track by ID: screen=%v browse=%+v", retained.Screen, retained.Browse)
	}
	retained, _ = Reduce(retained, BackPressed{})
	if retained.Screen != ScreenAlbumTracks {
		t.Fatalf("Back did not restore the selected album view: %v", retained.Screen)
	}

	removed, _ := Reduce(retained, LibraryLoaded{Tracks: []music.Track{{ID: "outsider", Artist: "Artist B", Album: "Other"}}})
	if removed.Screen != ScreenAlbums || len(removed.Browse.Tracks) != 0 || removed.PlaybackSource != PlaybackAlbum || len(playbackTracks(removed)) != 0 {
		t.Fatalf("removed album did not return to a safe parent with empty playback scope: %+v", removed)
	}
	got, commands := Reduce(removed, NextPressed{})
	if len(commands) != 0 || got.Player.Track.ID != "a-2" {
		t.Fatalf("next after album removal fell back to the full library: %+v, %v", got.Player, commands)
	}
}

func startAlbumPlayback(t *testing.T, tracks []music.Track, settings SettingsState, index int) AppState {
	t.Helper()
	state := loadedBrowseState(tracks)
	state.Settings = settings
	state = selectHomeBrowse(state, HomeAlbums)
	key := AlbumKey{Artist: metadataKey("artist a"), Title: metadataKey("album a")}
	state = activateAlbum(t, state, key)
	state, commands := Reduce(state, BrowseItemActivated{Screen: ScreenAlbumTracks, Index: index, AlbumKey: key, TrackID: state.Browse.Tracks[index].ID})
	return confirmPlayback(t, state, commands)
}

func TestNowPlayingBackUsesTheScreenThatOpenedIt(t *testing.T) {
	s := startAlbumPlayback(t, browseLibrary(), DefaultSettings(), 0)
	for _, want := range []Screen{ScreenAlbumTracks, ScreenAlbums, ScreenHome} {
		s, _ = Reduce(s, BackPressed{})
		if s.Screen != want {
			t.Fatalf("Back opened %v, want %v", s.Screen, want)
		}
	}
	s, _ = Reduce(s, HomeHeroActivated{TrackID: s.Player.Track.ID})
	if s.Screen != ScreenNowPlaying {
		t.Fatal("Home did not open the playing track")
	}
	s, _ = Reduce(s, BackPressed{})
	if s.Screen != ScreenHome || len(playbackTracks(s)) != 3 {
		t.Fatalf("Back changed the active collection or opened a stale album: screen=%v", s.Screen)
	}
	s = startAlbumPlayback(t, browseLibrary(), DefaultSettings(), 0)
	s, _ = Reduce(s, LibraryLoaded{Tracks: browseLibrary()[3:]})
	s, _ = Reduce(s, BackPressed{})
	if s.Screen != ScreenAlbums {
		t.Fatalf("Back opened the deleted album: screen=%v", s.Screen)
	}
}

func TestAlbumManualNavigationAndAutomaticRepeatAreScoped(t *testing.T) {
	for _, mode := range []RepeatMode{RepeatOff, RepeatAll, RepeatOne} {
		t.Run("repeat="+mode.String(), func(t *testing.T) {
			state := startAlbumPlayback(t, browseLibrary(), SettingsState{Volume: 50, Repeat: mode}, 0)
			for _, event := range []Event{NextPressed{}, PreviousPressed{}} {
				var commands []command
				state, commands = Reduce(state, event)
				state = confirmPlayback(t, state, commands)
				if trackIndex(playbackTracks(state), state.Player.Track.ID) < 0 || state.Player.Track.ID == "a-other" || state.Player.Track.ID == "b-1" {
					t.Fatalf("manual navigation escaped selected album: %s", state.Player.Track.ID)
				}
			}
			state = startAlbumPlayback(t, browseLibrary(), SettingsState{Volume: 50, Repeat: mode}, 2)
			state, commands := Reduce(state, TrackFinished{})
			if mode == RepeatOff {
				if len(commands) != 0 || state.Player.Status != StatusStopped {
					t.Fatalf("repeat off did not stop at album end: %+v, %v", state.Player, commands)
				}
			} else {
				state = confirmPlayback(t, state, commands)
				want := music.TrackID("a-1")
				if mode == RepeatOne {
					want = "a-3"
				}
				if state.Player.Track.ID != want {
					t.Fatalf("automatic %s at album end chose %s, want %s", mode, state.Player.Track.ID, want)
				}
			}
		})
	}
}

func TestAlbumShuffleVisitsEachAlbumTrackOnce(t *testing.T) {
	state := startAlbumPlayback(t, browseLibrary(), SettingsState{Volume: 50, Shuffle: true, Repeat: RepeatOff}, 1)
	wantIDs := []music.TrackID{"a-1", "a-2", "a-3"}
	if len(state.playbackOrder) != len(wantIDs) {
		t.Fatalf("shuffle queue = %v, want exactly album IDs %v", state.playbackOrder, wantIDs)
	}
	for _, id := range state.playbackOrder {
		if !slices.Contains(wantIDs, id) {
			t.Fatalf("shuffle queue included outside-album track %s: %v", id, state.playbackOrder)
		}
	}
	seen := make(map[music.TrackID]bool, len(wantIDs))
	for i := 0; i < len(wantIDs); i++ {
		id := state.Player.Track.ID
		if seen[id] || !slices.Contains(wantIDs, id) {
			t.Fatalf("shuffle pass repeated or escaped album at %s", id)
		}
		seen[id] = true
		var commands []command
		state, commands = Reduce(state, TrackFinished{})
		if i == len(wantIDs)-1 {
			if state.Player.Status != StatusStopped || len(commands) != 0 {
				t.Fatalf("shuffled repeat-off did not stop after album pass: %+v, %v", state.Player, commands)
			}
		} else {
			state = confirmPlayback(t, state, commands)
		}
	}
}

func TestOpeningAlbumDoesNotChangeActivePlaybackScope(t *testing.T) {
	state := loadedBrowseState(browseLibrary())
	state.Player = PlayerState{Track: music.Track{ID: "b-1"}, HasTrack: true, Status: StatusPaused}
	state.PlaybackSource = PlaybackAlbum
	state.playbackAlbum = AlbumKey{Artist: metadataKey("artist b"), Title: metadataKey("album a")}
	state = selectHomeBrowse(state, HomeAlbums)
	state, _ = Reduce(state, SelectPressed{})
	if state.PlaybackSource != PlaybackAlbum || state.playbackAlbum != (AlbumKey{Artist: metadataKey("artist b"), Title: metadataKey("album a")}) {
		t.Fatalf("browsing another album changed active playback scope: %+v", state)
	}
}

func TestAlbumShuffledRepeatModesStayWithinAlbum(t *testing.T) {
	for _, mode := range []RepeatMode{RepeatAll, RepeatOne} {
		t.Run(mode.String(), func(t *testing.T) {
			state := startAlbumPlayback(t, browseLibrary(), SettingsState{Shuffle: true, Repeat: mode}, 0)
			previous := music.TrackID("")
			seen := map[music.TrackID]bool{}
			for step := 0; step < 9; step++ {
				id := state.Player.Track.ID
				if id != "a-1" && id != "a-2" && id != "a-3" {
					t.Fatalf("shuffled repeat escaped album: %q", id)
				}
				if mode == RepeatOne {
					if id != "a-1" {
						t.Fatalf("Repeat One changed the selected song to %q", id)
					}
				} else {
					if step%3 == 0 {
						seen = map[music.TrackID]bool{}
						if id == previous {
							t.Fatal("new album pass started with the just-finished track")
						}
					}
					if seen[id] {
						t.Fatalf("album pass repeats %q", id)
					}
					seen[id] = true
				}
				previous = id
				var commands []command
				state, commands = Reduce(state, TrackFinished{})
				state = confirmPlayback(t, state, commands)
			}
		})
	}
}

func TestAlbumSelectionCanReturnToFullLibraryPlayback(t *testing.T) {
	for _, shuffle := range []bool{false, true} {
		state := startAlbumPlayback(t, browseLibrary(), SettingsState{Shuffle: shuffle}, 0)
		state.Screen = ScreenTracks
		state, commands := Reduce(state, ItemActivated{Screen: ScreenTracks, Index: 3, TrackID: "a-other"})
		state = confirmPlayback(t, state, commands)
		if state.PlaybackSource == PlaybackAlbum || len(playbackTracks(state)) != len(state.Library.Tracks) {
			t.Fatal("selecting a track in Tracks retained the album playback restriction")
		}
		if shuffle && len(state.playbackOrder) != len(state.Library.Tracks) {
			t.Fatal("full-library selection retained the album shuffle queue")
		}
		state, commands = Reduce(state, NextPressed{})
		state = confirmPlayback(t, state, commands)
		if !shuffle && state.Player.Track.ID != "b-1" {
			t.Fatalf("full-library Next chose %q, want b-1", state.Player.Track.ID)
		}
	}
}

func TestAlbumPlaybackScopeIsSessionOnlyAcrossRestore(t *testing.T) {
	state := startAlbumPlayback(t, browseLibrary(), SettingsState{}, 0)
	if state.PlaybackSource != PlaybackAlbum || state.Settings.LastPlaybackSource != PlaybackLibrary {
		t.Fatalf("album source leaked into persisted settings: source=%q saved=%q", state.PlaybackSource, state.Settings.LastPlaybackSource)
	}
	settings := state.Settings
	state, _ = Reduce(state, SettingsLoaded{Settings: settings})
	state, _ = Reduce(state, PlaybackRestored{Track: state.Player.Track, Position: 10})
	if state.PlaybackSource != PlaybackLibrary || state.playbackAlbum != (AlbumKey{}) ||
		len(playbackTracks(state)) != len(state.Library.Tracks) {
		t.Fatalf("restore retained the session-only album scope: %+v", state)
	}
}

func TestDeletedArtistAndEmptyAlbumDoNotStartOtherTracks(t *testing.T) {
	state := selectHomeBrowse(loadedBrowseState(browseLibrary()), HomeArtists)
	state = activateArtist(t, state, "artist a")
	state = activateAlbum(t, state, AlbumKey{Artist: "artist a", Title: "album a"})
	key := state.Browse.AlbumKey
	state, commands := Reduce(state, BrowseItemActivated{Screen: ScreenAlbumTracks, Index: 0, AlbumKey: key, TrackID: "a-1"})
	state = confirmPlayback(t, state, commands)
	state, _ = Reduce(state, BackPressed{})
	state, _ = Reduce(state, LibraryLoaded{Tracks: []music.Track{{ID: "outside", Artist: "Other", Album: "Other"}}})
	if state.Screen != ScreenArtists {
		t.Fatalf("deleted artist left the user in an invalid child list: screen=%v", state.Screen)
	}
	for _, event := range []Event{NextPressed{}, PreviousPressed{}, TrackFinished{}} {
		var commands []command
		state, commands = Reduce(state, event)
		if len(commands) != 0 || state.Player.Track.ID != "a-1" {
			t.Fatalf("empty active album started another song for %T: %+v", event, commands)
		}
	}
	if state.Player.Status != StatusStopped {
		t.Fatal("natural completion of a removed album did not stop playback")
	}
}

func TestBrowseRejectsStaleAlbumAndTrackRows(t *testing.T) {
	state := selectHomeBrowse(loadedBrowseState(browseLibrary()), HomeAlbums)
	key := state.Browse.Albums[0].Key
	before := state
	state, commands := Reduce(state, BrowseItemActivated{Screen: ScreenAlbums, Index: 0, AlbumKey: AlbumKey{Artist: "wrong"}})
	if len(commands) != 0 || !reflect.DeepEqual(state, before) {
		t.Fatal("stale album row opened a different album")
	}
	state = activateAlbum(t, state, key)
	for _, event := range []BrowseItemActivated{
		{Screen: ScreenAlbumTracks, Index: 0, AlbumKey: key, TrackID: "removed"},
		{Screen: ScreenAlbumTracks, Index: 0, AlbumKey: AlbumKey{Title: "wrong"}, TrackID: state.Browse.Tracks[0].ID},
		{Screen: ScreenAlbumTracks, Index: -1, AlbumKey: key},
	} {
		before := state
		got, commands := Reduce(state, event)
		if len(commands) != 0 || !reflect.DeepEqual(got, before) {
			t.Fatalf("stale album track row changed playback: %+v", event)
		}
	}
}
