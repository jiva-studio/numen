package chunk

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"math"
	"slices"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/sqlwrite"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
)

func (q *Search) getPendingCollectionEmbeddings(ctx context.Context, scope plugin.CollectionScope, recipe string, limit int) (_ []plugin.CollectionVectorJob, err error) {
	if !scope.IsValid() || recipe == "" || limit <= 0 {
		return nil, ErrInvalidCollection
	}
	vault, err := getVaultRow(ctx, q.db, scope.VaultID)
	if err != nil {
		return nil, err
	}
	rows, err := q.db.QueryContext(ctx, getStatement("pending_collection_embeddings"),
		vault, scope.PluginID, scope.Collection, scope.Generation, recipe, limit)
	if err != nil {
		return nil, err
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()
	return readCollectionEmbeddings(rows, scope, recipe)
}

func readCollectionEmbeddings(rows *sql.Rows, scope plugin.CollectionScope, recipe string) ([]plugin.CollectionVectorJob, error) {
	var pending []plugin.CollectionVectorJob
	for rows.Next() {
		job := plugin.CollectionVectorJob{Scope: scope, Recipe: recipe}
		h := &job.Hit
		if err := rows.Scan(&h.Row, &h.SourceID, &h.Revision, &h.Selector, &h.Start, &h.Length,
			&h.Hash); err != nil {
			return nil, err
		}
		pending = append(pending, job)
	}
	return pending, rows.Err()
}

func saveCollectionEmbedding(ctx context.Context, db *sql.DB, job plugin.CollectionVectorJob, values []float32) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !job.Scope.IsValid() || job.Recipe == "" || len(values) == 0 {
		return ErrInvalidCollection
	}
	for _, value := range values {
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			return ErrInvalidCollection
		}
	}
	encoded := vector.Pack(vector.QuantizeBytes(vector.Normalize(slices.Clone(values))))
	return sqlwrite.RunInTransaction(ctx, db, func(tx *sqlwrite.Transaction) error {
		return writeCollectionEmbedding(ctx, tx, job, encoded)
	})
}

func writeCollectionEmbedding(ctx context.Context, tx *sqlwrite.Transaction, job plugin.CollectionVectorJob, encoded []byte) error {
	vault, err := getVaultRow(ctx, tx, job.Scope.VaultID)
	if err != nil {
		return err
	}
	s, h := job.Scope, job.Hit
	var hash string
	var width int
	err = tx.QueryRowContext(ctx, getStatement("check_collection_embedding"), vault, s.PluginID, s.Collection,
		s.Generation, h.SourceID, h.Revision, h.Row, h.Selector, h.Start, h.Length, h.Hash, job.Recipe).Scan(&hash, &width)
	if errors.Is(err, sql.ErrNoRows) {
		return plugin.ErrCollectionChanged
	}
	if err != nil {
		return err
	}
	if len(encoded) != width {
		return ErrInvalidCollection
	}
	key, err := hex.DecodeString(hash)
	if err != nil {
		return err
	}
	if err := exec(ctx, tx, "keep_vector", key, job.Recipe, encoded); err != nil {
		return err
	}
	return ctx.Err()
}
