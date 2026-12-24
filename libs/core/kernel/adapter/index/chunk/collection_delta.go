package chunk

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/sqlwrite"
)

func replaceCollectionSelectors(ctx context.Context, tx *sqlwrite.Transaction, row int64, passages []CollectionPassage) error {
	selectors := make([]string, len(passages))
	for i, passage := range passages {
		selectors[i] = passage.Selector
	}
	payload, err := json.Marshal(selectors)
	if err != nil {
		return err
	}
	for _, statement := range []string{"clear_selector_terms", "clear_selector_passages"} {
		if err := exec(ctx, tx, statement, row, string(payload)); err != nil {
			return err
		}
	}
	return writeCollectionPassages(ctx, tx, row, passages)
}

// A reconnect can replay a complete snapshot after the same revision was published as a delta.
func checkCollectionSnapshot(ctx context.Context, tx *sqlwrite.Transaction, vault int64, scope CollectionScope, source CollectionSource) error {
	if source.BaseRevision != 0 || len(source.Passages) == 0 {
		return ErrCollectionChanged
	}
	payload, err := getSnapshotMetadata(source.Passages)
	if err != nil {
		return err
	}
	var matches bool
	err = tx.QueryRowContext(ctx, getStatement("check_collection_snapshot"),
		vault, scope.PluginID, scope.Collection, scope.Generation, source.ID, source.Kind, source.Revision,
		payload, len(source.Passages)).Scan(&matches)
	if err != nil {
		return err
	}
	if !matches {
		return ErrCollectionChanged
	}
	return nil
}

func getSnapshotMetadata(passages []CollectionPassage) (string, error) {
	metadata := make([][]any, len(passages))
	for i, p := range passages {
		metadata[i] = []any{p.Selector, p.Start, len(p.Text), computeHash(p.Text), p.Author, ConvertTimeToNanos(p.At)}
	}
	payload, err := json.Marshal(metadata)
	return string(payload), err
}
