package chunk

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/sqlwrite"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// Collections stores passages in an index separate from file chunks.
type Collections struct {
	read  *Search
	write *sql.DB
}

func NewCollections(read, write *sql.DB) *Collections {
	return &Collections{read: NewSearch(read), write: write}
}

// SetEnabled changes the collection policy and returns its current generation.
func (c *Collections) SetEnabled(ctx context.Context, vaultID domain.VaultID, pluginID, collection string, enabled bool) (CollectionScope, error) {
	scope := CollectionScope{VaultID: vaultID, PluginID: pluginID, Collection: collection, Generation: 1}
	if !scope.IsValid() {
		return CollectionScope{}, ErrInvalidCollection
	}
	err := sqlwrite.RunInTransaction(ctx, c.write, func(tx *sqlwrite.Transaction) error {
		return setCollectionEnabled(ctx, tx, &scope, enabled)
	})
	if err != nil {
		return CollectionScope{}, err
	}
	return scope, nil
}

func setCollectionEnabled(ctx context.Context, tx *sqlwrite.Transaction, scope *CollectionScope, enabled bool) error {
	vault, err := getVaultRow(ctx, tx, scope.VaultID)
	if err != nil {
		return err
	}
	var current bool
	err = tx.QueryRowContext(ctx, getStatement("register_collection"), vault, scope.PluginID,
		scope.Collection, enabled).Scan(&scope.Generation, &current)
	if err != nil || current == enabled {
		return err
	}
	if enabled {
		return exec(ctx, tx, "enable_collection", vault, scope.PluginID, scope.Collection)
	}
	if err := clearCollectionRows(ctx, tx, vault, *scope); err != nil {
		return err
	}
	scope.Generation++
	return nil
}

// GetScope reads the active generation without changing the collection policy.
func (c *Collections) GetScope(ctx context.Context, vaultID domain.VaultID, pluginID, collection string) (CollectionScope, error) {
	scope := CollectionScope{VaultID: vaultID, PluginID: pluginID, Collection: collection, Generation: 1}
	if !scope.IsValid() {
		return CollectionScope{}, ErrInvalidCollection
	}
	err := c.read.db.QueryRowContext(ctx, getStatement("active_collection"), string(vaultID), pluginID, collection).Scan(&scope.Generation)
	if errors.Is(err, sql.ErrNoRows) {
		return CollectionScope{}, ErrCollectionChanged
	}
	return scope, err
}

// Publish commits a complete source or a delta against the specified base revision.
func (c *Collections) Publish(ctx context.Context, scope CollectionScope, source CollectionSource) error {
	return replaceCollectionSource(ctx, c.write, scope, source)
}

// FindLexical searches one authorized collection by words.
func (c *Collections) FindLexical(ctx context.Context, query CollectionQuery) ([]CollectionHit, error) {
	return c.read.findCollectionPassages(ctx, query)
}

// FindVectors ranks the permitted passages by their stored document vectors.
func (c *Collections) FindVectors(ctx context.Context, query CollectionVectorQuery) ([]CollectionHit, error) {
	return c.read.findCollectionVectors(ctx, query)
}

// GetPendingEmbeddings selects passages lacking a vector under the current recipe.
func (c *Collections) GetPendingEmbeddings(ctx context.Context, scope CollectionScope, recipe string, limit int) ([]CollectionVectorJob, error) {
	return c.read.getPendingCollectionEmbeddings(ctx, scope, recipe, limit)
}

// SaveEmbedding rechecks the source and active recipe in the write transaction.
func (c *Collections) SaveEmbedding(ctx context.Context, job CollectionVectorJob, values []float32) error {
	return saveCollectionEmbedding(ctx, c.write, job, values)
}

// Verify checks the whole batch against the current index after the owner reads it.
func (c *Collections) Verify(ctx context.Context, scope CollectionScope, hits []CollectionHit) error {
	if !scope.IsValid() {
		return ErrInvalidCollection
	}
	payload, err := json.Marshal(hits)
	if err != nil {
		return err
	}
	var count int
	err = c.read.db.QueryRowContext(ctx, getStatement("verify_collection_hits"), string(scope.VaultID), scope.PluginID,
		scope.Collection, scope.Generation, string(payload)).Scan(&count)
	if err != nil {
		return err
	}
	if count != len(hits) {
		return ErrCollectionChanged
	}
	return nil
}
