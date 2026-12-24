// Package catalog searches Internet Archive and Deezer for metadata and downloads
// eligible individual MP3 recordings into a local music directory.
package catalog

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/OpeniPod/OpeniPod/internal/library"
	"github.com/OpeniPod/OpeniPod/internal/music"
)

const (
	searchLimit         = 50
	metadataLimit       = 10
	metadataConcurrency = 3
	maxSearchBytes      = 1 << 20
	maxMetadataBytes    = 4 << 20
	maxDownloadBytes    = 100 << 20
	searchTimeout       = 18 * time.Second
	downloadTimeout     = 90 * time.Second
	httpRequestTimeout  = 20 * time.Second
	archiveBase         = "https://archive.org"
	trackIDSeparator    = "::"
)

const (
	cc0HTTP  = "http://creativecommons.org/publicdomain/zero/1.0/"
	cc0HTTPS = "https://creativecommons.org/publicdomain/zero/1.0/"
)

// Client searches archive.org and downloads accepted tracks to Dir. Dir must
// already exist and must be a real directory.
type Client struct {
	Dir string

	// These fields are kept private so production requests always use the
	// configured HTTPS services. Tests in this package use a local fixture.
	baseURL    string
	httpClient *http.Client
}

// Search tries Deezer metadata when the archive is unavailable or has no matches.
func (c Client) Search(ctx context.Context, query string) ([]music.Track, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, errors.New("catalog search query is empty")
	}
	if !utf8.ValidString(query) || utf8.RuneCountInString(query) > 200 {
		return nil, errors.New("catalog search query is invalid or too long")
	}
	for _, r := range query {
		if unicode.IsControl(r) {
			return nil, errors.New("catalog search query contains control characters")
		}
	}

	ctx, cancel := context.WithTimeout(ctx, searchTimeout)
	defer cancel()

	archiveCtx, stop := context.WithTimeout(ctx, 8*time.Second)
	tracks, archiveErr := c.searchArchive(archiveCtx, query)
	stop()
	if len(tracks) > 0 || ctx.Err() != nil {
		return tracks, archiveErr
	}
	tracks, err := c.searchDeezer(ctx, query)
	if len(tracks) == 0 {
		return nil, errors.Join(archiveErr, err)
	}
	return tracks, nil
}

func (c Client) searchArchive(ctx context.Context, query string) ([]music.Track, error) {
	searchURL, err := c.endpoint("/advancedsearch.php")
	if err != nil {
		return nil, err
	}
	params := searchURL.Query()
	params.Set("q", archiveQuery(query))
	params.Set("rows", fmt.Sprint(searchLimit))
	params.Set("page", "1")
	params.Set("output", "json")
	for _, field := range []string{"identifier", "title", "creator"} {
		params.Add("fl[]", field)
	}
	searchURL.RawQuery = params.Encode()

	var result searchResponse
	if err := c.getJSON(ctx, searchURL, maxSearchBytes, &result); err != nil {
		return nil, fmt.Errorf("search Internet Archive: %w", err)
	}

	candidates := make([]searchDoc, 0, metadataLimit)
	seenIdentifiers := make(map[string]struct{}, metadataLimit)
	for _, doc := range result.Response.Docs {
		if !validIdentifier(doc.Identifier) {
			continue
		}
		if _, ok := seenIdentifiers[doc.Identifier]; ok {
			continue
		}
		seenIdentifiers[doc.Identifier] = struct{}{}
		candidates = append(candidates, doc)
		if len(candidates) == metadataLimit {
			break
		}
	}
	if len(candidates) == 0 {
		return []music.Track{}, nil
	}

	// Resolve a small page in parallel without changing the catalog order.
	// Each worker writes only its assigned slots. Read them after Wait.
	type resolution struct {
		item itemResponse
		err  error
	}
	resolved := make([]resolution, len(candidates))
	jobs := make(chan int, len(candidates))
	for i := range candidates {
		jobs <- i
	}
	close(jobs)
	var workers sync.WaitGroup
	for range min(metadataConcurrency, len(candidates)) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for i := range jobs {
				resolved[i].item, resolved[i].err = c.itemMetadata(ctx, candidates[i].Identifier)
			}
		}()
	}
	workers.Wait()

	tracks := make([]music.Track, 0, len(candidates))
	successes := 0
	for i, doc := range candidates {
		if resolved[i].err != nil {
			continue
		}
		successes++
		item := resolved[i].item
		title := firstText(doc.Title, item.Metadata.Title)
		if title == "" {
			title = doc.Identifier
		}
		track := music.Track{
			Title:  title,
			Artist: firstText(doc.Creator, item.Metadata.Creator, item.Metadata.Artist),
		}
		if filename, ok := item.singleMP3(); item.eligible() && ok {
			track.ID = makeTrackID(doc.Identifier, filename)
		} else {
			track.MetadataOnly = true
			track.ID = music.TrackID("info:" + doc.Identifier)
		}
		tracks = append(tracks, track)
	}
	if err := ctx.Err(); err != nil {
		return tracks, err
	}
	if successes == 0 {
		return nil, fmt.Errorf("all archive metadata requests failed: %w", resolved[0].err)
	}
	return tracks, nil
}

