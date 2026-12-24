package app

import (
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/OpeniPod/OpeniPod/internal/music"
)

func TestSearchTracksMatchesMetadataAndUnicode(t *testing.T) {
	tracks := []music.Track{
		{ID: "one", Title: "Звезда по имени Солнце", Artist: "Кино", Album: "Последний герой"},
		{ID: "two", Title: "Digital Love", Artist: "Daft Punk", Album: "Discovery"},
		{ID: "three", Title: "Ёлки", Artist: "Тест", Album: "Зима"},
		{ID: "four", Title: "untagged.mp3"},
		{ID: "five", Title: "Café", Artist: "Straße"},
	}
	for _, test := range []struct {
		name, query string
		want        []music.TrackID
	}{
		{"empty", "", []music.TrackID{"one", "two", "three", "four", "five"}},
		{"whitespace", "  \t\n ", []music.TrackID{"one", "two", "three", "four", "five"}},
		{"title substring", "ИМЕНИ", []music.TrackID{"one"}},
		{"artist", "КИНО", []music.TrackID{"one"}},
		{"album", "disco", []music.TrackID{"two"}},
		{"words across fields", "  punk   love ", []music.TrackID{"two"}},
		{"all words required", "love кино", []music.TrackID{}},
		{"canonical Cyrillic", "Е\u0308ЛКИ", []music.TrackID{"three"}},
		{"canonical Latin", "cafe\u0301", []music.TrackID{"five"}},
		{"Unicode fold", "STRASSE", []music.TrackID{"five"}},
		{"missing tags fallback", "untagged", []music.TrackID{"four"}},
		{"no match", "absent", []music.TrackID{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := searchTracks(tracks, test.query)
			ids := make([]music.TrackID, len(got))
			for i, track := range got {
				ids[i] = track.ID
			}
			if !reflect.DeepEqual(ids, test.want) {
				t.Fatalf("query %q returned %v, want %v", test.query, ids, test.want)
			}
		})
	}
}

func TestSearchInputUsesStateFocusWithoutPlaybackShortcuts(t *testing.T) {
	state := AppState{Screen: ScreenTracks, Settings: DefaultSettings(), Library: LibraryState{Tracks: []music.Track{{ID: "one", Title: "jkq pn"}}}}
	state, _ = Reduce(state, SearchOpened{})
	for _, event := range []TextEntered{
		{Text: "j", Shortcut: Scroll{Delta: 1}},
		{Text: "k", Shortcut: Scroll{Delta: -1}},
		{Text: "q", Shortcut: QuitRequested{}},
		{Text: " ", Shortcut: PlayPausePressed{}},
		{Text: "p", Shortcut: PlayPausePressed{}},
		{Text: "n", Shortcut: NextPressed{}},
	} {
		var commands []command
		state, commands = Reduce(state, event)
		if len(commands) != 0 || state.Player.HasTrack || !state.Search.Editing {
			t.Fatalf("typing %#v executed a shortcut: %+v %#v", event, state, commands)
		}
	}
	if state.Search.Query != "jkq pn" || len(state.Search.Results) != 1 {
		t.Fatalf("query=%q results=%+v", state.Search.Query, state.Search.Results)
	}
	state, commands := Reduce(state, SelectPressed{})
	if state.Search.Editing || len(commands) != 0 {
		t.Fatal("Enter should finish editing before playing a result")
	}
	state, commands = Reduce(state, SelectPressed{})
	if len(commands) != 1 || state.Player.Track.ID != "one" || state.Screen != ScreenNowPlaying {
		t.Fatalf("select result = %+v %#v", state, commands)
	}
}

func TestSearchEditingIsUnicodeSafeAndBounded(t *testing.T) {
	state := AppState{Screen: ScreenSearch, Search: SearchState{Editing: true}}
	state, _ = Reduce(state, TextEntered{Text: "Е\u0308лка🙂"})
	if state.Search.Query != "Ёлка🙂" {
		t.Fatalf("query=%q", state.Search.Query)
	}
	state, _ = Reduce(state, SearchBackspace{})
	if state.Search.Query != "Ёлка" {
		t.Fatalf("backspace split Unicode: %q", state.Search.Query)
	}
	state, _ = Reduce(state, TextEntered{Text: strings.Repeat("я", MaxSearchRunes) + "\x00\n"})
	if utf8.RuneCountInString(state.Search.Query) != MaxSearchRunes || !utf8.ValidString(state.Search.Query) || strings.ContainsAny(state.Search.Query, "\x00\n") {
		t.Fatalf("query not bounded/clean: %q", state.Search.Query)
	}
	state, _ = Reduce(state, SearchCleared{})
	state, _ = Reduce(state, SearchBackspace{})
	if state.Search.Query != "" || !state.Search.Editing {
		t.Fatalf("clear/empty backspace = %+v", state.Search)
	}
}

