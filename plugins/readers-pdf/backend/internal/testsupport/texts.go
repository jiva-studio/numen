package testsupport

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// Texts records the versions the plugin puts, and lists the versions and reads the pages a test sets. The cursor of a
// page is its number.
type Texts struct {
	*callErrors
	mu       sync.Mutex
	puts     []host.TextPut
	listings map[string]host.TextVersionList
	pages    map[string][][]domain.TextSegment
	cursors  []string
}

func newTexts() *Texts {
	return &Texts{
		callErrors: newCallErrors(), mu: sync.Mutex{}, puts: nil, listings: map[string]host.TextVersionList{},
		pages: map[string][][]domain.TextSegment{}, cursors: nil,
	}
}

// SetVersions sets the versions of the file, with the first one as the live one.
func (x *Texts) SetVersions(path string, versions ...domain.TextVersion) {
	listing := host.TextVersionList{Versions: versions, Live: versions[0].GetID()}
	x.SetListing(path, listing)
}

func (x *Texts) SetListing(path string, listing host.TextVersionList) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.listings[path] = listing
}

// SetPages sets the pages of the live version of the file.
func (x *Texts) SetPages(path string, pages ...[]domain.TextSegment) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.pages[path] = pages
}

// ListPuts returns the versions put, in order.
func (x *Texts) ListPuts() []host.TextPut {
	x.mu.Lock()
	defer x.mu.Unlock()
	return slices.Clone(x.puts)
}

// ListCursors returns the cursors of the pages read, in order.
func (x *Texts) ListCursors() []string {
	x.mu.Lock()
	defer x.mu.Unlock()
	return slices.Clone(x.cursors)
}

func (x *Texts) PutVersion(ctx context.Context, params host.TextPut) (domain.TextVersion, error) {
	if err := x.check(ctx, "PutVersion", params.Path); err != nil {
		return domain.TextVersion{}, err
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	x.puts = append(x.puts, params)
	return newVersion(params), nil
}

func (x *Texts) ListVersions(ctx context.Context, path string) (host.TextVersionList, error) {
	if err := x.check(ctx, "ListVersions", path); err != nil {
		return host.TextVersionList{}, err
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.listings[path], nil
}

func (x *Texts) ReadText(ctx context.Context, path string, id domain.TextVersionID, cursor string) (host.TextPage, error) {
	if err := x.check(ctx, "ReadText", path); err != nil {
		return host.TextPage{}, err
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	x.cursors = append(x.cursors, cursor)
	at := 0
	if cursor != "" {
		number, err := strconv.Atoi(cursor)
		if err != nil {
			return host.TextPage{}, err
		}
		at = number
	}
	if id != x.listings[path].Live || at >= len(x.pages[path]) {
		return host.TextPage{}, host.ErrNotExist
	}
	page := host.TextPage{Segments: x.pages[path][at], NextCursor: ""}
	if at+1 < len(x.pages[path]) {
		page.NextCursor = strconv.Itoa(at + 1)
	}
	return page, nil
}

func newVersion(put host.TextPut) domain.TextVersion {
	var version domain.TextVersion
	version.Path, version.PluginID, version.Key = put.Path, PluginID, put.Key
	version.Source, version.SourceProperty, version.Kind = put.Source, put.SourceProperty, put.Kind
	version.File, version.InputHash = put.File, put.InputHash
	return version
}

// ReadPutText returns the text of the last version the plugin put for the file, read from the file it wrote.
func ReadPutText(tb testing.TB, space *Space, path string) domain.VersionText {
	tb.Helper()
	puts := slices.DeleteFunc(space.Texts.ListPuts(), func(put host.TextPut) bool { return put.Path != path })
	if len(puts) == 0 {
		tb.Fatalf("no version of %s was put", path)
	}
	version := newVersion(puts[len(puts)-1])
	content, err := space.Folder.Read(tb.Context(), version.File)
	if err != nil {
		tb.Fatalf("read %s: %v", version.File, err)
	}
	var segments []domain.TextSegment
	for lines := json.NewDecoder(bytes.NewReader(content)); lines.More(); {
		var line struct {
			Text     string          `json:"text"`
			Heading  string          `json:"heading"`
			Selector json.RawMessage `json:"selector"`
		}
		if err := lines.Decode(&line); err != nil {
			tb.Fatalf("read a line of %s: %v", version.File, err)
		}
		segments = append(segments, domain.TextSegment{Text: line.Text, Heading: line.Heading, Selector: domain.Selector(line.Selector)})
	}
	return domain.NewVersionText(version, segments)
}