// Download rechecks the archive metadata and writes the selected MP3 with an
// atomic no-clobber link into Dir. Track title and artist are used only to
// make a safe local filename; the archive item and MP3 name come from ID.
func (c Client) Download(ctx context.Context, track music.Track) error {
	itemID, filename, ok := parseTrackID(track.ID)
	if !ok {
		return errors.New("invalid archive track ID")
	}
	if err := validateMusicDir(c.Dir); err != nil {
		return err
	}

	// Skip repeat transfers. The final link still protects against racing writers.
	destination := filepath.Join(c.Dir, localFilename(track, itemID))
	if _, err := os.Lstat(destination); err == nil {
		return os.ErrExist
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()

	metadata, err := c.itemMetadata(ctx, itemID)
	if err != nil {
		return fmt.Errorf("read archive item metadata: %w", err)
	}
	if !metadata.eligible() {
		return errors.New("archive item is not an eligible CC0 audio recording")
	}
	selected, ok := metadata.singleMP3()
	if !ok || selected != filename {
		return errors.New("archive item does not contain this single MP3 recording")
	}

	downloadURL, err := c.endpoint("/download/" + itemID + "/" + filename)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL.String(), nil)
	if err != nil {
		return fmt.Errorf("create archive download request: %w", err)
	}
	response, err := c.client().Do(request)
	if err != nil {
		return fmt.Errorf("download archive MP3: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("download archive MP3: unexpected HTTP status %s", response.Status)
	}
	if response.ContentLength > maxDownloadBytes {
		return fmt.Errorf("archive MP3 exceeds %d bytes", maxDownloadBytes)
	}

	temp, err := os.CreateTemp(c.Dir, ".openipod-download-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary music file: %w", err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)

	n, copyErr := io.Copy(temp, io.LimitReader(response.Body, maxDownloadBytes+1))
	if copyErr != nil {
		_ = temp.Close()
		return fmt.Errorf("write temporary music file: %w", copyErr)
	}
	if n == 0 {
		_ = temp.Close()
		return errors.New("archive MP3 is empty")
	}
	if n > maxDownloadBytes {
		_ = temp.Close()
		return fmt.Errorf("archive MP3 exceeds %d bytes", maxDownloadBytes)
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return fmt.Errorf("sync temporary music file: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close temporary music file: %w", err)
	}
	if err := validateMP3(ctx, tempName); err != nil {
		return fmt.Errorf("archive file is not a valid MP3: %w", err)
	}

	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Link(tempName, destination); err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("%w: music file already exists: %s", os.ErrExist, filepath.Base(destination))
		}
		return fmt.Errorf("publish music file: %w", err)
	}
	return nil
}

func (c Client) itemMetadata(ctx context.Context, identifier string) (itemResponse, error) {
	if !validIdentifier(identifier) {
		return itemResponse{}, errors.New("invalid archive identifier")
	}
	itemURL, err := c.endpoint("/metadata/" + url.PathEscape(identifier))
	if err != nil {
		return itemResponse{}, err
	}
	var result itemResponse
	if err := c.getJSON(ctx, itemURL, maxMetadataBytes, &result); err != nil {
		return itemResponse{}, err
	}
	if result.Metadata.Identifier != identifier {
		return itemResponse{}, errors.New("archive metadata identifier mismatch")
	}
	return result, nil
}

