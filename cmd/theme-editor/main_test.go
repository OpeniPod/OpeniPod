package main

import (
	"bytes"
	"encoding/json"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/theme"
	"github.com/OpeniPod/OpeniPod/internal/ui"
)

func encodedDefault(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := theme.Encode(&buf, theme.Default()); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func editorRequest(method, path string, body []byte) *http.Request {
	request := httptest.NewRequest(method, "http://127.0.0.1:8765"+path, bytes.NewReader(body))
	if method == http.MethodPost {
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", "http://127.0.0.1:8765")
	}
	return request
}

func serve(t *testing.T, request *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	result := httptest.NewRecorder()
	handler := newHandler()
	handler.ServeHTTP(result, request)
	if err := handler.Close(); err != nil {
		t.Errorf("close editor handler: %v", err)
	}
	return result
}

func TestEditorRootAndDefault(t *testing.T) {
	root := serve(t, editorRequest(http.MethodGet, "/", nil))
	if root.Code != http.StatusOK || !strings.Contains(root.Body.String(), "OpeniPod Theme Studio") ||
		!strings.Contains(root.Body.String(), "id=\"playing-img\"") ||
		!strings.Contains(root.Body.String(), "id=\"tracks-img\"") ||
		!strings.Contains(root.Body.String(), "id=\"position-element\"") {
		t.Fatalf("editor root failed: status=%d html=%q", root.Code, root.Body.String())
	}
	if root.Header().Get("Content-Security-Policy") == "" {
		t.Fatal("root missing Content Security Policy")
	}
	response := serve(t, editorRequest(http.MethodGet, "/default", nil))
	if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "application/json; charset=utf-8" {
		t.Fatalf("default theme status/content type: %d / %s", response.Code, response.Header().Get("Content-Type"))
	}
	got, err := theme.Decode(response.Body)
	if err != nil || !reflect.DeepEqual(got, theme.Default()) {
		t.Fatalf("default theme response: %v %+v", err, got)
	}
	cassette := serve(t, editorRequest(http.MethodGet, "/cassette", nil))
	gotCassette, err := theme.Decode(cassette.Body)
	if cassette.Code != http.StatusOK || err != nil || !reflect.DeepEqual(gotCassette, theme.Cassette()) {
		t.Fatalf("cassette preset response: status=%d err=%v theme=%+v", cassette.Code, err, gotCassette)
	}
	validation := serve(t, editorRequest(http.MethodPost, "/validate", encodedDefault(t)))
	if validation.Code != http.StatusOK {
		t.Fatalf("validate default: %d %q", validation.Code, validation.Body.String())
	}
	validated, err := theme.Decode(validation.Body)
	if err != nil || !reflect.DeepEqual(validated, theme.Default()) {
		t.Fatalf("validated theme changed: %v %+v", err, validated)
	}
}

func TestEditorDesignsLoadInPlayer(t *testing.T) {
	for _, preset := range []string{"vinyl", "cassette"} {
		endpoint := "/default"
		if preset == "cassette" {
			endpoint = "/cassette"
		}
		base, err := theme.Decode(serve(t, editorRequest(http.MethodGet, endpoint, nil)).Body)
		if err != nil {
			t.Fatal(err)
		}
		for _, artwork := range []string{"vinyl", "cassette", "cover", "none"} {
			t.Run(preset+"/"+artwork, func(t *testing.T) {
				design := base
				design.NowPlaying.Artwork = artwork
				if design.UsesCassetteBackground() != base.UsesCassetteBackground() {
					design.BackgroundStyle = preset
				}
				data, err := json.Marshal(design)
				if err != nil {
					t.Fatal(err)
				}
				export := serve(t, editorRequest(http.MethodPost, "/validate", data))
				if export.Code != http.StatusOK {
					t.Fatal(export.Body.String())
				}
				dir := t.TempDir()
				if err := os.WriteFile(filepath.Join(dir, "studio.json"), export.Body.Bytes(), 0o600); err != nil {
					t.Fatal(err)
				}
				entries, err := theme.LoadPlayerThemes(dir)
				if err != nil || len(entries) != 2 || entries[1].ID != "studio" || !reflect.DeepEqual(entries[1].Theme, design) {
					t.Fatalf("player did not load exported design: %v, %v", entries, err)
				}
				if entries[1].Theme.UsesCassetteBackground() != (preset == "cassette") {
					t.Fatal("player changed the preset background")
				}
			})
		}
	}
}

func TestEditorPreviewUsesRendererForBothScreens(t *testing.T) {
	payload := encodedDefault(t)
	for _, tc := range []struct {
		name, query   string
		width, height int
	}{
		{"playing 320", "screen=playing&status=playing&height=320&position_ms=45000&track=1", 720, 960},
		{"paused 480", "screen=playing&status=paused&height=480&position_ms=30000&track=0", 720, 1440},
		{"tracks 640", "screen=tracks&status=playing&height=640&position_ms=0&track=2", 720, 1920},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := serve(t, editorRequest(http.MethodPost, "/preview?"+tc.query, payload))
			if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "image/png" {
				t.Fatalf("preview status/type = %d / %q: %s", response.Code, response.Header().Get("Content-Type"), response.Body.String())
			}
			config, err := png.DecodeConfig(bytes.NewReader(response.Body.Bytes()))
			if err != nil || config.Width != tc.width || config.Height != tc.height {
				t.Fatalf("preview PNG = %dx%d, err=%v, want %dx%d", config.Width, config.Height, err, tc.width, tc.height)
			}
		})
	}
	playing := serve(t, editorRequest(http.MethodPost, "/preview?screen=playing", payload))
	tracks := serve(t, editorRequest(http.MethodPost, "/preview?screen=tracks", payload))
	if bytes.Equal(playing.Body.Bytes(), tracks.Body.Bytes()) {
		t.Fatal("Tracks and Now Playing previews are identical")
	}
}

