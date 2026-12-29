// Package vectorlog keeps what the index knows of the files of vectors and brings their vectors into it.
package vectorlog

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/sqlfile"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/sqlwrite"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

//go:embed sql/*.sql
var statements embed.FS

func getStatement(name string) string { return sqlfile.Read(statements, "sql", name) }

// Repository reads and writes what the index holds of the files of vectors.
type Repository struct {
	read, write *sql.DB
}

// NewRepository returns the repository over the pools of the index.
func NewRepository(read, write *sql.DB) *Repository { return &Repository{read: read, write: write} }

// ListFiles returns the files of the vault the index knows.
func (r *Repository) ListFiles(ctx context.Context, vaultID domain.VaultID) (files []vector.FileState, err error) {
	rows, err := r.read.QueryContext(ctx, getStatement("list_files"), string(vaultID))
	if err != nil {
		return nil, fmt.Errorf("list the files of vectors of %s: %w", vaultID, err)
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()
	for rows.Next() {
		var one vector.FileState
		var modified int64
		if err := rows.Scan(&one.Name, &one.Recipe, &one.Size, &modified, &one.IsOwn, &one.IsCurrent); err != nil {
			return nil, fmt.Errorf("list the files of vectors of %s: %w", vaultID, err)
		}
		one.ModTime = time.Unix(0, modified)
		files = append(files, one)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list the files of vectors of %s: %w", vaultID, err)
	}
	return files, nil
}

// SaveFile keeps the state of the file and the hashes it holds, in place of what was kept of it.
func (r *Repository) SaveFile(ctx context.Context, vaultID domain.VaultID, file vector.FileState, hashes [][]byte) error {
	err := sqlwrite.RunInTransaction(ctx, r.write, func(tx *sqlwrite.Transaction) error {
		if _, err := tx.ExecContext(ctx, getStatement("save_file"), string(vaultID), file.Name, file.Recipe, file.Size,
			file.ModTime.UnixNano(), file.IsOwn, file.IsCurrent); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, getStatement("forget_entries"), string(vaultID), file.Name); err != nil {
			return err
		}
		for _, hash := range hashes {
			if _, err := tx.ExecContext(ctx, getStatement("add_entry"), string(vaultID), file.Name, hash); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("keep the file of vectors %s: %w", file.Name, err)
	}
	return nil
}

// ForgetFile drops what is kept of the file and leaves its vectors in the index.
func (r *Repository) ForgetFile(ctx context.Context, vaultID domain.VaultID, name string) error {
	err := sqlwrite.RunInTransaction(ctx, r.write, func(tx *sqlwrite.Transaction) error {
		for _, statement := range []string{getStatement("forget_file"), getStatement("forget_entries")} {
			if _, err := tx.ExecContext(ctx, statement, string(vaultID), name); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("forget the file of vectors %s: %w", name, err)
	}
	return nil
}

// ListUsedHashes returns the hashes of the file that a chunk of the vault has, and how many hashes the file holds.
func (r *Repository) ListUsedHashes(ctx context.Context, vaultID domain.VaultID, name string) (used [][]byte, total int, err error) {
	if err := r.read.QueryRowContext(ctx, getStatement("count_entries"), string(vaultID), name).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count the vectors of %s: %w", name, err)
	}
	rows, err := r.read.QueryContext(ctx, getStatement("list_used"), string(vaultID), name)
	if err != nil {
		return nil, 0, fmt.Errorf("list the vectors in use of %s: %w", name, err)
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()
	for rows.Next() {
		var hash []byte
		if err := rows.Scan(&hash); err != nil {
			return nil, 0, fmt.Errorf("list the vectors in use of %s: %w", name, err)
		}
		used = append(used, hash)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("list the vectors in use of %s: %w", name, err)
	}
	return used, total, nil
}

// ListUnwritten returns at most limit vectors of the recipe for texts of the vault that are in none of its files.
func (r *Repository) ListUnwritten(
	ctx context.Context, vaultID domain.VaultID, recipe vector.Recipe, limit int,
) (vectors []vector.SharedVector, err error) {
	rows, err := r.read.QueryContext(ctx, getStatement("list_unwritten"), recipe.Key, string(vaultID), recipe.Width, limit)
	if err != nil {
		return nil, fmt.Errorf("list the unwritten vectors of %s: %w", vaultID, err)
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()
	for rows.Next() {
		var one vector.SharedVector
		if err := rows.Scan(&one.Hash, &one.Value); err != nil {
			return nil, fmt.Errorf("list the unwritten vectors of %s: %w", vaultID, err)
		}
		vectors = append(vectors, one)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list the unwritten vectors of %s: %w", vaultID, err)
	}
	return vectors, nil
}

// ImportVectors keeps the vectors under the recipe and returns how many the index did not hold. A recipe the index
// holds at another width returns vector.ErrDamagedFile.
func (r *Repository) ImportVectors(ctx context.Context, recipe vector.Recipe, vectors []vector.SharedVector) (added int, err error) {
	err = sqlwrite.RunInTransaction(ctx, r.write, func(tx *sqlwrite.Transaction) error {
		added = 0
		var width int
		switch err := tx.QueryRowContext(ctx, getStatement("recipe_width"), recipe.Key).Scan(&width); {
		case errors.Is(err, sql.ErrNoRows):
			if _, err := tx.ExecContext(ctx, getStatement("import_recipe"), recipe.Key, recipe.Name, recipe.Width); err != nil {
				return err
			}
		case err != nil:
			return err
		case width != recipe.Width:
			return fmt.Errorf("%w: a width of %d for a recipe of %d", vector.ErrDamagedFile, recipe.Width, width)
		}
		for _, one := range vectors {
			res, err := tx.ExecContext(ctx, getStatement("import_vector"), one.Hash, recipe.Key, one.Value)
			if err != nil {
				return err
			}
			count, err := res.RowsAffected()
			if err != nil {
				return err
			}
			added += int(count)
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("keep the vectors of %s: %w", recipe.Name, err)
	}
	return added, nil
}
