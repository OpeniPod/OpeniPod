package app

import (
	"strings"
	"unicode"

	"github.com/OpeniPod/OpeniPod/internal/music"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// SearchState holds local matches or explicitly requested catalog results. Playback continues
// to use the complete library, independently of the visible search results.
type SearchState struct {
	NativeKeyboard         bool
	CatalogEnabled, Online bool
	Searching, Downloading bool
	Message                string
	Query                  string
	Editing                bool
	Results                []music.Track
	Index                  int
	Keyboard               SearchKeyboard
}

func (s SearchState) Busy() bool { return s.Searching || s.Downloading }

type SearchKeyboard uint8

const (
	SearchKeyboardEnglish SearchKeyboard = iota
	SearchKeyboardRussian
	SearchKeyboardSymbols
)

const MaxSearchRunes = 128

type SearchOpened struct{}
type SearchFocused struct{}
type SearchCleared struct{}
type SearchBackspace struct{ Count int }
type SearchEditingFinished struct{}
type SearchKeyboardChanged struct{ Keyboard SearchKeyboard }

// TextEntered carries text and an optional normal keyboard shortcut. App
// resolves focus in event order, even when input is ahead of the last render.
type TextEntered struct {
	Text     string
	Shortcut Event
}

func (SearchOpened) isEvent()          {}
func (SearchFocused) isEvent()         {}
func (SearchCleared) isEvent()         {}
func (SearchBackspace) isEvent()       {}
func (SearchEditingFinished) isEvent() {}
func (SearchKeyboardChanged) isEvent() {}
func (TextEntered) isEvent()           {}

func refreshSearch(state AppState, keepSelection bool) AppState {
	state.Search.Online = false
	state.Search.Message = ""
	selected := music.TrackID("")
	if keepSelection && state.Search.Index >= 0 && state.Search.Index < len(state.Search.Results) {
		selected = state.Search.Results[state.Search.Index].ID
	}
	state.Search.Results = searchTracks(state.Library.Tracks, state.Search.Query)
	state.Search.Index = 0
	if selected != "" {
		if index := trackIndex(state.Search.Results, selected); index >= 0 {
			state.Search.Index = index
		}
	}
	return state
}

func appendSearchText(query, text string) string {
	var clean strings.Builder
	for _, r := range text {
		if unicode.IsPrint(r) {
			clean.WriteRune(r)
		}
	}
	runes := []rune(norm.NFC.String(query + clean.String()))
	return string(runes[:min(len(runes), MaxSearchRunes)])
}

// searchTracks keeps library order and returns a separate slice. Every query
// word must occur in the title, artist, or album; matching uses Unicode case
// folding and canonical normalization, including decomposed Cyrillic letters.
func searchTracks(tracks []music.Track, query string) []music.Track {
	fold := cases.Fold()
	words := strings.Fields(fold.String(norm.NFC.String(query)))
	results := make([]music.Track, 0)
	for _, track := range tracks {
		text := fold.String(norm.NFC.String(track.Title + "\x00" + track.Artist + "\x00" + track.Album))
		matches := true
		for _, word := range words {
			if !strings.Contains(text, word) {
				matches = false
				break
			}
		}
		if matches {
			results = append(results, track)
		}
	}
	return results
}
