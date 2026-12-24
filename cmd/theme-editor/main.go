// Command theme-editor runs a local browser-based editor for OpeniPod themes.
// Preview images use the same UI renderer as the player.
package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/OpeniPod/OpeniPod/internal/app"
	"github.com/OpeniPod/OpeniPod/internal/music"
	"github.com/OpeniPod/OpeniPod/internal/theme"
	"github.com/OpeniPod/OpeniPod/internal/ui"
)

const (
	defaultPort    = 8765
	previewScale   = 3
	minPreviewH    = 320
	maxPreviewH    = 720
	previewSeconds = 180
)

//go:embed editor.html
var editorFiles embed.FS

func main() {
	port := flag.Int("port", defaultPort, "local HTTP port (1..65535)")
	flag.Parse()
	if err := run(*port); err != nil {
		log.Fatal(err)
	}
}

func run(port int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("port %d is outside 1..65535", port)
	}
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", addr, err)
	}
	defer listener.Close()

	handler := newHandler()
	defer handler.Close()
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer stopCancel()
		_ = server.Shutdown(stopCtx)
	}()
	log.Printf("OpeniPod theme editor: http://%s/", addr)
	err = server.Serve(listener)
	cancel()
	<-shutdownDone
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

type editorHandler struct {
	previews previewRenderer
}

func newHandler() *editorHandler {
	return &editorHandler{}
}

func (h *editorHandler) Close() error {
	return h.previews.Close()
}

