package chunk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/sqlwrite"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// GetMoveKeys is what the index recorded to recognize the sources at the paths at
// another path, ordered by path. A path the index holds nothing at is absent.
func (q *Files) GetMoveKeys(ctx context.Context, vaultID domain.VaultID, paths []string) (_ []source.FileKey, err error) {
	if len(paths) == 0 {
		return nil, nil
	}
	vault, err := getVaultRow(ctx, q.db, vaultID)
	if errors.Is(err, errNoVault) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	named, err := json.Marshal(paths)
	if err != nil {
		return nil, err
	}
	rows, err := q.db.QueryContext(ctx, moveKeysSQL, vault, string(named))
	if err != nil {
		return nil, fmt.Errorf("read the keys of %d moved sources: %w", len(paths), err)
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()

	var out []source.FileKey
	for rows.Next() {
		var key source.FileKey
		if err := rows.Scan(&key.Path, &key.Kind, &key.ID, &key.Size, &key.Hash); err != nil {
			return nil, err
		}
		out = append(out, key)
	}
	return out, rows.Err()
}
