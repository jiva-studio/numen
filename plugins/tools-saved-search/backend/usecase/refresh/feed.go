package refresh

import (
	"context"
	"errors"
	"fmt"
	"maps"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/changes"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/domain/indexstate"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/ports"
)

const (
	cursorFile = "search.cursor"
	indexFile  = "search.index"
)

// Follow invalidates cached results once per batch of indexed files and removals, and the reranked
// results once per change of the Reranking setting.
func (b *Batch) Follow(ctx context.Context, id domain.VaultID) error {
	unlock, err := b.locks.lockFeed(ctx, id)
	if err != nil {
		return err
	}
	defer unlock()
	v := b.open(id)
	from := changes.Source{Feed: v.Feed, Store: v.Store, CursorFile: cursorFile}
	state, err := readIndexState(ctx, from, v.IndexStates)
	if err != nil {
		return err
	}
	apply := func(ctx context.Context, batch []host.FileChange) error {
		if batch[len(batch)-1].Seq <= state.Seq {
			return nil
		}
		applyChanges(&state, batch)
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
		next.Recipe, next.Reranking = state.Recipe, state.Reranking
		state = next
		return b.saveIndexState(ctx, id, v, &state, isChanged)
	}
	if err := changes.Follow(ctx, from, getIndexEvents(), apply, review); err != nil {
		return err
	}
	return b.checkReranking(ctx, id, v, &state)
}

func (b *Batch) checkReranking(ctx context.Context, id domain.VaultID, v Vault, state *indexstate.State) error {
	revision, err := v.GetRerankingRevision(ctx)
	if errors.Is(err, host.ErrNoSearchSource) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the reranking setting: %w", err)
	}
	if revision == state.Reranking {
		return nil
	}
	if err := b.markRerankedStale(ctx, id, v); err != nil {
		return err
	}
	state.Reranking = revision
	return writeIndexState(ctx, v, *state)
}

// markRerankedStale marks stale the searches whose results a reranking service ordered.
func (b *Batch) markRerankedStale(ctx context.Context, id domain.VaultID, v Vault) error {
	searches, err := listSearches(ctx, v)
	if err != nil {
		return err
	}
	var reranked []search
	for _, one := range searches {
		record, hasRecord, err := readRecord(ctx, v, one.name)
		if err != nil {
			return err
		}
		if hasRecord && record.Reranker != "" {
			reranked = append(reranked, one)
		}
	}
	return b.runs.markStale(ctx, id, v, reranked)
}

func getIndexEvents() []string {
	return []string{host.EventFileIndexed, host.EventFileRemoved}
}

func applyChanges(state *indexstate.State, batch []host.FileChange) {
	for _, one := range batch {
		if one.Event == host.EventFileRemoved {
			delete(state.Files, one.SourceID)
		} else {
			state.Files[one.SourceID] = indexstate.File{Path: one.Path, Hash: one.Hash}
		}
		state.Seq = one.Seq
	}
}

func readIndexState(ctx context.Context, from changes.Source, states ports.IndexStates) (indexstate.State, error) {
	data, err := from.Store.Read(ctx, indexFile)
	if err != nil && !errors.Is(err, host.ErrNotExist) {
		return indexstate.State{}, fmt.Errorf("read the search index state: %w", err)
	}
	if state, ok := states.Decode(data); ok {
		return state, nil
	}
	return indexstate.State{}, changes.Forget(ctx, from)
}

func (b *Batch) saveIndexState(ctx context.Context, id domain.VaultID, v Vault, state *indexstate.State, isChanged bool) error {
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
	return writeIndexState(ctx, v, *state)
}

func writeIndexState(ctx context.Context, v Vault, state indexstate.State) error {
	data, err := v.IndexStates.Encode(state)
	if err != nil {
		return fmt.Errorf("encode the search index state: %w", err)
	}
	return v.Store.Write(ctx, indexFile, data)
}

func readIndexedFiles(ctx context.Context, feed host.FileChangeLister) (indexstate.State, error) {
	head, err := feed.ListFileChanges(ctx, host.FileChangeQuery{Since: host.FileChangeCursor{}, Events: getIndexEvents(), Limit: 0})
	if err != nil {
		return indexstate.State{}, err
	}
	state := indexstate.State{FeedID: head.Next.FeedID, Seq: 0, Recipe: "", Files: map[int64]indexstate.File{}}
	cursor := host.FileChangeCursor{FeedID: state.FeedID, Seq: 0}
	for {
		page, err := feed.ListFileChanges(ctx, host.FileChangeQuery{Since: cursor, Events: getIndexEvents(), Limit: 0})
		if err != nil {
			return indexstate.State{}, err
		}
		if page.IsReset {
			return indexstate.State{}, changes.ErrReset
		}
		applyChanges(&state, page.Changes)
		if !page.HasMore {
			return state, nil
		}
		cursor = page.Next
	}
}
