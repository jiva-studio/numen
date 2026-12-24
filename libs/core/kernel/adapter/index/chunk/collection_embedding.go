package chunk

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"math"
	"slices"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/sqlwrite"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
)

type CollectionVectorJob struct {
	Scope  CollectionScope
	Hit    CollectionLocator
	Recipe string
}

// CollectionLocator binds an embedding to one authorized passage.
type CollectionLocator struct {
	Row      int64
	SourceID string
	Revision int64
	Selector string
	Start    int64
	Length   int64
	Hash     string
}

func (q *Search) getPendingCollectionEmbeddings(ctx context.Context, scope CollectionScope, recipe string, limit int) (_ []CollectionVectorJob, err error) {
	if !scope.isValid() || recipe == "" || limit <= 0 {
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

func readCollectionEmbeddings(rows *sql.Rows, scope CollectionScope, recipe string) ([]CollectionVectorJob, error) {
	var pending []CollectionVectorJob
	for rows.Next() {
		job := CollectionVectorJob{Scope: scope, Recipe: recipe}
		h := &job.Hit
		if err := rows.Scan(&h.Row, &h.SourceID, &h.Revision, &h.Selector, &h.Start, &h.Length,
			&h.Hash); err != nil {
			return nil, err
		}
		pending = append(pending, job)
	}
	return pending, rows.Err()
}

func (job CollectionVectorJob) save(ctx context.Context, db *sql.DB, values []float32) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !job.Scope.isValid() || job.Recipe == "" || len(values) == 0 {
		return ErrInvalidCollection
	}
	for _, value := range values {
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			return ErrInvalidCollection
		}
	}
	encoded := vector.Pack(vector.QuantizeBytes(vector.Normalize(slices.Clone(values))))
	return sqlwrite.RunInTransaction(ctx, db, func(tx *sqlwrite.Transaction) error {
		return job.write(ctx, tx, encoded)
	})
}

func (job CollectionVectorJob) write(ctx context.Context, tx *sqlwrite.Transaction, encoded []byte) error {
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
		return ErrCollectionChanged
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
