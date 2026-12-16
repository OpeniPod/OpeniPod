package app

import (
	"context"
	"image"
	"maps"

	"github.com/OpeniPod/OpeniPod/internal/music"
)

const (
	trackArtworkVisibleRows = 12
	trackArtworkWindowSize  = trackArtworkVisibleRows + 2
)

func trackArtworkWindow(state AppState) []music.Track {
	tracks := state.Library.Tracks
	if state.Screen != ScreenTracks || len(tracks) == 0 {
		return nil
	}
	selected := clamp(state.Navigation.TrackIndex, 0, len(tracks)-1)
	start := max(0, selected-trackArtworkVisibleRows+1)
	if offset := state.Navigation.TrackScrollOffset; offset >= 0 && offset <= selected && selected-offset < trackArtworkVisibleRows {
		start = offset
	}
	return tracks[start:min(len(tracks), start+trackArtworkWindowSize)]
}

func (a *App) acceptTrackArtwork(artwork TrackArtworkLoaded) bool {
	if a.trackArtworkPending == artwork.TrackID {
		a.trackArtworkPending = ""
	}
	window := trackArtworkWindow(a.state)
	if len(window) == 0 || !a.wantsTrackArtwork(window, artwork.TrackID) {
		return false
	}
	if a.trackArtworkLoaded == nil {
		a.trackArtworkLoaded = make(map[music.TrackID]bool)
	}
	a.trackArtworkLoaded[artwork.TrackID] = true
	return artwork.Artwork != nil
}

func (a *App) wantsTrackArtwork(window []music.Track, id music.TrackID) bool {
	return id != "" && (trackIndex(window, id) >= 0 || a.state.Player.HasTrack && a.state.Player.Track.ID == id)
}

// Pick the next cover from the latest viewport after each decode. A fast scroll
// can leave one decode in flight, with no queue of covers for the old viewport.
func (a *App) requestTrackArtwork(ctx context.Context) {
	if a.loadArtwork == nil || a.workerResults == nil || ctx.Err() != nil {
		return
	}
	window := trackArtworkWindow(a.state)
	if len(window) == 0 {
		return
	}
	for id := range a.trackArtworkLoaded {
		if !a.wantsTrackArtwork(window, id) {
			delete(a.trackArtworkLoaded, id)
		}
	}
	for id := range a.state.Library.Artwork {
		if !a.wantsTrackArtwork(window, id) {
			artwork := maps.Clone(a.state.Library.Artwork)
			maps.DeleteFunc(artwork, func(id music.TrackID, _ image.Image) bool {
				return !a.wantsTrackArtwork(window, id)
			})
			a.state.Library.Artwork = artwork
			break
		}
	}
	if a.trackArtworkPending != "" {
		return
	}
	for _, track := range window {
		if track.ID != "" && !a.trackArtworkLoaded[track.ID] {
			a.loadTrackArtwork(ctx, track)
			return
		}
	}
	if id := a.state.Player.Track.ID; a.state.Player.HasTrack && id != "" && !a.trackArtworkLoaded[id] {
		if index := trackIndex(a.state.Library.Tracks, id); index >= 0 {
			a.loadTrackArtwork(ctx, a.state.Library.Tracks[index])
		}
	}
}

func (a *App) loadTrackArtwork(ctx context.Context, track music.Track) {
	a.trackArtworkPending = track.ID
	a.backgroundWorkers.Add(1)
	go func() {
		defer a.backgroundWorkers.Done()
		event := TrackArtworkLoaded{TrackID: track.ID, Artwork: a.loadArtwork(ctx, track)}
		select {
		case a.workerResults <- event:
		case <-ctx.Done():
		}
	}()
}
