package chunk

import (
	"context"
	"math"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/sqlwrite"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// ClearPlugin fences all generations of one plugin in one vault, including disabled collections.
func (c *Collections) ClearPlugin(ctx context.Context, vaultID domain.VaultID, pluginID string) error {
	if vaultID == "" || pluginID == "" {
		return ErrInvalidCollection
	}
	return sqlwrite.RunInTransaction(ctx, c.write, func(tx *sqlwrite.Transaction) error {
		vault, err := getVaultRow(ctx, tx, vaultID)
		if err != nil {
			return err
		}
		scopes, err := listPluginScopes(ctx, tx, vault, pluginID)
		if err != nil {
			return err
		}
		for _, scope := range scopes {
			if scope.Generation == math.MaxInt64 {
				return ErrInvalidCollection
			}
			if err := clearCollectionRows(ctx, tx, vault, scope); err != nil {
				return err
			}
		}
		return nil
	})
}

func listPluginScopes(ctx context.Context, tx *sqlwrite.Transaction, vault int64, pluginID string) (_ []CollectionScope, err error) {
	rows, err := tx.QueryContext(ctx, getStatement("plugin_collection_scopes"), vault, pluginID)
	if err != nil {
		return nil, err
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()
	var scopes []CollectionScope
	for rows.Next() {
		scope := CollectionScope{VaultID: "", PluginID: pluginID, Collection: "", Generation: 0}
		if err := rows.Scan(&scope.Collection, &scope.Generation); err != nil {
			return nil, err
		}
		scopes = append(scopes, scope)
	}
	return scopes, rows.Err()
}
