package testsupport

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// pluginID is the identity the manifest gives the plugin.
const pluginID = "md.numen.engines.transcription"

// Texts records the versions the plugin puts with their texts, and lists the versions a test sets and the ones put. The live
// version stays the one a test set.
type Texts struct {
	*callErrors
	mu       sync.Mutex
	puts     []host.TextPut
	texts    map[string][]domain.TextSegment
	listings map[string]host.TextVersionList
	copies   map[string]string
}

func newTexts() *Texts {
	return &Texts{
		callErrors: newCallErrors(), mu: sync.Mutex{}, puts: nil,
		texts: map[string][]domain.TextSegment{}, listings: map[string]host.TextVersionList{},
		copies: map[string]string{},
	}
}

// SetVersions sets the versions of the file and which of them is live, empty for none.
func (x *Texts) SetVersions(path string, live domain.TextVersionID, versions ...domain.TextVersion) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.listings[x.getOriginal(path)] = host.TextVersionList{Versions: versions, Live: live}
}

// SetText sets the text of the version of the file under the key.
func (x *Texts) SetText(path, key string, segments ...domain.TextSegment) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.texts[x.getOriginal(path)+"#"+key] = segments
}

// ListSegments returns the text of the version of the file under the key.
func (x *Texts) ListSegments(path, key string) []domain.TextSegment {
	x.mu.Lock()
	defer x.mu.Unlock()
	return slices.Clone(x.texts[x.getOriginal(path)+"#"+key])
}

// GetText returns the text of the version of the file under the key as one string.
func (x *Texts) GetText(path, key string) string {
	var text strings.Builder
	for _, segment := range x.ListSegments(path, key) {
		text.WriteString(segment.Text)
	}
	return text.String()
}

// SetCopy makes the copy a file with the bytes of the original, which has its versions.
func (x *Texts) SetCopy(original, copied string) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.copies[copied] = original
}

func (x *Texts) getOriginal(path string) string {
	if original, isCopy := x.copies[path]; isCopy {
		return original
	}
	return path
}

// ListPuts returns the versions put, in order.
func (x *Texts) ListPuts() []host.TextPut {
	x.mu.Lock()
	defer x.mu.Unlock()
	return slices.Clone(x.puts)
}

// PutVersion records the put. Its error is set for "PutVersion partial" or "PutVersion whole". A put without the size of the
// content is an error: the host refuses it once the recording was moved.
func (x *Texts) PutVersion(ctx context.Context, params host.TextPut) (domain.TextVersion, error) {
	state := "whole"
	if params.IsPartial {
		state = "partial"
	}
	if err := x.check(ctx, "PutVersion", state); err != nil {
		return domain.TextVersion{}, err
	}
	if params.InputSize <= 0 {
		return domain.TextVersion{}, fmt.Errorf("%w: it has no size of its content", host.ErrInvalidVersion)
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	kept := x.texts[x.getOriginal(params.Path)+"#"+params.Key]
	if params.KeptSegmentCount > len(kept) {
		return domain.TextVersion{}, fmt.Errorf("%w: it keeps %d of %d segments", host.ErrInvalidVersion, params.KeptSegmentCount, len(kept))
	}
	x.texts[x.getOriginal(params.Path)+"#"+params.Key] = slices.Concat(kept[:params.KeptSegmentCount], params.Segments)
	x.puts = append(x.puts, params)
	version := domain.TextVersion{
		Path: params.Path, PluginID: pluginID, Key: params.Key, Kind: params.Kind, InputHash: params.InputHash, IsPartial: params.IsPartial,
	}
	listing := x.listings[x.getOriginal(params.Path)]
	others := slices.DeleteFunc(slices.Clone(listing.Versions), func(one domain.TextVersion) bool { return one.GetID() == version.GetID() })
	x.listings[x.getOriginal(params.Path)] = host.TextVersionList{Versions: append(others, version), Live: listing.Live}
	return version, nil
}

func (x *Texts) ListVersions(ctx context.Context, path string) (host.TextVersionList, error) {
	if err := x.check(ctx, "ListVersions", path); err != nil {
		return host.TextVersionList{}, err
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.listings[x.getOriginal(path)], nil
}
