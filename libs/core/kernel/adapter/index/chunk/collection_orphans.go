package chunk

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/sqlwrite"
)

func readCollectionHashes(ctx context.Context, tx *sqlwrite.Transaction, statement string, args ...any) (_ []string, err error) {
	rows, err := tx.QueryContext(ctx, getStatement(statement), args...)
	if err != nil {
		return nil, err
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()
	var hashes []string
	for rows.Next() {
		var hash string
		if err := rows.Scan(&hash); err != nil {
			return nil, err
		}
		hashes = append(hashes, hash)
	}
	return hashes, rows.Err()
}

func deleteCollectionOrphans(ctx context.Context, tx *sqlwrite.Transaction, hashes []string) error {
	for _, hash := range hashes {
		if err := exec(ctx, tx, "forget_collection_vector", hash); err != nil {
			return err
		}
	}
	return nil
}