func (c Client) getJSON(ctx context.Context, target *url.URL, maxBytes int64, destination any) error {
	ctx, cancel := context.WithTimeout(ctx, httpRequestTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return fmt.Errorf("create catalog request: %w", err)
	}
	request.Header.Set("Accept", "application/json")
	response, err := c.client().Do(request)
	if err != nil {
		return fmt.Errorf("request catalog metadata: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("catalog request returned HTTP status %s", response.Status)
	}
	data, err := readBounded(response.Body, maxBytes)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, destination); err != nil {
		return fmt.Errorf("decode catalog response: %w", err)
	}
	return nil
}

func (c Client) endpoint(path string) (*url.URL, error) {
	base := c.baseURL
	if base == "" {
		base = archiveBase
	}
	parsed, err := url.Parse(base)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" || parsed.User != nil {
		return nil, errors.New("invalid archive service endpoint")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/") + path
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed, nil
}

func (c Client) client() *http.Client {
	if c.httpClient != nil {
		return c.httpClient
	}
	return &http.Client{
		Timeout: downloadTimeout,
		CheckRedirect: func(request *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many archive redirects")
			}
			if via[0].URL.Host != "archive.org" || !safeArchiveRedirect(request.URL) {
				return errors.New("archive redirect target is not an HTTPS archive.org host")
			}
			return nil
		},
	}
}

func archiveQuery(query string) string {
	// Match artist and title across fields, including "artist – title".
	parts := strings.FieldsFunc(query, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.Is(unicode.Dash, r)
	})
	if len(parts) == 0 {
		parts = []string{query}
	}
	for i, part := range parts {
		part = strings.ReplaceAll(part, `\`, `\\`)
		part = strings.ReplaceAll(part, `"`, `\"`)
		parts[i] = `(title:"` + part + `" OR creator:"` + part + `")`
	}
	return "mediatype:audio AND " + strings.Join(parts, " AND ")
}

func safeArchiveRedirect(target *url.URL) bool {
	if target == nil || target.Scheme != "https" || target.User != nil {
		return false
	}
	if target.Port() != "" && target.Port() != "443" {
		return false
	}
	host := strings.ToLower(target.Hostname())
	return host == "archive.org" || strings.HasSuffix(host, ".archive.org")
}

func validIdentifier(identifier string) bool {
	if len(identifier) < 1 || len(identifier) > 200 {
		return false
	}
	for _, r := range identifier {
		if !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') &&
			!(r >= '0' && r <= '9') && r != '.' && r != '_' && r != '-' {
			return false
		}
	}
	return identifier != "." && identifier != ".."
}

func makeTrackID(identifier, filename string) music.TrackID {
	return music.TrackID(identifier + trackIDSeparator + base64.RawURLEncoding.EncodeToString([]byte(filename)))
}

func parseTrackID(id music.TrackID) (string, string, bool) {
	parts := strings.SplitN(string(id), trackIDSeparator, 2)
	if len(parts) != 2 || !validIdentifier(parts[0]) || parts[1] == "" {
		return "", "", false
	}
	filenameBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", "", false
	}
	filename := string(filenameBytes)
	if !validArchiveFilename(filename) {
		return "", "", false
	}
	return parts[0], filename, true
}

