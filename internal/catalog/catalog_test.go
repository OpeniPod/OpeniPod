package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/music"
)

func TestSearchReturnsDownloadableCC0AndMetadataOnlyItems(t *testing.T) {
	var metadataCalls atomic.Int32
	client := fixtureClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/advancedsearch.php":
			query := r.URL.Query().Get("q")
			for _, required := range []string{`mediatype:audio`, `title:"Blue"`, `title:"\"Note\""`} {
				if !strings.Contains(query, required) {
					t.Errorf("search query %q does not include %q", query, required)
				}
			}
			if strings.Contains(query, "licenseurl:") {
				t.Errorf("search query %q unexpectedly filters licenses", query)
			}
			_, _ = fmt.Fprint(w, `{"response":{"docs":[
				{"identifier":"cc0-http","title":"Morning","creator":"Band A"},
				{"identifier":"cc0-https","title":"Evening","creator":["Band B"]},
				{"identifier":"by-license","title":"Unlicensed"},
				{"identifier":"album","title":"Album"},
				{"identifier":"path/escape","title":"Invalid ID"}
			]}}`)
		case "/metadata/cc0-http":
			metadataCalls.Add(1)
			writeItem(w, "cc0-http", cc0HTTP, []string{"one.mp3"}, "Morning metadata", "Metadata band")
		case "/metadata/cc0-https":
			metadataCalls.Add(1)
			writeItem(w, "cc0-https", cc0HTTPS, []string{"evening.mp3"}, "Evening metadata", "Metadata band")
		case "/metadata/by-license":
			metadataCalls.Add(1)
			writeItem(w, "by-license", "https://creativecommons.org/publicdomain/zero/1.0/?source=unknown", []string{"unlicensed.mp3"}, "", "")
		case "/metadata/album":
			metadataCalls.Add(1)
			writeItem(w, "album", cc0HTTP, []string{"track-01.mp3", "track-02.mp3"}, "Album", "Band C")
		default:
			http.NotFound(w, r)
		}
	}))

	tracks, err := client.Search(context.Background(), `Blue "Note"`)
	if err != nil {
		t.Fatal(err)
	}
	if len(tracks) != 4 {
		t.Fatalf("Search returned %d tracks, want 4: %+v", len(tracks), tracks)
	}
	if tracks[0].ID != makeTrackID("cc0-http", "one.mp3") || tracks[0].Title != "Morning" || tracks[0].Artist != "Band A" {
		t.Fatalf("first track = %+v", tracks[0])
	}
	if tracks[1].ID != makeTrackID("cc0-https", "evening.mp3") || tracks[1].Artist != "Band B" {
		t.Fatalf("second track = %+v", tracks[1])
	}
	if tracks[0].MetadataOnly || !tracks[2].MetadataOnly || tracks[2].ID != "info:by-license" || tracks[2].Title != "Unlicensed" || tracks[2].Path != "" {
		t.Fatalf("third track = %+v, want metadata-only result", tracks[2])
	}
	if tracks[3].ID != "info:album" || tracks[3].Title != "Album" || tracks[3].Artist != "Band C" || tracks[3].Path != "" {
		t.Fatalf("fourth track = %+v, want metadata-only result", tracks[3])
	}
	if got := metadataCalls.Load(); got != 4 {
		t.Fatalf("metadata requests = %d, want 4", got)
	}
}

