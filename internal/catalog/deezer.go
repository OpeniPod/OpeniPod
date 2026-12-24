package catalog

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode"

	"github.com/OpeniPod/OpeniPod/internal/music"
)

// Only parse descriptive fields. Preview URLs are never used.
func (c Client) searchDeezer(ctx context.Context, query string) ([]music.Track, error) {
	words := strings.FieldsFunc(query, func(r rune) bool { return unicode.IsSpace(r) || unicode.Is(unicode.Dash, r) })
	target := &url.URL{Scheme: "https", Host: "api.deezer.com", Path: "/search", RawQuery: "limit=10&q=" + url.QueryEscape(strings.Join(words, " "))}
	var result struct {
		Data []struct {
			ID     int64
			Title  string
			Artist struct{ Name string }
		}
	}
	if err := c.getJSON(ctx, target, maxSearchBytes, &result); err != nil {
		return nil, err
	}
	if result.Data == nil {
		return nil, errors.New("invalid Deezer response")
	}
	var tracks []music.Track
	for _, song := range result.Data {
		if song.ID <= 0 || strings.TrimSpace(song.Title) == "" {
			continue
		}
		tracks = append(tracks, music.Track{ID: music.TrackID(fmt.Sprintf("deezer:%d", song.ID)), Title: song.Title, Artist: song.Artist.Name, MetadataOnly: true})
		if len(tracks) == metadataLimit {
			break
		}
	}
	return tracks, nil
}