func (h *editorHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; connect-src 'self'; img-src 'self' blob: data:; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'; frame-ancestors 'none'")

	if !loopbackHost(r.Host) || !sameOrigin(r) {
		http.Error(w, "local editor only", http.StatusForbidden)
		return
	}
	switch r.URL.Path {
	case "/":
		if !allowMethod(w, r, http.MethodGet) {
			return
		}
		data, err := editorFiles.ReadFile("editor.html")
		if err != nil {
			http.Error(w, "editor unavailable", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(data)
	case "/default", "/cassette":
		if !allowMethod(w, r, http.MethodGet) {
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		value := theme.Default()
		if r.URL.Path == "/cassette" {
			value = theme.Cassette()
		}
		if err := theme.Encode(w, value); err != nil {
			log.Printf("serve theme preset: %v", err)
		}
	case "/validate":
		if !allowMethod(w, r, http.MethodPost) {
			return
		}
		t, ok := readTheme(w, r)
		if !ok {
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if err := theme.Encode(w, t); err != nil {
			log.Printf("serve validated theme: %v", err)
		}
	case "/preview", "/layout":
		if !allowMethod(w, r, http.MethodPost) {
			return
		}
		options, err := parsePreviewOptions(r.URL)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		t, ok := readTheme(w, r)
		if !ok {
			return
		}
		if r.Context().Err() != nil {
			return
		}
		if r.URL.Path == "/layout" {
			placements := ui.NowPlayingElements(previewState(t, options), options.height)
			data, err := json.Marshal(placements)
			if err != nil {
				http.Error(w, "failed to calculate preview layout", http.StatusInternalServerError)
				log.Printf("calculate preview layout: %v", err)
				return
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_, _ = w.Write(data)
			return
		}
		if err := h.servePreview(w, r, t, options); err != nil {
			if r.Context().Err() == nil {
				http.Error(w, "failed to render preview", http.StatusInternalServerError)
				log.Printf("render preview: %v", err)
			}
		}
	default:
		http.NotFound(w, r)
	}
}

func allowMethod(w http.ResponseWriter, r *http.Request, allowed string) bool {
	if r.Method == allowed {
		return true
	}
	w.Header().Set("Allow", allowed)
	http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	return false
}

func loopbackHost(hostPort string) bool {
	host := hostPort
	if strings.Contains(hostPort, ":") {
		var err error
		host, _, err = net.SplitHostPort(hostPort)
		if err != nil {
			return false
		}
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// Blocking foreign origins also avoids DNS-rebinding access from websites
// that resolve a public hostname to 127.0.0.1.
func sameOrigin(r *http.Request) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site == "cross-site" {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true // Native tools can use the API without browser Origin headers.
	}
	u, err := url.Parse(origin)
	return err == nil && u.Scheme == "http" && u.Host == r.Host &&
		u.User == nil && u.Path == "" && u.RawQuery == "" && u.Fragment == ""
}

func readTheme(w http.ResponseWriter, r *http.Request) (theme.Theme, bool) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		http.Error(w, "theme must be application/json", http.StatusUnsupportedMediaType)
		return theme.Theme{}, false
	}
	if r.ContentLength > theme.MaxThemeBytes {
		http.Error(w, "theme is too large", http.StatusRequestEntityTooLarge)
		return theme.Theme{}, false
	}
	r.Body = http.MaxBytesReader(w, r.Body, theme.MaxThemeBytes)
	defer r.Body.Close()
	t, err := theme.Decode(r.Body)
	if err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			http.Error(w, "theme is too large", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, err.Error(), http.StatusBadRequest)
		}
		return theme.Theme{}, false
	}
	return t, true
}

type previewOptions struct {
	screen   app.Screen
	status   app.PlaybackStatus
	height   int
	position time.Duration
	track    int
}

func parsePreviewOptions(u *url.URL) (previewOptions, error) {
	options := previewOptions{screen: app.ScreenNowPlaying, status: app.StatusPlaying, height: minPreviewH, position: 45 * time.Second}
	if len(u.RawQuery) > 512 {
		return options, errors.New("preview options are too long")
	}
	for key, values := range u.Query() {
		if len(values) != 1 {
			return options, fmt.Errorf("duplicate preview parameter %q", key)
		}
		switch key {
		case "screen":
			switch values[0] {
			case "tracks":
				options.screen = app.ScreenTracks
			case "playing":
				options.screen = app.ScreenNowPlaying
			default:
				return options, errors.New("screen must be tracks or playing")
			}
		case "status":
			switch values[0] {
			case "playing":
				options.status = app.StatusPlaying
			case "paused":
				options.status = app.StatusPaused
			default:
				return options, errors.New("status must be playing or paused")
			}
		case "height":
			h, err := strconv.Atoi(values[0])
			if err != nil || h < minPreviewH || h > maxPreviewH {
				return options, fmt.Errorf("height must be between %d and %d", minPreviewH, maxPreviewH)
			}
			options.height = h
		case "position_ms":
			ms, err := strconv.Atoi(values[0])
			if err != nil || ms < 0 || ms > previewSeconds*1000 {
				return options, fmt.Errorf("position_ms must be 0..%d", previewSeconds*1000)
			}
			options.position = time.Duration(ms) * time.Millisecond
		case "track":
			track, err := strconv.Atoi(values[0])
			if err != nil || track < 0 || track >= len(previewTracks) {
				return options, fmt.Errorf("track must be 0..%d", len(previewTracks)-1)
			}
			options.track = track
		default:
			return options, fmt.Errorf("unknown preview parameter %q", key)
		}
	}
	return options, nil
}

var previewTracks = []music.Track{
	{ID: "demo-aurora", Title: "Aurora", Artist: "OpeniPod Demo", Duration: 3 * time.Minute},
	{ID: "demo-afterglow", Title: "Afterglow in the City", Artist: "A Long Artist Name", Duration: 3 * time.Minute},
	{ID: "demo-motion", Title: "In Motion", Artist: "OpeniPod Demo", Duration: 3 * time.Minute},
}

func demoArtwork(track int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 96, 96))
	colors := [3]color.RGBA{{R: 45, G: 143, B: 174, A: 255}, {R: 195, G: 94, B: 75, A: 255}, {R: 95, G: 176, B: 122, A: 255}}
	base := colors[track]
	for y := 0; y < 96; y++ {
		for x := 0; x < 96; x++ {
			c := base
			if (x+y+track*12)%30 < 12 {
				c.R = uint8(int(c.R) * 3 / 5)
				c.G = uint8(int(c.G) * 3 / 5)
				c.B = uint8(int(c.B) * 3 / 5)
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func previewState(t theme.Theme, opt previewOptions) app.AppState {
	// Render a settled snapshot even at position zero. Only the player
	// animates the exported theme, which keeps its original motion setting.
	t.NowPlaying.Animate = false
	return app.AppState{
		ThemesEnabled: true,
		Artwork:       demoArtwork(opt.track),
		Themes:        []theme.Entry{{ID: "preview", Theme: t}},
		Settings:      app.SettingsState{ThemeID: "preview", Volume: 50},
		Screen:        opt.screen,
		Library:       app.LibraryState{Tracks: previewTracks},
		Navigation:    app.NavigationState{TrackIndex: opt.track},
		Player: app.PlayerState{
			Track: previewTracks[opt.track], HasTrack: true,
			Status: opt.status, Position: opt.position,
		},
	}
}

type previewSurface struct {
	mu      sync.Mutex
	display *ui.Display
}

type previewRenderer struct {
	tracks  previewSurface
	playing previewSurface
}

func (p *previewRenderer) render(t theme.Theme, opt previewOptions) ([]byte, error) {
	surface := &p.playing
	if opt.screen == app.ScreenTracks {
		surface = &p.tracks
	}
	surface.mu.Lock()
	defer surface.mu.Unlock()
	if surface.display == nil {
		display, err := ui.NewDisplay()
		if err != nil {
			return nil, err
		}
		surface.display = display
	}
	// Keep placements in player coordinates, including on high-DPI displays.
	logical := image.Pt(ui.ScreenWidth, opt.height)
	frame := surface.display.RenderPixels(previewState(t, opt), logical, logical.Mul(previewScale))
	var encoded bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&encoded, frame); err != nil {
		return nil, err
	}
	return encoded.Bytes(), nil
}

func (p *previewRenderer) Close() error {
	var result error
	for _, surface := range []*previewSurface{&p.tracks, &p.playing} {
		surface.mu.Lock()
		if surface.display != nil {
			result = errors.Join(result, surface.display.Close())
			surface.display = nil
		}
		surface.mu.Unlock()
	}
	return result
}

func (h *editorHandler) servePreview(w http.ResponseWriter, r *http.Request, t theme.Theme, opt previewOptions) error {
	data, err := h.previews.render(t, opt)
	if err != nil {
		return err
	}
	if r.Context().Err() != nil {
		return nil
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	// The browser may close a preview request while navigating away. Writing
	// an HTTP error after a partial PNG would emit a superfluous WriteHeader
	// and noisy broken-pipe logs, so client write failures are intentionally
	// ignored here.
	_, _ = w.Write(data)
	return nil
}
