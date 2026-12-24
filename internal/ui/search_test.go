package ui

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/music"
	"github.com/OpeniPod/OpeniPod/internal/theme"
	"golang.org/x/image/font"
)

func TestTracksSearchButtonExistsWithAndWithoutTracks(t *testing.T) {
	for _, state := range []app.AppState{
		{Screen: app.ScreenTracks},
		{Screen: app.ScreenTracks, Library: app.LibraryState{Tracks: []music.Track{{ID: "one"}}}},
	} {
		controls := Controls(state)
		layout := layoutFor(state)
		if !hasControlEvent(controls, app.SearchOpened{}) {
			t.Fatal("Tracks screen has no Search control")
		}
		for _, control := range controls {
			if _, ok := control.Event.(app.SearchOpened); ok && control.Bounds != layout.trackSearch {
				t.Fatalf("Search control bounds = %v, layout = %v", control.Bounds, layout.trackSearch)
			}
		}
		if layout.back.Overlaps(layout.trackSearch) {
			t.Fatalf("Tracks Back and Search controls overlap: back=%v search=%v", layout.back, layout.trackSearch)
		}
	}
}

func TestSearchFieldClearDoneAndKeyboardControls(t *testing.T) {
	display := newTestDisplay(t)
	state := app.AppState{
		Screen: app.ScreenSearch,
		Search: app.SearchState{Query: "Ёлка", Editing: true, Keyboard: app.SearchKeyboardRussian,
			Results: []music.Track{{ID: "one", Title: "Ёлка"}}},
		Library: app.LibraryState{Tracks: []music.Track{{ID: "one", Title: "Ёлка"}}},
	}
	controls := Controls(state)
	layout := layoutFor(state)
	for _, button := range []struct {
		bounds image.Rectangle
		label  string
	}{{layout.searchClear, "CLEAR"}, {layout.searchDone, "DONE"}} {
		if measure(display.smallFace, button.label) > button.bounds.Dx() {
			t.Errorf("search button label %q exceeds bounds %v", button.label, button.bounds)
		}
	}
	for _, event := range []app.Event{app.SearchFocused{}, app.SearchCleared{}, app.SearchEditingFinished{}, app.BackPressed{}, app.SearchBackspace{}} {
		if !hasControlEvent(controls, event) {
			t.Errorf("search editing controls missing %T", event)
		}
	}
	if hasControlEvent(controls, app.PlayPausePressed{}) || hasControlEvent(controls, app.VolumeChanged{}) {
		t.Fatal("transport controls remain active while the touch keyboard is open")
	}
	if !hasControlEvent(controls, app.TextEntered{Text: "я"}) {
		t.Fatal("Russian keyboard does not emit a Cyrillic text event")
	}
	if hasControlEvent(controls, app.SearchKeyboardChanged{Keyboard: app.SearchKeyboardEnglish}) {
		// The current Russian layout offers only mode buttons, so this one must exist.
	} else {
		t.Fatal("Russian keyboard has no English toggle")
	}
	img := display.Render(state)
	if got := img.Bounds().Size(); got != image.Pt(ScreenWidth, ScreenHeight) {
		t.Fatalf("render size=%v", got)
	}

	state.Search.Query = ""
	controls = Controls(state)
	if hasControlEvent(controls, app.SearchCleared{}) {
		t.Fatal("empty query exposes an active Clear control")
	}
}

func TestSearchRefreshingIndicatorStaysClearOfBackControl(t *testing.T) {
	display := newTestDisplay(t)
	state := app.AppState{
		Screen:  app.ScreenSearch,
		Search:  app.SearchState{Editing: true},
		Library: app.LibraryState{Refreshing: true},
	}
	layout := layoutFor(state)
	if layout.searchQuery.Overlaps(layout.back) {
		t.Fatalf("query field overlaps header Back control: query=%v back=%v", layout.searchQuery, layout.back)
	}
	display.Render(state)
	if !hasControlEvent(Controls(state), app.BackPressed{}) {
		t.Fatal("editing Search screen lost its header Back control while refreshing")
	}
}

