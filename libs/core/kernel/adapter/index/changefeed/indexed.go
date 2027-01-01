package changefeed

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/sqlwrite"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// SearchModel identifies the vectors a file needs in this process.
type SearchModel struct {
	Recipe  string
	Minimum int
}

func (c *Changes) SetSearchModel(model SearchModel) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.model = model
}

func (c *Changes) GetSearchModel() SearchModel {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.model
}

// RecheckIndexed handles a model switch that can reuse vectors already on disk.
func (c *Changes) RecheckIndexed(ctx context.Context, db *sql.DB) error {
	var vaults []domain.VaultID
	err := sqlwrite.RunInTransaction(ctx, db, func(tx *sqlwrite.Transaction) (err error) {
		vaults = nil
		rows, err := tx.QueryContext(ctx, getStatement("indexed_sources"))
		if err != nil {
			return fmt.Errorf("read sources for the new model: %w", err)
		}
		defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()
		vaults, err = c.RecordIndexedFiles(ctx, tx, rows)
		if err != nil {
			return err
		}
		return rows.Err()
	})
	if err != nil {
		return err
	}
	for _, vault := range vaults {
		c.Publish(vault)
	}
	return nil
}

// RecordIndexedFiles takes the ordered sources of a write and returns the vaults to notify.
// The caller owns the rows.
func (c *Changes) RecordIndexedFiles(ctx context.Context, tx *sqlwrite.Transaction, rows *sql.Rows) ([]domain.VaultID, error) {
	var vaults []domain.VaultID
	for rows.Next() {
		var vault, source int64
		var id domain.VaultID
		if err := rows.Scan(&vault, &source, &id); err != nil {
			return nil, err
		}
		if err := c.RecordIndexed(ctx, tx, vault, source); err != nil {
			return nil, err
		}
		if len(vaults) == 0 || vaults[len(vaults)-1] != id {
			vaults = append(vaults, id)
		}
	}
	return vaults, nil
}

// RecordIndexed records the completed search data in the transaction that wrote it.
func (c *Changes) RecordIndexed(ctx context.Context, tx *sqlwrite.Transaction, vault, source int64) error {
	if c == nil {
		return nil
	}
	model := c.GetSearchModel()
	if model.Recipe != "" {
		var isReady bool
		err := tx.QueryRowContext(ctx, getStatement("indexed"), vault, source, model.Recipe, model.Minimum).Scan(&isReady)
		if err != nil {
			return fmt.Errorf("check the vectors of source %d: %w", source, err)
		}
		if !isReady {
			return nil
		}
	}
	return Record(ctx, tx, vault, source, manifest.EventFileIndexed)
}