func validArchiveFilename(filename string) bool {
	if len(filename) == 0 || len(filename) > 255 || !utf8.ValidString(filename) ||
		strings.HasPrefix(filename, ".") || strings.TrimSpace(filename) != filename ||
		strings.ContainsAny(filename, `/\`) || !strings.EqualFold(filepath.Ext(filename), ".mp3") {
		return false
	}
	for _, r := range filename {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func validateMusicDir(dir string) error {
	if strings.TrimSpace(dir) == "" {
		return errors.New("music directory is empty")
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("inspect music directory: %w", err)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("music path is not a real directory")
	}
	return nil
}

func localFilename(track music.Track, identifier string) string {
	artist := safeNamePart(track.Artist, 48)
	title := safeNamePart(track.Title, 72)
	if artist == "" {
		artist = "Unknown artist"
	}
	if title == "" {
		title = "Untitled"
	}
	suffix := " [" + identifier + "].mp3"
	prefix := strings.TrimRight(truncateBytes(artist+" - "+title, 255-len(suffix)), " ._-")
	if prefix == "" {
		prefix = truncateBytes("Track", 255-len(suffix))
	}
	return prefix + suffix
}

func safeNamePart(value string, maxRunes int) string {
	var b strings.Builder
	lastUnderscore := false
	for _, r := range value {
		if b.Len() > maxRunes*4 {
			break
		}
		if unicode.IsLetter(r) || unicode.IsNumber(r) || r == '-' || r == '_' || r == '.' || r == '(' || r == ')' {
			b.WriteRune(r)
			lastUnderscore = false
		} else if !lastUnderscore {
			b.WriteByte('_')
			lastUnderscore = true
		}
	}
	value = strings.Trim(b.String(), " ._-")
	return truncateRunes(value, maxRunes)
}

func truncateRunes(value string, limit int) string {
	if utf8.RuneCountInString(value) <= limit {
		return value
	}
	runes := []rune(value)
	return string(runes[:limit])
}

func truncateBytes(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	if limit <= 0 {
		return ""
	}
	for limit > 0 && !utf8.ValidString(value[:limit]) {
		limit--
	}
	return value[:limit]
}

func readBounded(reader io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, fmt.Errorf("read archive response: %w", err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("archive response exceeds %d bytes", limit)
	}
	return data, nil
}

func validateMP3(ctx context.Context, path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return library.CheckMP3(ctx, file)
}

type searchResponse struct {
	Response struct {
		Docs []searchDoc `json:"docs"`
	} `json:"response"`
}

type searchDoc struct {
	Identifier string       `json:"identifier"`
	Title      flexibleText `json:"title"`
	Creator    flexibleText `json:"creator"`
}

type itemResponse struct {
	Metadata itemMetadata `json:"metadata"`
	Files    []itemFile   `json:"files"`
}

type itemMetadata struct {
	Identifier string       `json:"identifier"`
	MediaType  flexibleText `json:"mediatype"`
	Title      flexibleText `json:"title"`
	Creator    flexibleText `json:"creator"`
	Artist     flexibleText `json:"artist"`
	LicenseURL string       `json:"licenseurl"`
}

type itemFile struct {
	Name    string          `json:"name"`
	Format  flexibleText    `json:"format"`
	Private json.RawMessage `json:"private"`
}

func (metadata itemResponse) eligible() bool {
	mediaType := strings.ToLower(firstText(metadata.Metadata.MediaType))
	return mediaType == "audio" &&
		(metadata.Metadata.LicenseURL == cc0HTTP || metadata.Metadata.LicenseURL == cc0HTTPS)
}

func (metadata itemResponse) singleMP3() (string, bool) {
	var filename string
	seen := make(map[string]struct{})
	for _, file := range metadata.Files {
		if !validArchiveFilename(file.Name) || isPrivate(file.Private) {
			continue
		}
		format := strings.ToLower(firstText(file.Format))
		if format != "" && !strings.Contains(format, "mp3") {
			continue
		}
		if _, ok := seen[file.Name]; ok {
			continue
		}
		seen[file.Name] = struct{}{}
		if filename != "" {
			return "", false
		}
		filename = file.Name
	}
	return filename, filename != ""
}

func isPrivate(value json.RawMessage) bool {
	if len(value) == 0 || string(value) == "null" {
		return false
	}
	var boolean bool
	if json.Unmarshal(value, &boolean) == nil {
		return boolean
	}
	var text string
	if json.Unmarshal(value, &text) == nil {
		switch strings.ToLower(strings.TrimSpace(text)) {
		case "true", "1", "yes":
			return true
		}
	}
	return false
}

type flexibleText []string

func (value *flexibleText) UnmarshalJSON(data []byte) error {
	var single string
	if err := json.Unmarshal(data, &single); err == nil {
		*value = []string{single}
		return nil
	}
	var multiple []string
	if err := json.Unmarshal(data, &multiple); err != nil {
		return err
	}
	*value = multiple
	return nil
}

func firstText(values ...flexibleText) string {
	for _, group := range values {
		for _, value := range group {
			if value = strings.TrimSpace(value); value != "" {
				return value
			}
		}
	}
	return ""
}