func TestSearchBoundsMetadataRequestsAndReportsTotalFailure(t *testing.T) {
	t.Run("request bound", func(t *testing.T) {
		var calls atomic.Int32
		client := fixtureClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/advancedsearch.php" {
				var docs strings.Builder
				docs.WriteString(`{"response":{"docs":[`)
				for i := 0; i < 20; i++ {
					if i > 0 {
						docs.WriteByte(',')
					}
					fmt.Fprintf(&docs, `{"identifier":"item-%02d"}`, i)
				}
				docs.WriteString(`]}}`)
				_, _ = w.Write([]byte(docs.String()))
				return
			}
			calls.Add(1)
			writeItem(w, filepath.Base(r.URL.Path), cc0HTTP, nil, "", "")
		}))
		if _, err := client.Search(context.Background(), "music"); err != nil {
			t.Fatal(err)
		}
		if got := calls.Load(); got != metadataLimit {
			t.Fatalf("metadata requests = %d, want maximum %d", got, metadataLimit)
		}
	})

	t.Run("bounded parallel metadata", func(t *testing.T) {
		var active, maxActive atomic.Int32
		client := fixtureClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/advancedsearch.php" {
				var docs strings.Builder
				docs.WriteString(`{"response":{"docs":[`)
				for i := 0; i < metadataLimit; i++ {
					if i > 0 {
						docs.WriteByte(',')
					}
					fmt.Fprintf(&docs, `{"identifier":"parallel-%02d"}`, i)
				}
				docs.WriteString(`]}}`)
				_, _ = w.Write([]byte(docs.String()))
				return
			}
			current := active.Add(1)
			for previous := maxActive.Load(); current > previous && !maxActive.CompareAndSwap(previous, current); previous = maxActive.Load() {
			}
			time.Sleep(10 * time.Millisecond)
			writeItem(w, filepath.Base(r.URL.Path), cc0HTTP, nil, "", "")
			active.Add(-1)
		}))
		if _, err := client.Search(context.Background(), "music"); err != nil {
			t.Fatal(err)
		}
		if got := maxActive.Load(); got < 2 || got > metadataConcurrency {
			t.Fatalf("maximum metadata requests in flight = %d, want 2..%d", got, metadataConcurrency)
		}
	})

	t.Run("all requests fail", func(t *testing.T) {
		client := fixtureClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/advancedsearch.php" {
				_, _ = fmt.Fprint(w, `{"response":{"docs":[{"identifier":"item-1"}]}}`)
				return
			}
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
		}))
		if _, err := client.Search(context.Background(), "music"); err == nil || !strings.Contains(err.Error(), "all archive metadata requests failed") {
			t.Fatalf("Search error = %v, want all metadata failures", err)
		}
	})
}

func TestSearchReturnsTracksWhenContextExpiresMidSearch(t *testing.T) {
	client := fixtureClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/advancedsearch.php" {
			_, _ = fmt.Fprint(w, `{"response":{"docs":[{"identifier":"first"},{"identifier":"second"}]}}`)
			return
		}
		if r.URL.Path == "/metadata/first" {
			writeItem(w, "first", cc0HTTP, []string{"one.mp3"}, "One", "Artist")
			return
		}
		<-r.Context().Done()
	}))

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	tracks, err := client.Search(ctx, "music")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Search error = %v, want deadline exceeded", err)
	}
	if len(tracks) != 1 || tracks[0].ID != makeTrackID("first", "one.mp3") {
		t.Fatalf("partial tracks = %+v", tracks)
	}
}

func TestDownloadUsesMetadataSafeURLAndNoClobber(t *testing.T) {
	const itemID = "item-1"
	const archiveFilename = "one % recording.mp3"
	var gotEscapedPath string
	var transfers int
	fixture := fixtureClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/metadata/" + itemID:
			writeItem(w, itemID, cc0HTTPS, []string{archiveFilename}, "", "")
		case "/download/" + itemID + "/" + archiveFilename:
			transfers++
			gotEscapedPath = r.URL.EscapedPath()
			data, err := os.ReadFile(filepath.Join("..", "library", "testdata", "valid.mp3"))
			if err != nil {
				t.Error(err)
				return
			}
			_, _ = w.Write(data)
		default:
			http.NotFound(w, r)
		}
	}))

	dir := t.TempDir()
	track := music.Track{
		ID:     makeTrackID(itemID, archiveFilename),
		Title:  "Song / with unsafe name",
		Artist: "Artist",
	}
	client := Client{Dir: dir, baseURL: archiveBase, httpClient: fixture.httpClient}
	if err := client.Download(context.Background(), track); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(gotEscapedPath, "one%20%25%20recording.mp3") {
		t.Fatalf("download path was double escaped or malformed: %q", gotEscapedPath)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || strings.ContainsAny(entries[0].Name(), `/\\`) || len(entries[0].Name()) > 255 {
		t.Fatalf("downloaded filenames = %+v", entries)
	}
	if err := client.Download(context.Background(), track); !errors.Is(err, os.ErrExist) {
		t.Fatalf("second Download error = %v, want os.ErrExist", err)
	}
	if transfers != 1 {
		t.Fatalf("duplicate download attempted %d transfers", transfers)
	}
}

func TestDownloadRejectsInvalidAudioWithoutPublishing(t *testing.T) {
	client := fixtureClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/metadata/") {
			writeItem(w, "item-1", cc0HTTP, []string{"one.mp3"}, "", "")
			return
		}
		_, _ = fmt.Fprint(w, "not an mp3")
	}))

	dir := t.TempDir()
	client.Dir = dir
	err := client.Download(context.Background(), music.Track{
		ID:    makeTrackID("item-1", "one.mp3"),
		Title: "Invalid audio",
	})
	if err == nil || !strings.Contains(err.Error(), "not a valid MP3") {
		t.Fatalf("Download error = %v, want MP3 validation error", err)
	}
	entries, readErr := os.ReadDir(dir)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if len(entries) != 0 {
		t.Fatalf("invalid download left files: %+v", entries)
	}
}