func TestSearchKeyboardKeysFitAndDoNotOverlap(t *testing.T) {
	cases := []struct {
		name    string
		mode    app.SearchKeyboard
		letters int
	}{
		{"English", app.SearchKeyboardEnglish, 26},
		{"Russian", app.SearchKeyboardRussian, 33},
		{"Symbols", app.SearchKeyboardSymbols, 36},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			display := newTestDisplay(t)
			state := app.AppState{Screen: app.ScreenSearch, Search: app.SearchState{Editing: true, Keyboard: test.mode}}
			layout := layoutFor(state)
			if len(layout.searchKeys) != test.letters+6 {
				t.Fatalf("got %d key controls, want %d letters plus six commands", len(layout.searchKeys), test.letters)
			}
			seen := make(map[string]bool)
			for i, key := range layout.searchKeys {
				if key.Bounds.Dx() < 28 || key.Bounds.Dy() < 24 {
					t.Errorf("key %q touch bounds too small: %v", key.Label, key.Bounds)
				}
				if measure(display.smallFace, key.Label) > key.Bounds.Dx() {
					t.Errorf("key label %q exceeds bounds %v", key.Label, key.Bounds)
				}
				if i < test.letters {
					entered, ok := key.Event.(app.TextEntered)
					if !ok || entered.Text != key.Label || seen[key.Label] {
						t.Errorf("key %q emits wrong or duplicate text event: %#v", key.Label, key.Event)
					}
					seen[key.Label] = true
				}
				for j := 0; j < i; j++ {
					if key.Bounds.Overlaps(layout.searchKeys[j].Bounds) {
						t.Errorf("key %q overlaps %q", key.Label, layout.searchKeys[j].Label)
					}
				}
			}
			controls := Controls(state)
			for _, key := range layout.searchKeys {
				if !hasControlBounds(controls, key.Bounds) {
					t.Errorf("visible keyboard key %q has no matching hit region", key.Label)
				}
			}
			if layout.searchKeyboardTop < 0 || layout.searchKeys[len(layout.searchKeys)-1].Bounds.Max.Y > ScreenHeight {
				t.Fatalf("keyboard outside screen: top=%d last=%v", layout.searchKeyboardTop, layout.searchKeys[len(layout.searchKeys)-1].Bounds)
			}
		})
	}
}

func TestSearchResultPagesCarryResultIndexAndTrackID(t *testing.T) {
	tracks := make([]music.Track, 17)
	for i := range tracks {
		tracks[i] = music.Track{ID: music.TrackID("id-" + string(rune('a'+i))), Title: "Track"}
	}
	for _, size := range []image.Point{image.Pt(240, 320), image.Pt(240, 480), image.Pt(569, 480)} {
		state := app.AppState{Screen: app.ScreenSearch, Search: app.SearchState{Results: tracks}}
		pageSize := layoutForSize(state, size.Y).searchPageRows
		if pageSize < 1 {
			t.Fatalf("no results fit on completed search at %v", size)
		}
		pages := (len(tracks) + pageSize - 1) / pageSize
		seen := make(map[int]bool)
		for page := 0; page < pages; page++ {
			state.Search.Index = page * pageSize
			layout := layoutForSize(state, size.Y)
			controls := ControlsForSize(state, size)
			count := 0
			for _, control := range controls {
				activated, ok := control.Event.(app.ItemActivated)
				if !ok || activated.Screen != app.ScreenSearch {
					continue
				}
				count++
				if activated.Index < 0 || activated.Index >= len(tracks) || tracks[activated.Index].ID != activated.TrackID {
					t.Errorf("stale result event at %v: %+v", size, activated)
				}
				if control.Bounds != layout.searchRows[activated.Index-page*pageSize].Bounds.Add(image.Pt((size.X-ScreenWidth)/2, 0)) {
					t.Errorf("result hit region differs from row at %v: %+v", size, control)
				}
				seen[activated.Index] = true
			}
			want := min(pageSize, len(tracks)-page*pageSize)
			if count != want {
				t.Errorf("page %d at %v shows %d rows, want %d", page, size, count, want)
			}
			if area, rows := PageSwipe(state, size); area.Empty() || rows != pageSize {
				t.Errorf("page %d at %v swipe = %v, %d rows; want a viewport with %d rows", page, size, area, rows, pageSize)
			}
			for _, control := range controls {
				if _, ok := control.Event.(app.Scroll); ok {
					t.Errorf("page %d at %v still exposes a page button: %+v", page, size, control)
				}
			}
		}
		if len(seen) != len(tracks) {
			t.Errorf("only %d of %d results appear across pages at %v", len(seen), len(tracks), size)
		}
	}
}