func TestSearchResultActivationUsesTrackIDAndFullLibrary(t *testing.T) {
	tracks := []music.Track{{ID: "first", Title: "First"}, {ID: "wanted", Title: "Wanted"}, {ID: "last", Title: "Last"}}
	state := AppState{Screen: ScreenTracks, Library: LibraryState{Tracks: tracks}}
	state, _ = Reduce(state, SearchOpened{})
	state, _ = Reduce(state, TextEntered{Text: "wanted"})
	before := state
	got, commands := Reduce(state, ItemActivated{Screen: ScreenSearch, Index: 0, TrackID: "first"})
	if !reflect.DeepEqual(got, before) || len(commands) != 0 {
		t.Fatal("stale result click selected a different track")
	}
	state, commands = Reduce(state, ItemActivated{Screen: ScreenSearch, Index: 0, TrackID: "wanted"})
	if len(commands) != 1 || state.Player.Track.ID != "wanted" || state.Navigation.TrackIndex != 1 ||
		state.Screen != ScreenNowPlaying || state.nowPlayingReturn != ScreenSearch ||
		!reflect.DeepEqual(state.Library.Tracks, tracks) {
		t.Fatalf("result activation=%+v %#v", state, commands)
	}
	state, _ = Reduce(state, BackPressed{})
	if state.Screen != ScreenSearch {
		t.Fatalf("Back from result playback returned to %v, want Search", state.Screen)
	}
	state, _ = Reduce(state, BackPressed{})
	if state.Screen != ScreenTracks {
		t.Fatalf("Back from Search returned to %v, want Tracks", state.Screen)
	}
	state, _ = Reduce(state, PlaybackStarted{Track: tracks[1]})
	state, commands = Reduce(state, NextPressed{})
	if len(commands) != 1 || state.Player.Track.ID != "last" {
		t.Fatal("search changed next-track playback to filtered order")
	}
}

func TestSearchSelectionSwitchesLikesAndAlbumToLibraryPlayback(t *testing.T) {
	tracks := []music.Track{
		{ID: "one", Artist: "Artist", Album: "First"},
		{ID: "two", Artist: "Artist", Album: "First"},
		{ID: "three", Artist: "Artist", Album: "Second"},
		{ID: "four", Artist: "Artist", Album: "Second"},
	}
	for _, source := range []PlaybackSource{PlaybackLikes, PlaybackAlbum} {
		t.Run(string(source), func(t *testing.T) {
			state := AppState{
				Screen: ScreenSearch, Library: LibraryState{Tracks: tracks},
				Search:         SearchState{Results: []music.Track{tracks[2]}},
				PlaybackSource: source,
			}
			if source == PlaybackLikes {
				state.Settings.LikedTrackIDs = []music.TrackID{"one"}
			} else {
				state.playbackAlbum = albumKey(tracks[0])
			}
			started, commands := Reduce(state, SelectPressed{})
			if started.PlaybackSource != PlaybackLibrary ||
				len(playbackTracks(started)) != len(tracks) || started.Player.Track.ID != "three" {
				t.Fatalf("search selection retained %q scope: %+v", source, started)
			}
			started = confirmPlayback(t, started, commands)
			started, commands = Reduce(started, NextPressed{})
			started = confirmPlayback(t, started, commands)
			if started.Player.Track.ID != "four" {
				t.Fatalf("Next after %q selection played %q, want full-library next track", source, started.Player.Track.ID)
			}
		})
	}
}

func TestSearchRefreshRetainsQueryAndSelectedIdentity(t *testing.T) {
	state := AppState{Screen: ScreenTracks, Library: LibraryState{Tracks: []music.Track{{ID: "one", Title: "Hit one"}, {ID: "two", Title: "Hit two"}}}}
	state, _ = Reduce(state, SearchOpened{})
	state, _ = Reduce(state, TextEntered{Text: "HIT"})
	state, _ = Reduce(state, Scroll{Delta: 1})
	state, _ = Reduce(state, LibraryLoaded{Tracks: []music.Track{{ID: "new", Title: "Hit new"}, {ID: "one", Title: "Hit one"}, {ID: "two", Title: "Hit two"}}})
	if state.Search.Query != "HIT" || len(state.Search.Results) != 3 || state.Search.Index != 2 {
		t.Fatalf("refreshed search=%+v", state.Search)
	}
	state, _ = Reduce(state, LibraryLoaded{Tracks: []music.Track{{ID: "one", Title: "Hit one"}}})
	if state.Search.Index != 0 || len(state.Search.Results) != 1 {
		t.Fatalf("removed selection not clamped: %+v", state.Search)
	}
	state, _ = Reduce(state, BackPressed{})
	if state.Screen != ScreenTracks || state.Search.Editing {
		t.Fatal("Back did not return to full library")
	}
}

func TestSearchNoResultsCannotStartPlayback(t *testing.T) {
	state := AppState{Screen: ScreenSearch, Search: SearchState{Query: "missing"}}
	for _, event := range []Event{SelectPressed{}, Scroll{Delta: 99}, ItemActivated{Screen: ScreenSearch, Index: 0, TrackID: "stale"}} {
		var commands []command
		state, commands = Reduce(state, event)
		if state.Player.HasTrack || len(commands) != 0 || state.Search.Index != 0 {
			t.Fatalf("empty results accepted playback: %+v %#v", state, commands)
		}
	}
}

