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

type CollectionEmbedding struct {
	Scope  CollectionScope
	Hit    CollectionHit
	Recipe string
	Width  int
}

func (q *Search) getPendingCollectionEmbeddings(ctx context.Context, scope CollectionScope, recipe string, limit int) (_ []CollectionEmbedding, err error) {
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

func readCollectionEmbeddings(rows *sql.Rows, scope CollectionScope, recipe string) ([]CollectionEmbedding, error) {
	var pending []CollectionEmbedding
	for rows.Next() {
		job := CollectionEmbedding{Scope: scope, Recipe: recipe}
		h := &job.Hit
		var writtenAt int64
		if err := rows.Scan(&h.Row, &h.SourceID, &h.Revision, &h.Selector, &h.Start, &h.Length,
			&h.Hash, &h.Author, &writtenAt, &job.Width); err != nil {
			return nil, err
		}
		h.At = ConvertNanosToTime(writtenAt).UTC()
		pending = append(pending, job)
	}
	return pending, rows.Err()
}

func (job CollectionEmbedding) save(ctx context.Context, db *sql.DB, values []float32) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !job.Scope.isValid() || job.Recipe == "" || job.Width <= 0 || len(values) != job.Width {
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

func (job CollectionEmbedding) write(ctx context.Context, tx *sqlwrite.Transaction, encoded []byte) error {
	vault, err := getVaultRow(ctx, tx, job.Scope.VaultID)
	if err != nil {
		return err
	}
	s, h := job.Scope, job.Hit
	var hash string
	err = tx.QueryRowContext(ctx, getStatement("check_collection_embedding"), vault, s.PluginID, s.Collection,
		s.Generation, h.SourceID, h.Revision, h.Row, h.Selector, h.Start, h.Length, h.Hash,
		h.Author, ConvertTimeToNanos(h.At), job.Recipe, job.Width).Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrCollectionChanged
	}
	if err != nil {
		return err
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
