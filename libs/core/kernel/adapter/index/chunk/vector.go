package chunk

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/sqlwrite"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// Vector is one chunk's embedding in both stored representations.
// `Value` is one byte a dimension, for the rerank. `Coarse` is one bit a
// dimension, read out of `Value`, for the first pass.
// `Hash` addresses the text the vector was computed for, `Recipe` names the model and shape.
// and the shape it was bought under.
type Vector struct {
	Chunk  int64
	Path   string
	Hash   []byte
	Recipe string
	Value  []byte
	Coarse []byte
}

// vectorBatchSize is the number of vectors written in a single transaction before
// committing and checkpointing the WAL, to keep its footprint bounded.
const vectorBatchSize = 1000

// A vector for a chunk that is not in the index is not written, and the
// rest of the group is written.
func (r *Repository) SaveVectors(ctx context.Context, vectors []Vector) error {
	return r.SaveVectorsInBatches(ctx, vectors, vectorBatchSize)
}

// SaveVectorsInBatches is SaveVectors with size vectors written in each transaction.
func (r *Repository) SaveVectorsInBatches(ctx context.Context, vectors []Vector, size int) error {
	if len(vectors) == 0 {
		return nil
	}

	for i := 0; i < len(vectors); i += size {
		end := min(i+size, len(vectors))

		if err := r.saveBatch(ctx, vectors[i:end]); err != nil {
			return err
		}

		// Checkpoint the WAL passively after every batch to keep the file size bounded.
		// A passive checkpoint does not wait for readers and leaves the database unlocked.
		if _, err := sqlwrite.Exec(ctx, r.db, "PRAGMA wal_checkpoint(PASSIVE)"); err != nil {
			return fmt.Errorf("checkpoint wal: %w", err)
		}
	}
	return nil
}

func (r *Repository) saveBatch(ctx context.Context, vectors []Vector) error {
	var changed []domain.VaultID
	err := sqlwrite.RunInTransaction(ctx, r.db, func(tx *sqlwrite.Transaction) error {
		written, err := r.writeVectors(ctx, tx, vectors)
		if err != nil || len(written) == 0 {
			changed = nil
			return err
		}
		changed, err = r.recordIndexedFiles(ctx, tx, written)
		return err
	})
	if err != nil {
		return err
	}
	for _, vault := range changed {
		r.feed.Publish(vault)
	}
	return nil
}

func (r *Repository) writeVectors(ctx context.Context, tx *sqlwrite.Transaction, vectors []Vector) ([]int64, error) {
	var recipe string
	if r.feed != nil {
		recipe = r.feed.GetSearchModel().Recipe
	}
	var written []int64
	for _, v := range vectors {
		current, err := isCurrentChunk(ctx, tx, v)
		if err != nil {
			return nil, err
		}
		if !current {
			continue
		}
		if err := saveVector(ctx, tx, v); err != nil {
			return nil, err
		}
		if recipe != "" && recipe == v.Recipe {
			written = append(written, v.Chunk)
		}
	}
	return written, nil
}

func (r *Repository) recordIndexedFiles(ctx context.Context, tx *sqlwrite.Transaction, written []int64) (_ []domain.VaultID, err error) {
	ids, err := json.Marshal(written)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, getStatement("vector_sources"), string(ids))
	if err != nil {
		return nil, fmt.Errorf("read sources of stored vectors: %w", err)
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()
	changed, err := r.feed.RecordIndexedFiles(ctx, tx, rows)
	if err != nil {
		return nil, err
	}
	return changed, rows.Err()
}

func deleteOrphanVectors(ctx context.Context, tx *sqlwrite.Transaction, texts []string) error {
	for _, hash := range texts {
		if err := exec(ctx, tx, "forget_vector", hash, hash); err != nil {
			return err
		}
	}
	return nil
}

func isCurrentChunk(ctx context.Context, tx *sqlwrite.Transaction, v Vector) (bool, error) {
	if v.Path == "" {
		return true, nil
	}
	var current bool
	if err := tx.QueryRowContext(ctx, getStatement("current_chunk"), v.Chunk, v.Path, v.Hash).Scan(&current); err != nil {
		return false, fmt.Errorf("check the source of chunk %d: %w", v.Chunk, err)
	}
	return current, nil
}

func saveVector(ctx context.Context, tx *sqlwrite.Transaction, v Vector) error {
	// The coarse index takes no conflict clause, so a row that is being
	// replaced is removed first.
	if err := exec(ctx, tx, "delete_vec", v.Chunk); err != nil {
		return err
	}
	if err := exec(ctx, tx, "insert_vec", v.Coarse, v.Chunk); err != nil {
		return err
	}
	if err := exec(ctx, tx, "keep_vector", v.Hash, v.Recipe, v.Value); err != nil {
		return err
	}
	return nil
}