func TestSearchKeyboardModesAndEditingDoNotSeek(t *testing.T) {
	state := AppState{Screen: ScreenSearch, Search: SearchState{Editing: true}}
	for _, keyboard := range []SearchKeyboard{SearchKeyboardRussian, SearchKeyboardSymbols, SearchKeyboardEnglish} {
		var commands []command
		state, commands = Reduce(state, SearchKeyboardChanged{Keyboard: keyboard})
		if state.Search.Keyboard != keyboard || len(commands) != 0 {
			t.Fatalf("keyboard = %v commands=%#v", state.Search.Keyboard, commands)
		}
	}
	state, commands := Reduce(state, SearchKeyboardChanged{Keyboard: 255})
	if state.Search.Keyboard != SearchKeyboardEnglish || len(commands) != 0 {
		t.Fatal("invalid keyboard mode accepted")
	}
	state.Player = PlayerState{HasTrack: true, Status: StatusPlaying}
	_, commands = Reduce(state, SeekBy{Delta: SeekStep})
	if len(commands) != 0 {
		t.Fatal("editing query allowed a seek shortcut")
	}
	state.Search.Editing = false
	_, commands = Reduce(state, SeekBy{Delta: SeekStep})
	if len(commands) != 1 {
		t.Fatal("finishing query editing did not restore seek shortcuts")
	}
}

func TestSearchPlaybackNavigationStillUsesFullLibraryWithShuffle(t *testing.T) {
	for _, shuffle := range []bool{false, true} {
		tracks := []music.Track{{ID: "before", Title: "Before"}, {ID: "match", Title: "Match"}, {ID: "after", Title: "After"}}
		state := AppState{Screen: ScreenTracks, Library: LibraryState{Tracks: tracks}, Settings: SettingsState{Shuffle: shuffle}}
		state, _ = Reduce(state, SearchOpened{})
		state, _ = Reduce(state, TextEntered{Text: "Match"})
		state, _ = Reduce(state, ItemActivated{Screen: ScreenSearch, Index: 0, TrackID: "match"})
		state, _ = Reduce(state, PlaybackStarted{Track: tracks[1]})
		if shuffle && len(state.playbackOrder) != len(tracks) {
			t.Fatal("search restricted shuffle to the matches")
		}
		state, commands := Reduce(state, NextPressed{})
		if len(commands) != 1 || state.Player.Track.ID == "match" || trackIndex(tracks, state.Player.Track.ID) < 0 {
			t.Fatalf("shuffle=%t Next did not leave the filtered result: %+v %#v", shuffle, state.Player, commands)
		}
		state, _ = Reduce(state, PlaybackStarted{Track: state.Player.Track})
		state, commands = Reduce(state, PreviousPressed{})
		if len(commands) != 1 || state.Player.Track.ID != "match" {
			t.Fatalf("shuffle=%t Previous did not return to selected match: %+v %#v", shuffle, state.Player, commands)
		}
	}
}

func TestSearchDoneDoesNotPlayAResultOnRepeatedActivation(t *testing.T) {
	state := AppState{Screen: ScreenSearch, Search: SearchState{Editing: true, Results: []music.Track{{ID: "one"}}}}
	for i := 0; i < 2; i++ {
		var commands []command
		state, commands = Reduce(state, SearchEditingFinished{})
		if state.Search.Editing || state.Player.HasTrack || len(commands) != 0 {
			t.Fatalf("Done activation %d started playback: %+v %#v", i, state, commands)
		}
	}
}

func TestSearchTracksKeepsLibrarySeparate(t *testing.T) {
	tracks := []music.Track{{ID: "one", Title: "One"}, {ID: "two", Title: "Two"}}
	results := searchTracks(tracks, "")
	results[0].Title = "Changed"
	if tracks[0].Title != "One" || len(tracks) != 2 {
		t.Fatal("search results share mutable library storage")
	}
	if got := searchTracks(nil, "anything"); got == nil || len(got) != 0 {
		t.Fatalf("empty library results = %#v, want empty slice", got)
	}
}

func TestSearchSwipeKeepsEditingAndKeyboardDeletesRunes(t *testing.T) {
	s := AppState{Screen: ScreenSearch, Search: SearchState{Editing: true,
		Query: "mayot-клип", Results: make([]music.Track, 6)}}
	s, _ = Reduce(s, Scroll{Delta: 3, VisibleRows: 3})
	if !s.Search.Editing || s.Search.Index != 3 {
		t.Fatal("swipe changed keyboard focus or skipped the next page")
	}
	s, _ = Reduce(s, SearchBackspace{Count: 4})
	if s.Search.Query != "mayot-" {
		t.Fatalf("unexpected query %q", s.Search.Query)
	}
}
