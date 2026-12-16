package app

import (
	"cmp"
	"slices"
	"strings"

	"github.com/OpeniPod/OpeniPod/internal/music"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// AlbumKey separates identically titled albums by their track artist. Empty
// keys represent missing tags, independently of the displayed fallback label.
type AlbumKey struct {
	Artist string
	Title  string
}

type ArtistGroup struct {
	Key        string
	Name       string
	AlbumCount int
	TrackCount int
}

type AlbumGroup struct {
	Key        AlbumKey
	Title      string
	Artist     string
	TrackCount int
}

// BrowseState is a session-only view over the loaded library. Opening a group
// does not change the active playback scope until a track is selected.
type BrowseState struct {
	Artists     []ArtistGroup
	Albums      []AlbumGroup
	Tracks      []music.Track
	ArtistIndex int
	AlbumIndex  int
	TrackIndex  int
	ArtistKey   string
	AlbumKey    AlbumKey
	FromArtist  bool
}

// BrowseItemActivated carries stable group or track identity so a click from
// an older frame cannot select a different item after a library refresh.
type BrowseItemActivated struct {
	Screen    Screen
	Index     int
	ArtistKey string
	AlbumKey  AlbumKey
	TrackID   music.TrackID
}

func (BrowseItemActivated) isEvent() {}

func metadataKey(value string) string {
	return cases.Fold().String(norm.NFC.String(strings.TrimSpace(value)))
}

func albumKey(track music.Track) AlbumKey {
	return AlbumKey{Artist: metadataKey(track.Artist), Title: metadataKey(track.Album)}
}

func tagLabel(value, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	return norm.NFC.String(value)
}

func libraryGroups(tracks []music.Track) ([]ArtistGroup, []AlbumGroup) {
	artists := make(map[string]ArtistGroup)
	albums := make(map[AlbumKey]AlbumGroup)
	for _, track := range tracks {
		key := albumKey(track)
		artist, exists := artists[key.Artist]
		if !exists {
			artist = ArtistGroup{Key: key.Artist, Name: tagLabel(track.Artist, "Unknown artist")}
		}
		album, exists := albums[key]
		if !exists {
			album = AlbumGroup{Key: key, Title: tagLabel(track.Album, "Unknown album"), Artist: artist.Name}
			artist.AlbumCount++
		}
		artist.TrackCount++
		album.TrackCount++
		artists[key.Artist], albums[key] = artist, album
	}
	artistList := make([]ArtistGroup, 0, len(artists))
	for _, artist := range artists {
		artistList = append(artistList, artist)
	}
	slices.SortFunc(artistList, func(a, b ArtistGroup) int {
		return cmp.Compare(a.Key, b.Key)
	})
	albumList := make([]AlbumGroup, 0, len(albums))
	for _, album := range albums {
		albumList = append(albumList, album)
	}
	slices.SortFunc(albumList, func(a, b AlbumGroup) int {
		if order := cmp.Compare(a.Key.Title, b.Key.Title); order != 0 {
			return order
		}
		return cmp.Compare(a.Key.Artist, b.Key.Artist)
	})
	return artistList, albumList
}

func albumTracks(tracks []music.Track, key AlbumKey) []music.Track {
	result := make([]music.Track, 0)
	for _, track := range tracks {
		if albumKey(track) == key {
			result = append(result, track)
		}
	}
	slices.SortFunc(result, func(a, b music.Track) int {
		// Unnumbered tracks follow numbered tracks; path and ID break ties.
		if (a.TrackNum > 0) != (b.TrackNum > 0) {
			if a.TrackNum > 0 {
				return -1
			}
			return 1
		}
		if a.TrackNum > 0 && b.TrackNum > 0 {
			if order := cmp.Compare(a.TrackNum, b.TrackNum); order != 0 {
				return order
			}
		}
		if order := cmp.Compare(a.Path, b.Path); order != 0 {
			return order
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return result
}

func refreshBrowse(state AppState) AppState {
	browse := state.Browse
	selectedArtist := browse.ArtistKey
	if browse.ArtistIndex >= 0 && browse.ArtistIndex < len(browse.Artists) {
		selectedArtist = browse.Artists[browse.ArtistIndex].Key
	}
	selectedAlbum := browse.AlbumKey
	if browse.AlbumIndex >= 0 && browse.AlbumIndex < len(browse.Albums) {
		selectedAlbum = browse.Albums[browse.AlbumIndex].Key
	}
	selectedTrack := music.TrackID("")
	if browse.TrackIndex >= 0 && browse.TrackIndex < len(browse.Tracks) {
		selectedTrack = browse.Tracks[browse.TrackIndex].ID
	}
	var albums []AlbumGroup
	browse.Artists, albums = libraryGroups(state.Library.Tracks)
	browse.ArtistIndex = max(0, slices.IndexFunc(browse.Artists, func(a ArtistGroup) bool { return a.Key == selectedArtist }))
	artistExists := slices.ContainsFunc(browse.Artists, func(a ArtistGroup) bool { return a.Key == browse.ArtistKey })
	if browse.FromArtist && !artistExists {
		if state.Screen == ScreenAlbums || state.Screen == ScreenAlbumTracks {
			state.Screen = ScreenArtists
		}
		if state.Screen == ScreenNowPlaying && (state.nowPlayingReturn == ScreenAlbums || state.nowPlayingReturn == ScreenAlbumTracks) {
			state.nowPlayingReturn = ScreenArtists
		}
		browse.FromArtist = false
	}
	browse.Albums = make([]AlbumGroup, 0, len(albums))
	for _, album := range albums {
		if !browse.FromArtist || album.Key.Artist == browse.ArtistKey {
			browse.Albums = append(browse.Albums, album)
		}
	}
	browse.AlbumIndex = max(0, slices.IndexFunc(browse.Albums, func(a AlbumGroup) bool { return a.Key == selectedAlbum }))
	browse.Tracks = albumTracks(state.Library.Tracks, browse.AlbumKey)
	browse.TrackIndex = max(0, trackIndex(browse.Tracks, selectedTrack))
	if len(browse.Tracks) == 0 {
		if state.Screen == ScreenAlbumTracks {
			state.Screen = ScreenAlbums
		}
		if state.Screen == ScreenNowPlaying && state.nowPlayingReturn == ScreenAlbumTracks {
			state.nowPlayingReturn = ScreenAlbums
		}
	}
	state.Browse = browse
	return state
}

func openArtists(state AppState) AppState {
	state.Screen = ScreenArtists
	return refreshBrowse(state)
}

func openAlbums(state AppState, fromArtist bool) AppState {
	state.Screen = ScreenAlbums
	state.Browse.FromArtist = fromArtist
	return refreshBrowse(state)
}

func selectBrowseItem(state AppState) (AppState, []command) {
	browse := &state.Browse
	switch state.Screen {
	case ScreenArtists:
		if browse.ArtistIndex >= 0 && browse.ArtistIndex < len(browse.Artists) {
			browse.ArtistKey = browse.Artists[browse.ArtistIndex].Key
			browse.AlbumIndex = 0
			browse.Albums = nil
			return openAlbums(state, true), nil
		}
	case ScreenAlbums:
		if browse.AlbumIndex >= 0 && browse.AlbumIndex < len(browse.Albums) {
			browse.AlbumKey = browse.Albums[browse.AlbumIndex].Key
			browse.Tracks = nil
			browse.TrackIndex = 0
			state.Screen = ScreenAlbumTracks
			return refreshBrowse(state), nil
		}
	case ScreenAlbumTracks:
		if browse.TrackIndex >= 0 && browse.TrackIndex < len(browse.Tracks) {
			track := browse.Tracks[browse.TrackIndex]
			if trackIndex(state.Library.Tracks, track.ID) < 0 {
				return state, nil
			}
			state.Queue.resetPass()
			state.PlaybackSource = PlaybackAlbum
			state.playbackAlbum = browse.AlbumKey
			state.sleepExpired = false
			state = rebuildOrder(state, track.ID, "")
			state.openNowPlaying()
			return startTrack(state, track)
		}
	}
	return state, nil
}

func activateBrowseItem(state AppState, event BrowseItemActivated) (AppState, []command) {
	if event.Screen != state.Screen || event.Index < 0 {
		return state, nil
	}
	switch state.Screen {
	case ScreenArtists:
		if event.Index >= len(state.Browse.Artists) || state.Browse.Artists[event.Index].Key != event.ArtistKey {
			return state, nil
		}
		state.Browse.ArtistIndex = event.Index
	case ScreenAlbums:
		if event.Index >= len(state.Browse.Albums) || state.Browse.Albums[event.Index].Key != event.AlbumKey {
			return state, nil
		}
		state.Browse.AlbumIndex = event.Index
	case ScreenAlbumTracks:
		if event.Index >= len(state.Browse.Tracks) || state.Browse.Tracks[event.Index].ID != event.TrackID || state.Browse.AlbumKey != event.AlbumKey {
			return state, nil
		}
		state.Browse.TrackIndex = event.Index
	default:
		return state, nil
	}
	return selectBrowseItem(state)
}

func playbackTracks(state AppState) []music.Track {
	switch state.PlaybackSource {
	case PlaybackLikes:
		return state.LikedTracks()
	case PlaybackAlbum:
		return albumTracks(state.Library.Tracks, state.playbackAlbum)
	default:
		return state.Library.Tracks
	}
}
