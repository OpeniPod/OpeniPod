package app

import (
	"reflect"
	"slices"
	"testing"

	"github.com/OpeniPod/OpeniPod/internal/music"
)

func TestLibraryGroupsNormalizeIdentityAndCount(t *testing.T) {
	tracks := []music.Track{
		{ID: "a1", Artist: " Café ", Album: " Night "},
		{ID: "a2", Artist: "CAFE\u0301", Album: "NIGHT"},
		{ID: "b1", Artist: "Other", Album: "Night"},
		{ID: "missing-artist", Album: "Unknown artist"},
		{ID: "literal-artist", Artist: "Unknown artist", Album: "Unknown album"},
		{ID: "missing-album", Artist: "No Album"},
		{ID: "literal-album", Artist: "No Album", Album: "Unknown album"},
	}
	artists, albums := libraryGroups(tracks)

	if got, want := len(artists), 5; got != want {
		t.Fatalf("artist groups = %d, want %d: %+v", got, want, artists)
	}
	if got, want := len(albums), 6; got != want {
		t.Fatalf("album groups = %d, want %d: %+v", got, want, albums)
	}
	artist := slices.IndexFunc(artists, func(group ArtistGroup) bool { return group.Key == metadataKey("café") })
	if artist < 0 || artists[artist].TrackCount != 2 || artists[artist].AlbumCount != 1 {
		t.Fatalf("normalized artist aggregate = %+v", artists)
	}
	if !slices.ContainsFunc(albums, func(group AlbumGroup) bool {
		return group.Key == (AlbumKey{Artist: metadataKey("café"), Title: metadataKey("night")}) && group.TrackCount == 2
	}) {
		t.Fatalf("normalized album aggregate missing: %+v", albums)
	}
	if !slices.ContainsFunc(albums, func(group AlbumGroup) bool {
		return group.Key == (AlbumKey{Artist: metadataKey("other"), Title: metadataKey("night")}) && group.TrackCount == 1
	}) {
		t.Fatalf("same album title by another artist was merged: %+v", albums)
	}
	if !slices.ContainsFunc(albums, func(group AlbumGroup) bool {
		return group.Key == (AlbumKey{Artist: metadataKey("no album")}) && group.Title == "Unknown album"
	}) {
		t.Fatalf("missing artist/album tags lost their empty identity: %+v", albums)
	}
	if !slices.ContainsFunc(albums, func(group AlbumGroup) bool {
		return group.Key == (AlbumKey{Artist: metadataKey("no album"), Title: metadataKey("unknown album")})
	}) {
		t.Fatalf("literal fallback text was not retained as a distinct tag identity: %+v", albums)
	}
	if !slices.ContainsFunc(artists, func(group ArtistGroup) bool { return group.Key == "" && group.Name == "Unknown artist" }) ||
		!slices.ContainsFunc(artists, func(group ArtistGroup) bool { return group.Key == metadataKey("unknown artist") }) {
		t.Fatalf("missing and literal artist tags were merged: %+v", artists)
	}
}

func TestAlbumTracksOrderNumberedThenUnnumberedWithoutMutatingSource(t *testing.T) {
	tracks := []music.Track{
		{ID: "unnum-z", Path: "z.mp3", Artist: "A", Album: "X"},
		{ID: "num-2-b", Path: "b.mp3", Artist: "A", Album: "X", TrackNum: 2},
		{ID: "num-1", Path: "one.mp3", Artist: "A", Album: "X", TrackNum: 1},
		{ID: "unnum-a2", Path: "a.mp3", Artist: "A", Album: "X"},
		{ID: "num-2-a", Path: "a.mp3", Artist: "A", Album: "X", TrackNum: 2},
		{ID: "unnum-a1", Path: "a.mp3", Artist: "A", Album: "X", TrackNum: -1},
		{ID: "outsider", Path: "0.mp3", Artist: "B", Album: "X", TrackNum: 1},
	}
	original := slices.Clone(tracks)
	got := albumTracks(tracks, AlbumKey{Artist: metadataKey("a"), Title: metadataKey("x")})
	want := []music.TrackID{"num-1", "num-2-a", "num-2-b", "unnum-a1", "unnum-a2", "unnum-z"}
	ids := make([]music.TrackID, len(got))
	for i := range got {
		ids[i] = got[i].ID
	}
	if !slices.Equal(ids, want) {
		t.Fatalf("album track order = %v, want %v", ids, want)
	}
	if !reflect.DeepEqual(tracks, original) {
		t.Fatal("albumTracks reordered or modified the source library")
	}
}

func TestBrowseStateCloneCopiesCatalogAndTracks(t *testing.T) {
	state := AppState{Browse: BrowseState{
		Artists: []ArtistGroup{{Key: "artist"}},
		Albums:  []AlbumGroup{{Key: AlbumKey{Artist: "artist", Title: "album"}}},
		Tracks:  []music.Track{{ID: "track", Title: "before"}},
	}}
	copy := state.clone()
	copy.Browse.Artists[0].Name = "changed"
	copy.Browse.Albums[0].Title = "changed"
	copy.Browse.Tracks[0].Title = "changed"
	if state.Browse.Artists[0].Name != "" || state.Browse.Albums[0].Title != "" || state.Browse.Tracks[0].Title != "before" {
		t.Fatal("cloned browse snapshot shares mutable catalog or track storage")
	}
}

func TestSearchSelectionLeavesAlbumPlayback(t *testing.T) {
	tracks := []music.Track{{ID: "one", Title: "One", Album: "Green"}, {ID: "two", Title: "Two", Album: "Red"}}
	s := AppState{Screen: ScreenTracks, Library: LibraryState{Tracks: tracks}, PlaybackSource: PlaybackAlbum, playbackAlbum: albumKey(tracks[0]), albumReturn: true}
	s, _ = Reduce(s, SearchOpened{})
	s, _ = Reduce(s, TextEntered{Text: "two"})
	if len(playbackTracks(s)) != 1 || playbackTracks(s)[0].ID != "one" {
		t.Fatal("typing changed the playing album")
	}
	s, _ = Reduce(s, ItemActivated{Screen: ScreenSearch, Index: 0, TrackID: "two"})
	if s.Screen != ScreenNowPlaying || s.Player.Track.ID != "two" || len(playbackTracks(s)) != 2 {
		t.Fatalf("search selection kept album scope: %+v", s.Player)
	}
	s, _ = Reduce(s, BackPressed{})
	if s.Screen != ScreenSearch {
		t.Fatalf("Back opened %v", s.Screen)
	}
}
