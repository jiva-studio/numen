package relevance

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/changes"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

func (f *Floors) follow(ctx context.Context, vault domain.VaultID, finish func(context.Context) error) error {
	f.feedMu.Lock()
	defer f.feedMu.Unlock()
	from := f.host.OpenFeed(vault)
	events := []string{host.EventFileIndexed, host.EventFileRemoved}
	hasChecked := false
	check := func(ctx context.Context) error {
		if err := f.Ensure(ctx, vault); err != nil {
			return err
		}
		hasChecked = true
		return finish(ctx)
	}
	applyBatch := func(ctx context.Context, _ []host.FileChange) error {
		return check(ctx)
	}
	review := func(ctx context.Context) error {
		hasFiles, err := hasIndexedFiles(ctx, from.Feed)
		if err != nil {
			return err
		}
		if !hasFiles {
			hasChecked = true
			return f.Apply(ctx, vault)
		}
		return check(ctx)
	}
	if err := changes.Follow(ctx, from, events, applyBatch, review); err != nil || hasChecked {
		return err
	}
	// A manual floor can arrive without a new entry in the feed.
	return f.Apply(ctx, vault)
}

func hasIndexedFiles(ctx context.Context, feed host.FileChangeLister) (bool, error) {
	q := host.FileChangeQuery{Since: host.FileChangeCursor{}, Events: []string{host.EventFileIndexed}, Limit: 1}
	head, err := feed.ListFileChanges(ctx, q)
	if err != nil {
		return false, err
	}
	q.Since.FeedID = head.Next.FeedID
	page, err := feed.ListFileChanges(ctx, q)
	if err != nil {
		return false, err
	}
	if page.IsReset {
		return false, changes.ErrReset
	}
	return len(page.Changes) != 0, nil
}
