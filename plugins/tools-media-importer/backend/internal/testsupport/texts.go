package testsupport

import (
	"context"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// Texts records the versions the plugin puts, lists them with the last one of a note as the live one, and reads the
// text of a version put. The other calls of the reader are not implemented.
type Texts struct {
	host.TextReader
	*callErrors
	pluginID string
	mu       sync.Mutex
	puts     []host.TextPut
}

func NewTexts(pluginID string) *Texts {
	return &Texts{TextReader: nil, callErrors: newCallErrors(), pluginID: pluginID, mu: sync.Mutex{}, puts: nil}
}

// ListPuts returns the versions put, in order.
func (x *Texts) ListPuts() []host.TextPut {
	x.mu.Lock()
	defer x.mu.Unlock()
	return slices.Clone(x.puts)
}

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
	for _, put := range slices.Backward(x.ListPuts()) {
		if put.Path == path && x.newVersion(put).GetID() == id {
			return host.TextPage{Segments: put.Segments, NextCursor: ""}, nil
		}
	}
	return host.TextPage{}, host.ErrNotExist
}

func (x *Texts) newVersion(put host.TextPut) domain.TextVersion {
	return domain.TextVersion{
		Path: put.Path, PluginID: x.pluginID, Key: put.Key, SourceProperty: put.SourceProperty, Kind: put.Kind, IsPartial: put.IsPartial,
	}
}
