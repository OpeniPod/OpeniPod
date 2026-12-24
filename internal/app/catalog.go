package app

import (
	"context"
	"errors"
	"io/fs"
	"strings"

	"github.com/OpeniPod/OpeniPod/internal/music"
)

// Catalog results are never passed to the audio player. A completed
// download enters the normal library via the same refresh as local files.
type Catalog interface {
	Search(context.Context, string) ([]music.Track, error)
	Download(context.Context, music.Track) error
}

func WithCatalog(c Catalog) Option {
	return func(a *App) {
		a.catalog = c
		a.state.Search.CatalogEnabled = c != nil
	}
}

// CatalogRequested submits the current input, including text received since the last frame.
type CatalogRequested struct{}
type LocalRequested struct{}
type DownloadRequested struct{ TrackID music.TrackID }
type catalogJob struct {
	query string
	track music.Track
}
type catalogResult struct {
	job    catalogJob
	tracks []music.Track
	err    error
}

func (CatalogRequested) isEvent()  {}
func (LocalRequested) isEvent()    {}
func (DownloadRequested) isEvent() {}
func (catalogResult) isEvent()     {}
func (catalogJob) isCommand()      {}

func beginCatalog(s AppState) (AppState, []command) {
	v := &s.Search
	if s.Screen != ScreenSearch || !v.CatalogEnabled || v.Busy() || v.Online {
		return s, nil
	}
	if strings.TrimSpace(v.Query) == "" {
		v.Message = "Enter a title first"
		return s, nil
	}
	v.Online, v.Searching, v.Editing = true, true, false
	v.Results, v.Index, v.Message = nil, 0, "Searching online..."
	return s, []command{catalogJob{query: v.Query}}
}

func beginDownload(s AppState, id music.TrackID) (AppState, []command) {
	v := &s.Search
	if s.Screen != ScreenSearch || !v.Online || v.Busy() || s.Library.Refreshing || id == "" {
		return s, nil
	}
	i := trackIndex(v.Results, id)
	if i < 0 || v.Results[i].MetadataOnly {
		return s, nil
	}
	v.Index = i
	v.Downloading = true
	v.Message = "Downloading..."
	return s, []command{catalogJob{track: v.Results[i]}}
}

func finishCatalog(s AppState, r catalogResult) (AppState, []command) {
	v := &s.Search
	v.Searching, v.Downloading = false, false
	if r.job.track.ID != "" {
		if r.err != nil {
			v.Message = "Download failed"
			if errors.Is(r.err, fs.ErrExist) {
				v.Message = "Already downloaded"
			}
			return s, nil
		}
		v.Message = "Saved to Music"
		s.Library.Refreshing = true
		return s, []command{refreshLibrary{}}
	}
	if !v.Online || v.Query != r.job.query {
		return s, nil
	}
	switch {
	case len(r.tracks) > 0:
		v.Results = r.tracks
		v.Message = "Internet Archive"
		if strings.HasPrefix(string(r.tracks[0].ID), "deezer:") {
			v.Message = "Deezer · Info only"
		}
		if r.err != nil {
			v.Message = "Partial results"
		}
	case r.err != nil:
		v.Message = "Search failed. Check connection"
	default:
		v.Message = "No matches"
	}
	return s, nil
}

func (a *App) runCatalog(ctx context.Context, job catalogJob) {
	parent := ctx
	if job.track.ID == "" {
		ctx, a.cancelSearch = context.WithCancel(ctx)
	}
	a.backgroundWorkers.Add(1)
	go func() {
		defer a.backgroundWorkers.Done()
		r := catalogResult{job: job}
		if job.track.ID != "" {
			r.err = a.catalog.Download(ctx, job.track)
		} else {
			r.tracks, r.err = a.catalog.Search(ctx, job.query)
		}
		select {
		case a.workerResults <- r:
		case <-parent.Done():
		}
	}()
}
