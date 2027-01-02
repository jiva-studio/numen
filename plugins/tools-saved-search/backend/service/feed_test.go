package service_test

import (
	"context"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
)

type fileFeed struct {
	id      string
	recipe  string
	changes []host.FileChange

	reranking string
}

func newFileFeed() *fileFeed {
	feed := &fileFeed{id: "first", recipe: "model"}
	feed.add(host.EventFileIndexed, 1, "Harbor/Gale.md", "gale")
	return feed
}

func (f *fileFeed) add(event string, id int64, path, hash string) {
	f.changes = append(f.changes, host.FileChange{
		Event: event, SourceID: id, Path: path, Hash: hash, Seq: int64(len(f.changes) + 1),
	})
}

func (f *fileFeed) getEmbeddingState(ctx context.Context) (host.EmbeddingState, error) {
	if f.recipe == "" {
		return host.EmbeddingState{}, host.ErrNoSearchSource
	}
	return host.EmbeddingState{Recipe: f.recipe}, ctx.Err()
}

func (f *fileFeed) getRerankingRevision(ctx context.Context) (string, error) {
	return f.reranking, ctx.Err()
}

func (f *fileFeed) ListFileChanges(ctx context.Context, query host.FileChangeQuery) (host.FileChangePage, error) {
	page := host.FileChangePage{Next: host.FileChangeCursor{FeedID: f.id, Seq: int64(len(f.changes))}}
	if query.Since.FeedID != f.id {
		page.IsReset = true
		return page, ctx.Err()
	}
	for _, change := range f.changes {
		if change.Seq > query.Since.Seq && slices.Contains(query.Events, change.Event) {
			page.Changes = append(page.Changes, change)
		}
	}
	return page, ctx.Err()
}
