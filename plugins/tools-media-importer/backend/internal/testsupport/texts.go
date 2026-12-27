package testsupport

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// Texts records the versions the plugin puts, lists them with the last one of a note as the live one, and reads the
// text of a version from its file in the folder. The other calls of the reader are not implemented.
type Texts struct {
	host.TextReader
	*callErrors
	pluginID string
	folder   *Folder
	mu       sync.Mutex
	puts     []host.TextPut
}

func NewTexts(pluginID string, folder *Folder) *Texts {
	return &Texts{TextReader: nil, callErrors: newCallErrors(), pluginID: pluginID, folder: folder, mu: sync.Mutex{}, puts: nil}
}

// ListPuts returns the versions put, in order.
func (x *Texts) ListPuts() []host.TextPut {
	x.mu.Lock()
	defer x.mu.Unlock()
	return slices.Clone(x.puts)
}

// RemoveVersions removes the versions of the note.
func (x *Texts) RemoveVersions(path string) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.puts = slices.DeleteFunc(x.puts, func(put host.TextPut) bool { return put.Path == path })
}

func (x *Texts) PutVersion(ctx context.Context, params host.TextPut) (domain.TextVersion, error) {
	if err := x.check(ctx, "PutVersion", params.Path); err != nil {
		return domain.TextVersion{}, err
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	x.puts = append(x.puts, params)
	return x.newVersion(params), nil
}

func (x *Texts) ListVersions(ctx context.Context, path string) (host.TextVersionList, error) {
	if err := x.check(ctx, "ListVersions", path); err != nil {
		return host.TextVersionList{}, err
	}
	var listing host.TextVersionList
	for _, put := range x.ListPuts() {
		if put.Path == path {
			version := x.newVersion(put)
			listing.Versions = append(listing.Versions, version)
			listing.Live = version.GetID()
		}
	}
	return listing, nil
}

func (x *Texts) ReadText(ctx context.Context, path string, id domain.TextVersionID, _ string) (host.TextPage, error) {
	if err := x.check(ctx, "ReadText", path); err != nil {
		return host.TextPage{}, err
	}
	for _, put := range x.ListPuts() {
		if put.Path == path && x.newVersion(put).GetID() == id {
			return x.readPage(ctx, put.File)
		}
	}
	return host.TextPage{}, host.ErrNotExist
}

func (x *Texts) readPage(ctx context.Context, name string) (host.TextPage, error) {
	content, err := x.folder.Read(ctx, name)
	if err != nil {
		return host.TextPage{}, err
	}
	var page host.TextPage
	lines := json.NewDecoder(bytes.NewReader(content))
	for lines.More() {
		var line struct {
			Text string `json:"text"`
		}
		if err := lines.Decode(&line); err != nil {
			return host.TextPage{}, err
		}
		page.Segments = append(page.Segments, domain.TextSegment{Text: line.Text})
	}
	return page, nil
}

func (x *Texts) newVersion(put host.TextPut) domain.TextVersion {
	return domain.TextVersion{
		Path: put.Path, PluginID: x.pluginID, Key: put.Key, SourceProperty: put.SourceProperty, Kind: put.Kind, File: put.File,
	}
}