func TestSearchNativeKeyboardSkipsCustomKeyboardAndReservedSpace(t *testing.T) {
	tracks := make([]music.Track, 20)
	for i := range tracks {
		tracks[i] = music.Track{ID: music.TrackID(fmt.Sprintf("track-%d", i)), Title: "Search result"}
	}
	state := app.AppState{
		Screen:  app.ScreenSearch,
		Search:  app.SearchState{Editing: true, NativeKeyboard: true, Results: tracks},
		Library: app.LibraryState{Tracks: tracks},
	}
	layout := layoutFor(state)
	controls := Controls(state)
	if len(layout.searchKeys) != 0 || layout.searchKeyboardTop != 0 {
		t.Fatalf("native keyboard kept custom layout: keys=%d top=%d", len(layout.searchKeys), layout.searchKeyboardTop)
	}
	if len(layout.searchRows) != layout.searchPageRows || layout.searchPageRows <= 1 {
		t.Fatalf("native keyboard did not restore the full result viewport: rows=%d pageRows=%d",
			len(layout.searchRows), layout.searchPageRows)
	}
	if !hasControlEvent(controls, app.SearchEditingFinished{}) {
		t.Fatal("native keyboard editing lost the Done control")
	}
	for _, control := range controls {
		if _, ok := control.Event.(app.TextEntered); ok {
			t.Fatalf("native keyboard screen exposes a custom key: %+v", control)
		}
	}
	if area, rows := PageSwipe(state, image.Pt(ScreenWidth, ScreenHeight)); area.Empty() || rows != layout.searchPageRows {
		t.Fatalf("native keyboard search swipe = %v, %d rows; want a viewport with %d rows", area, rows, layout.searchPageRows)
	}

	const shortHeight = 210
	shortLayout := layoutForSize(state, shortHeight)
	if shortLayout.searchPageRows >= layout.searchPageRows {
		t.Fatalf("short native keyboard viewport has %d rows, full viewport has %d",
			shortLayout.searchPageRows, layout.searchPageRows)
	}
	if len(shortLayout.searchRows) != shortLayout.searchPageRows {
		t.Fatalf("short viewport created %d rows, want %d", len(shortLayout.searchRows), shortLayout.searchPageRows)
	}
	for _, row := range shortLayout.searchRows {
		if row.Bounds.Max.Y > shortHeight-4 {
			t.Errorf("search result exceeds shortened viewport: row=%v viewport-bottom=%d", row.Bounds, shortHeight-4)
		}
	}
	if area, rows := PageSwipe(state, image.Pt(ScreenWidth, shortHeight)); area.Max.Y != shortHeight-4 || rows != shortLayout.searchPageRows {
		t.Fatalf("short viewport swipe = %v, %d rows; want bottom %d and %d rows",
			area, rows, shortHeight-4, shortLayout.searchPageRows)
	}
	display := newTestDisplay(t)
	if got := display.RenderSize(state, image.Pt(ScreenWidth, shortHeight)).Bounds().Size(); got != image.Pt(ScreenWidth, shortHeight) {
		t.Fatalf("native keyboard render size = %v, want %v", got, image.Pt(ScreenWidth, shortHeight))
	}
	if got := display.RenderSize(app.AppState{Screen: app.ScreenTracks}, image.Pt(ScreenWidth, shortHeight)).Bounds().Size(); got != image.Pt(ScreenWidth, ScreenHeight) {
		t.Fatalf("non-search render size = %v, want original minimum %v", got, image.Pt(ScreenWidth, ScreenHeight))
	}
}

