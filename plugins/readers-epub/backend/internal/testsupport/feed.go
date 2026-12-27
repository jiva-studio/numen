package testsupport

import (
	"context"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
)

// Feed returns the pages it is given by the cursor they are read from. Any other cursor is at the end of the feed.
// The queries are recorded.
type Feed struct {
	*callErrors
	mu      sync.Mutex
	pages   map[host.FileChangeCursor]host.FileChangePage
	queries []host.FileChangeQuery
}

func newFeed() *Feed {
	return &Feed{callErrors: newCallErrors(), mu: sync.Mutex{}, pages: map[host.FileChangeCursor]host.FileChangePage{}, queries: nil}
}

func (f *Feed) SetPage(since host.FileChangeCursor, page host.FileChangePage) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pages[since] = page
}

func (f *Feed) ListQueries() []host.FileChangeQuery {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.queries)
}

func (f *Feed) ListFileChanges(ctx context.Context, q host.FileChangeQuery) (host.FileChangePage, error) {
	if err := f.check(ctx, "ListFileChanges", ""); err != nil {
		return host.FileChangePage{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queries = append(f.queries, q)
	page, isThere := f.pages[q.Since]
	if !isThere {
		page.Next = q.Since
	}
	return page, nil
}
