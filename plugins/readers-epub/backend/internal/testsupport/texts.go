package testsupport

import (
	"context"
	"slices"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// PluginID is the id of the plugin as the host knows it.
const PluginID = "md.numen.readers.epub"

// Texts records the versions the plugin puts, and lists the versions a test sets.
type Texts struct {
	*callErrors
	mu       sync.Mutex
	puts     []host.TextPut
	listings map[string]host.TextVersionList
}

func newTexts() *Texts {
	return &Texts{callErrors: newCallErrors(), mu: sync.Mutex{}, puts: nil, listings: map[string]host.TextVersionList{}}
}

// SetVersions sets the versions of the file, with the first one as the live one.
func (x *Texts) SetVersions(path string, versions ...domain.TextVersion) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.listings[path] = host.TextVersionList{Versions: versions, Live: versions[0].GetID()}
}

// ListPuts returns the versions put, in order.
func (x *Texts) ListPuts() []host.TextPut {
	x.mu.Lock()
	defer x.mu.Unlock()
	return slices.Clone(x.puts)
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

func newVersion(put host.TextPut) domain.TextVersion {
	var version domain.TextVersion
	version.Path, version.PluginID, version.Key = put.Path, PluginID, put.Key
	version.Source, version.SourceProperty, version.Kind = put.Source, put.SourceProperty, put.Kind
	version.IsPartial, version.InputHash = put.IsPartial, put.InputHash
	return version
}

// ReadPutText returns the text of the last version the plugin put for the file.
func ReadPutText(tb testing.TB, space *Space, path string) domain.VersionText {
	tb.Helper()
	puts := slices.DeleteFunc(space.Texts.ListPuts(), func(put host.TextPut) bool { return put.Path != path })
	if len(puts) == 0 {
		tb.Fatalf("no version of %s was put", path)
	}
	last := puts[len(puts)-1]
	return domain.NewVersionText(newVersion(last), last.Segments)
}
