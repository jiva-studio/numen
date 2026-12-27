package testsupport

import (
	"context"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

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

// SetVersions sets the versions of the file and which of them is live, empty for none.
func (x *Texts) SetVersions(path string, live domain.TextVersionID, versions ...domain.TextVersion) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.listings[path] = host.TextVersionList{Versions: versions, Live: live}
}

// ListPuts returns the versions put, in order.
func (x *Texts) ListPuts() []host.TextPut {
	x.mu.Lock()
	defer x.mu.Unlock()
	return slices.Clone(x.puts)
}

func (x *Texts) PutVersion(ctx context.Context, params host.TextPut) (domain.TextVersion, error) {
	if err := x.check(ctx, "PutVersion", params.File); err != nil {
		return domain.TextVersion{}, err
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	x.puts = append(x.puts, params)
	return domain.TextVersion{}, nil
}

func (x *Texts) ListVersions(ctx context.Context, path string) (host.TextVersionList, error) {
	if err := x.check(ctx, "ListVersions", path); err != nil {
		return host.TextVersionList{}, err
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.listings[path], nil
}