func TestSearchEditingLayoutKeepsLongUnicodeQueryAndRowsClearOfKeyboard(t *testing.T) {
	query := strings.Repeat("Ёлка🙂", 20)
	if got := fittingSuffix(query, 120, fontFaceForTest(t)); got == "" || !utf8.ValidString(got) || !strings.HasSuffix(query, got) {
		t.Fatalf("query suffix is not valid UTF-8 suffix: %q", got)
	}
	tracks := []music.Track{{ID: "match", Title: "Ёлка"}, {ID: "other", Title: "Дождь"}}
	for _, height := range []int{320, 480, 640} {
		state := app.AppState{Screen: app.ScreenSearch, Search: app.SearchState{Query: query, Editing: true, Results: tracks}, Library: app.LibraryState{Tracks: tracks}}
		layout := layoutForSize(state, height)
		for _, row := range layout.searchRows {
			if row.Bounds.Max.Y > layout.searchKeyboardTop {
				t.Errorf("result row overlaps keyboard at height %d: row=%v keyboard=%d", height, row.Bounds, layout.searchKeyboardTop)
			}
		}
		if len(layout.searchRows) > 0 {
			controls := ControlsForSize(state, image.Pt(ScreenWidth, height))
			for _, row := range layout.searchRows {
				if !hasControlBounds(controls, row.Bounds) {
					t.Errorf("visible editing result at height %d has no hit region", height)
				}
			}
		}
	}
}

func TestSearchEmptyAndNoMatchesRenderDifferentlyWithThemes(t *testing.T) {
	display := newTestDisplay(t)
	empty := app.AppState{Screen: app.ScreenSearch, Search: app.SearchState{Editing: false}}
	noMatches := app.AppState{Screen: app.ScreenSearch, Search: app.SearchState{Query: "absent", Editing: false}, Library: app.LibraryState{Tracks: []music.Track{{ID: "one", Title: "Present"}}}}
	custom := theme.Default()
	custom.Name = "UI test"
	custom.Colors.Accent = "#12AB34"
	noMatches.Themes = []theme.Entry{{ID: "test", Theme: custom}}
	noMatches.Settings.ThemeID = "test"
	emptyImage := display.Render(empty)
	noMatchesImage := display.Render(noMatches)
	if imagesEqualInRect(emptyImage, noMatchesImage, emptyImage.Bounds()) {
		t.Fatal("empty library and no-matches state render identically")
	}
	for _, state := range []app.AppState{empty, noMatches} {
		if img := display.Render(state); img.Bounds().Empty() {
			t.Fatal("search screen did not render")
		}
	}
}

