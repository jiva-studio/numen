package refresh

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/changes"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/ports"
)

const (
	cursorFile = "search.cursor"
	indexFile  = "search.index"
)

type indexedFile struct {
	Path string `json:"path"`
	Hash string `json:"hash"`
}

// indexState records the last applied event before Follow advances the cursor.
type indexState struct {
	FeedID string                `json:"feedId"`
	Seq    int64                 `json:"seq"`
	Recipe string                `json:"recipe"`
	Files  map[int64]indexedFile `json:"files"`
}

func (s *indexState) apply(batch []host.FileChange) {
	for _, one := range batch {
		if one.Event == host.EventFileRemoved {
			delete(s.Files, one.SourceID)
		} else {
			s.Files[one.SourceID] = indexedFile{Path: one.Path, Hash: one.Hash}
		}
		s.Seq = one.Seq
	}
}

// Follow invalidates cached results once per batch of indexed files and removals.
func (b *Batch) Follow(ctx context.Context, id domain.VaultID) error {
	unlock, err := b.locks.lockFeed(ctx, id)
	if err != nil {
		return err
	}
	defer unlock()
	v := b.open(id)
	from := changes.Source{Feed: v.Feed, Store: v.Store, CursorFile: cursorFile}
	state, err := readIndexState(ctx, from)
	if err != nil {
		return err
	}
	apply := func(ctx context.Context, batch []host.FileChange) error {
		if batch[len(batch)-1].Seq <= state.Seq {
			return nil
		}
		state.apply(batch)
		return b.saveIndexState(ctx, id, v, &state, true)
	}
	review := func(ctx context.Context) error {
		next, err := readIndexedFiles(ctx, v.Feed)
		if err != nil {
			return err
		}
		isChanged := state.FeedID == "" || !maps.Equal(state.Files, next.Files)
		if state.FeedID == next.FeedID && state.Seq != next.Seq {
			isChanged = true
		}
		next.Recipe = state.Recipe
		state = next
		return b.saveIndexState(ctx, id, v, &state, isChanged)
	}
	return changes.Follow(ctx, from, getIndexEvents(), apply, review)
}

func getIndexEvents() []string {
	return []string{host.EventFileIndexed, host.EventFileRemoved}
}

func readIndexState(ctx context.Context, from changes.Source) (indexState, error) {
	data, err := from.Store.Read(ctx, indexFile)
	if err != nil && !errors.Is(err, host.ErrNotExist) {
		return indexState{}, fmt.Errorf("read the search index state: %w", err)
	}
	var state indexState
	if json.Unmarshal(data, &state) == nil && state.Files != nil && state.FeedID != "" {
		return state, nil
	}
	return indexState{}, changes.Forget(ctx, from)
}

func (b *Batch) saveIndexState(ctx context.Context, id domain.VaultID, v Vault, state *indexState, isChanged bool) error {
	embedding, err := v.GetEmbeddingState(ctx)
	if err != nil && !errors.Is(err, host.ErrNoSearchSource) {
		return fmt.Errorf("read the search model: %w", err)
	}
	if isChanged || state.Recipe != embedding.Recipe {
		if err := b.MarkStale(ctx, id); err != nil {
			return err
		}
	}
	state.Recipe = embedding.Recipe
	data, err := json.Marshal(state)
	if err != nil {
		return fmt.Errorf("encode the search index state: %w", err)
	}
	return v.Store.Write(ctx, indexFile, data)
}

// readIndexedFiles reads the compacted index from its first event, including changes during the review.
func readIndexedFiles(ctx context.Context, feed host.FileChangeLister) (indexState, error) {
	head, err := feed.ListFileChanges(ctx, host.FileChangeQuery{Since: host.FileChangeCursor{}, Events: getIndexEvents(), Limit: 0})
	if err != nil {
		return indexState{}, err
	}
	state := indexState{FeedID: head.Next.FeedID, Seq: 0, Recipe: "", Files: map[int64]indexedFile{}}
	cursor := host.FileChangeCursor{FeedID: state.FeedID, Seq: 0}
	for {
		page, err := feed.ListFileChanges(ctx, host.FileChangeQuery{Since: cursor, Events: getIndexEvents(), Limit: 0})
		if err != nil {
			return indexState{}, err
		}
		if page.IsReset {
			return indexState{}, changes.ErrReset
		}
		state.apply(page.Changes)
		if !page.HasMore {
			return state, nil
		}
		cursor = page.Next
	}
}