func TestEditorLayoutReturnsActualRendererPlacements(t *testing.T) {
	handler := newHandler()
	defer handler.Close()
	request := editorRequest(http.MethodPost,
		"/layout?screen=playing&status=paused&height=480&position_ms=45000&track=1", encodedDefault(t))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "application/json; charset=utf-8" {
		t.Fatalf("layout status/type = %d / %q: %s", response.Code, response.Header().Get("Content-Type"), response.Body.String())
	}
	var got []ui.Placement
	if err := json.NewDecoder(response.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	want := ui.NowPlayingElements(previewState(theme.Default(), previewOptions{
		screen: app.ScreenNowPlaying, status: app.StatusPaused, height: 480,
		position: 45 * time.Second, track: 1,
	}), 480)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("layout placements = %+v, want renderer placements %+v", got, want)
	}
}

func TestEditorShowsStillArtworkWithoutChangingPlayerMotion(t *testing.T) {
	for _, preset := range []theme.Theme{theme.Default(), theme.Cassette()} {
		state := previewState(preset, previewOptions{screen: app.ScreenNowPlaying, status: app.StatusPlaying})
		if state.Themes[0].Theme.NowPlaying.Animate || !preset.NowPlaying.Animate {
			t.Errorf("%s: expected a static preview and an animated player preset", preset.Name)
		}
		if state.Player.Status != app.StatusPlaying {
			t.Errorf("%s: preview lost the playing controls", preset.Name)
		}
	}
}

func TestEditorPreviewAppliesThemeAndPlaybackState(t *testing.T) {
	base := theme.Default()
	changed := theme.Default()
	changed.Colors.Background = "#00AA00"
	changed.NowPlaying.Artwork = "vinyl"
	changed.NowPlaying.VinylColor = "#EE3399"
	encode := func(value theme.Theme) []byte {
		t.Helper()
		var b bytes.Buffer
		if err := theme.Encode(&b, value); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	preview := func(screen, status string, value theme.Theme) color.Color {
		t.Helper()
		response := serve(t, editorRequest(http.MethodPost,
			"/preview?screen="+screen+"&status="+status+"&height=320", encode(value)))
		if response.Code != http.StatusOK {
			t.Fatalf("preview status = %d: %s", response.Code, response.Body.String())
		}
		img, err := png.Decode(bytes.NewReader(response.Body.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		return img.At(0, 100)
	}
	for _, screen := range []string{"tracks", "playing"} {
		before := preview(screen, "playing", base)
		after := preview(screen, "playing", changed)
		if before == after {
			t.Errorf("%s background did not respond to changed theme colors", screen)
		}
	}
	paused := serve(t, editorRequest(http.MethodPost, "/preview?status=paused", encode(changed)))
	playing := serve(t, editorRequest(http.MethodPost, "/preview?status=playing", encode(changed)))
	if bytes.Equal(paused.Body.Bytes(), playing.Body.Bytes()) {
		t.Fatal("paused/playing state did not change Now Playing preview")
	}
}

func TestEditorRejectsInvalidThemePayloads(t *testing.T) {
	payload := encodedDefault(t)
	cases := []struct {
		name, path string
		body       []byte
		mediaType  string
		status     int
	}{
		{"unknown background", "/validate", bytes.Replace(payload, []byte(`"name":`), []byte(`"background_style":"unknown","name":`), 1), "application/json", 400},
		{"invalid JSON", "/validate", []byte(`{"broken":true}`), "application/json", 400},
		{"unknown field", "/preview", bytes.Replace(payload, []byte(`"name":`), []byte(`"unknown":true,"name":`), 1), "application/json", 400},
		{"trailing JSON", "/validate", append(bytes.Clone(payload), []byte(`{}`)...), "application/json", 400},
		{"too large", "/preview", bytes.Repeat([]byte(" "), theme.MaxThemeBytes+1), "application/json", 413},
		{"invalid content type", "/validate", payload, "text/plain", 415},
		{"missing body", "/preview", nil, "application/json", 400},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request := editorRequest(http.MethodPost, tc.path, tc.body)
			request.Header.Set("Content-Type", tc.mediaType)
			result := serve(t, request)
			if result.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", result.Code, tc.status, result.Body.String())
			}
		})
	}
}