func TestSearchPreviews(t *testing.T) {
	directory := os.Getenv("OPENIPOD_SEARCH_PREVIEW_DIR")
	if directory == "" {
		t.Skip("set OPENIPOD_SEARCH_PREVIEW_DIR to write search preview PNGs")
	}
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	display := newTestDisplay(t)
	tracks := []music.Track{
		{ID: "one", Title: "Night Drive", Artist: "Ada"},
		{ID: "two", Title: "Ночная дорога", Artist: "Борис", Album: "Night"},
	}
	states := []struct {
		name  string
		state app.AppState
		size  image.Point
	}{
		{"tracks-search-entry", app.AppState{Screen: app.ScreenTracks, Library: app.LibraryState{Tracks: tracks}}, image.Pt(ScreenWidth, ScreenHeight)},
		{"search-query-results", app.AppState{Screen: app.ScreenSearch, Search: app.SearchState{Query: "night", Results: tracks}, Library: app.LibraryState{Tracks: tracks}, Player: app.PlayerState{Track: tracks[0], HasTrack: true, Status: app.StatusPlaying}}, image.Pt(ScreenWidth, ScreenHeight)},
		{"search-query-results-tall", app.AppState{Screen: app.ScreenSearch, Search: app.SearchState{Query: "night", Results: tracks}, Library: app.LibraryState{Tracks: tracks}, Player: app.PlayerState{Track: tracks[0], HasTrack: true, Status: app.StatusPlaying}}, image.Pt(ScreenWidth, 480)},
		{"search-keyboard-en", app.AppState{Screen: app.ScreenSearch, Search: app.SearchState{Query: "n", Editing: true, Results: tracks}, Library: app.LibraryState{Tracks: tracks}}, image.Pt(ScreenWidth, ScreenHeight)},
		{"search-keyboard-refreshing", app.AppState{Screen: app.ScreenSearch, Search: app.SearchState{Query: "n", Editing: true, Results: tracks}, Library: app.LibraryState{Tracks: tracks, Refreshing: true}}, image.Pt(ScreenWidth, ScreenHeight)},
		{"search-keyboard-ru", app.AppState{Screen: app.ScreenSearch, Search: app.SearchState{Query: "но", Editing: true, Keyboard: app.SearchKeyboardRussian, Results: tracks}, Library: app.LibraryState{Tracks: tracks}}, image.Pt(ScreenWidth, ScreenHeight)},
		{"search-keyboard-symbols", app.AppState{Screen: app.ScreenSearch, Search: app.SearchState{Query: "", Editing: true, Keyboard: app.SearchKeyboardSymbols, Results: tracks}, Library: app.LibraryState{Tracks: tracks}}, image.Pt(ScreenWidth, ScreenHeight)},
		{"search-keyboard-ru-tall-custom", func() app.AppState {
			custom := theme.Default()
			custom.Name = "Preview"
			custom.Colors.Accent = "#12AB34"
			return app.AppState{Screen: app.ScreenSearch, Search: app.SearchState{Query: "но", Editing: true, Keyboard: app.SearchKeyboardRussian, Results: tracks}, Library: app.LibraryState{Tracks: tracks}, Themes: []theme.Entry{{ID: "preview", Theme: custom}}, Settings: app.SettingsState{ThemeID: "preview"}}
		}(), image.Pt(ScreenWidth, 480)},
		{"search-empty-library", app.AppState{Screen: app.ScreenSearch}, image.Pt(ScreenWidth, ScreenHeight)},
		{"search-no-matches", app.AppState{Screen: app.ScreenSearch, Search: app.SearchState{Query: "absent"}, Library: app.LibraryState{Tracks: tracks}}, image.Pt(ScreenWidth, ScreenHeight)},
		{"search-empty-library-editing", app.AppState{Screen: app.ScreenSearch, Search: app.SearchState{Editing: true}}, image.Pt(ScreenWidth, ScreenHeight)},
		{"search-no-matches-editing", app.AppState{Screen: app.ScreenSearch, Search: app.SearchState{Query: "absent", Editing: true}, Library: app.LibraryState{Tracks: tracks}}, image.Pt(ScreenWidth, ScreenHeight)},
	}
	for _, preview := range states {
		file, err := os.Create(filepath.Join(directory, preview.name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(file, display.RenderSize(preview.state, preview.size)); err != nil {
			_ = file.Close()
			t.Fatalf("encode %s preview: %v", preview.name, err)
		}
		if err := file.Close(); err != nil {
			t.Fatalf("close %s preview: %v", preview.name, err)
		}
	}
}

func fontFaceForTest(t *testing.T) font.Face {
	t.Helper()
	display := newTestDisplay(t)
	return display.bodyFace
}

func hasControlBounds(controls []Control, bounds image.Rectangle) bool {
	for _, control := range controls {
		if control.Bounds == bounds {
			return true
		}
	}
	return false
}

func TestOnlineSearchControlsInEmptyLibrary(t *testing.T) {
	d := newTestDisplay(t)
	s := app.AppState{Screen: app.ScreenSearch, Search: app.SearchState{CatalogEnabled: true, Query: "piano", Editing: true}}
	if !hasControlEvent(Controls(s), app.CatalogRequested{}) {
		t.Fatal("missing online button")
	}
	s.Search.Online = true
	s.Search.Editing = false
	s.Search.Results = []music.Track{{ID: "a", Title: "A very long title with more than one line"}}
	d.Render(s)
	controls := Controls(s)
	download := app.DownloadRequested{TrackID: "a"}
	if !hasControlEvent(controls, app.LocalRequested{}) || !hasControlEvent(controls, download) {
		t.Fatal("missing local or download button")
	}
	for _, c := range controls {
		if _, ok := c.Event.(app.ItemActivated); ok {
			t.Fatal("online result activates local playback")
		}
	}
	s.Search.Results[0].MetadataOnly = true
	if hasControlEvent(Controls(s), download) {
		t.Fatal("metadata-only result has a download button")
	}
	s.Search.Results[0].MetadataOnly = false
	s.Search.Downloading = true
	if hasControlEvent(Controls(s), download) {
		t.Fatal("download still enabled")
	}
}