func TestIdentifiersFilenamesRedirectsAndBoundedResponses(t *testing.T) {
	for _, test := range []struct {
		name string
		url  string
		ok   bool
	}{
		{"archive root", "https://archive.org/metadata/a", true},
		{"archive subdomain", "https://ia801.us.archive.org/file", true},
		{"plain HTTP", "http://archive.org/file", false},
		{"lookalike host", "https://archive.org.attacker.test/file", false},
		{"credentials", "https://user@archive.org/file", false},
		{"nonstandard port", "https://archive.org:444/file", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			parsed, err := url.Parse(test.url)
			if err != nil {
				t.Fatal(err)
			}
			if got := safeArchiveRedirect(parsed); got != test.ok {
				t.Fatalf("safeArchiveRedirect(%q) = %v, want %v", test.url, got, test.ok)
			}
		})
	}
	for _, name := range []string{"song.mp3", "é - tune.MP3"} {
		if !validArchiveFilename(name) {
			t.Errorf("validArchiveFilename(%q) = false", name)
		}
	}
	for _, name := range []string{"../song.mp3", `a\b.mp3`, ".hidden.mp3", "song.wav", "line\nbreak.mp3"} {
		if validArchiveFilename(name) {
			t.Errorf("validArchiveFilename(%q) = true", name)
		}
	}
	longID := strings.Repeat("a", 200)
	name := localFilename(music.Track{Artist: strings.Repeat("音", 100), Title: strings.Repeat("曲", 100)}, longID)
	if len(name) > 255 || !json.Valid([]byte(fmt.Sprintf("%q", name))) {
		t.Fatalf("local filename is invalid or too long: bytes=%d", len(name))
	}
	if _, err := readBounded(strings.NewReader("12345"), 4); err == nil {
		t.Fatal("readBounded accepted an oversized body")
	}
}

func fixtureClient(t *testing.T, handler http.Handler) Client {
	t.Helper()
	client := &http.Client{Transport: fixtureRoundTripper(func(request *http.Request) (*http.Response, error) {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		response := recorder.Result()
		response.Request = request
		return response, nil
	})}
	return Client{baseURL: archiveBase, httpClient: client}
}

type fixtureRoundTripper func(*http.Request) (*http.Response, error)

func (roundTrip fixtureRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return roundTrip(request)
}

func writeItem(w http.ResponseWriter, identifier, license string, filenames []string, title, creator string) {
	files := make([]map[string]string, 0, len(filenames))
	for _, filename := range filenames {
		files = append(files, map[string]string{"name": filename, "format": "128Kbps MP3"})
	}
	data := map[string]any{
		"metadata": map[string]any{
			"identifier": identifier,
			"mediatype":  "audio",
			"title":      title,
			"creator":    creator,
			"licenseurl": license,
		},
		"files": files,
	}
	if err := json.NewEncoder(w).Encode(data); err != nil {
		panic(err)
	}
}

func TestArchiveQueryAcrossTitleAndArtist(t *testing.T) {
	const want = `mediatype:audio AND (title:"mayot" OR creator:"mayot") AND (title:"клип" OR creator:"клип")`
	for _, q := range []string{"mayot-клип", "mayot клип", "mayot — клип"} {
		if got := archiveQuery(q); got != want {
			t.Fatalf("%q: got %s", q, got)
		}
	}
}

func TestDeezerFallback(t *testing.T) {
	for _, status := range []int{200, 503} {
		client := fixtureClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Host == "archive.org" {
				w.WriteHeader(status)
				fmt.Fprint(w, `{"response":{"docs":[]}}`)
				return
			}
			if r.URL.Host != "api.deezer.com" || r.URL.Path != "/search" || r.URL.Query().Get("q") != "mayot клип" {
				t.Errorf("unexpected request %s", r.URL)
			}
			fmt.Fprint(w, `{"data":[{"id":123,"title":"Клип","artist":{"name":"MAYOT"}},{"id":0}]}`)
		}))
		tracks, err := client.Search(context.Background(), "mayot-клип")
		if err != nil || len(tracks) != 1 || tracks[0].Artist != "MAYOT" || tracks[0].Title != "Клип" || !tracks[0].MetadataOnly {
			t.Fatalf("fallback: %v %v", tracks, err)
		}
		if client.Download(context.Background(), tracks[0]) == nil {
			t.Fatal("metadata-only item accepted")
		}
	}
}