func TestEditorRejectsInvalidPreviewOptions(t *testing.T) {
	payload := encodedDefault(t)
	for _, query := range []string{
		"screen=other", "status=stopped", "height=1000", "height=-100",
		"height=blah", "position_ms=-1", "position_ms=180001",
		"track=3", "track=bad", "screen=playing&screen=tracks", "unexpected=value",
	} {
		t.Run(query, func(t *testing.T) {
			response := serve(t, editorRequest(http.MethodPost, "/preview?"+query, payload))
			if response.Code != http.StatusBadRequest {
				t.Fatalf("invalid preview query %q status = %d, response %s", query, response.Code, response.Body.String())
			}
		})
	}
}

func TestEditorRejectsForeignOriginAndHost(t *testing.T) {
	validPayload := encodedDefault(t)
	for _, tc := range []struct {
		name   string
		modify func(*http.Request)
	}{
		{"foreign origin", func(r *http.Request) { r.Header.Set("Origin", "http://evil.example:8765") }},
		{"origin null", func(r *http.Request) { r.Header.Set("Origin", "null") }},
		{"cross site fetch", func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }},
		{"rebound hostname", func(r *http.Request) { r.Host = "evil.example:8765" }},
		{"origin port mismatch", func(r *http.Request) { r.Header.Set("Origin", "http://127.0.0.1:8766") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := editorRequest(http.MethodPost, "/preview", validPayload)
			tc.modify(request)
			response := serve(t, request)
			if response.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want forbidden", response.Code)
			}
		})
	}
}

func TestEditorDisallowsUnexpectedMethodsAndPaths(t *testing.T) {
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{http.MethodPost, "/", http.StatusMethodNotAllowed},
		{http.MethodGet, "/preview", http.StatusMethodNotAllowed},
		{http.MethodGet, "/validate", http.StatusMethodNotAllowed},
		{http.MethodGet, "/layout", http.StatusMethodNotAllowed},
		{http.MethodPost, "/default", http.StatusMethodNotAllowed},
		{http.MethodPost, "/cassette", http.StatusMethodNotAllowed},
		{http.MethodGet, "/not-found", http.StatusNotFound},
	} {
		result := serve(t, editorRequest(tc.method, tc.path, nil))
		if result.Code != tc.status {
			t.Errorf("%s %s: %d, want %d", tc.method, tc.path, result.Code, tc.status)
		}
	}
}

func TestEditorServerRejectsInvalidPort(t *testing.T) {
	for _, port := range []int{0, -1, 65536} {
		if err := run(port); err == nil {
			t.Fatalf("run(%d) accepted invalid port", port)
		}
	}
}

// Keep /validate's JSON usable directly in a browser editor.
func TestEditorValidateReturnsJSONDocument(t *testing.T) {
	response := serve(t, editorRequest(http.MethodPost, "/validate", encodedDefault(t)))
	var doc map[string]any
	if err := json.NewDecoder(response.Body).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	if doc["name"] != "Vinyl" || response.Code != 200 {
		t.Fatalf("validated doc = %+v, status %d", doc, response.Code)
	}
}

func TestEditorPreviewBodyIsComplete(t *testing.T) {
	response := serve(t, editorRequest(http.MethodPost, "/preview?screen=playing", encodedDefault(t)))
	data := response.Body.Bytes()
	if _, err := png.Decode(bytes.NewReader(data)); err != nil {
		t.Fatalf("not a decodable PNG: %v", err)
	}
	if length := response.Header().Get("Content-Length"); length == "" {
		t.Fatal("missing Content-Length")
	}
	if _, err := io.Copy(io.Discard, response.Body); err != nil {
		t.Fatal(err)
	}
}
