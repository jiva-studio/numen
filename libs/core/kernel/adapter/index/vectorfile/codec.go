// Package vectorfile reads and writes a file of vectors: a SQLite database of the vectors of one recipe. A file is
// read from outside the device, so it is opened read-only, with no trusted schema, and only with the tables of the
// format.
package vectorfile

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/sqlmemory"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/sqlwrite"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
)

const (
	recipeTable  = "CREATE TABLE recipe (key TEXT NOT NULL, name TEXT NOT NULL, width INTEGER NOT NULL)"
	vectorsTable = "CREATE TABLE vectors (hash BLOB PRIMARY KEY, embedding BLOB NOT NULL)"
)

// Codec reads and writes the files of vectors.
type Codec struct{}

// DecodeFile returns what the file holds. A file of a newer version returns vector.ErrNewerFile; a file that is
// not of the format or holds a vector that is not of the width of its recipe returns vector.ErrDamagedFile.
func (Codec) DecodeFile(ctx context.Context, data []byte) (vector.File, error) {
	var file vector.File
	err := sqlmemory.Open(ctx, data, func(conn *sql.Conn) error {
		if _, err := conn.ExecContext(ctx, "PRAGMA query_only = ON"); err != nil {
			return err
		}
		if err := checkSchema(ctx, conn); err != nil {
			return err
		}
		var err error
		if file.Recipe, err = readRecipe(ctx, conn); err != nil {
			return err
		}
		file.Vectors, err = readVectors(ctx, conn, file.Recipe.Width)
		return err
	})
	if err != nil && !errors.Is(err, vector.ErrNewerFile) && ctx.Err() == nil {
		err = fmt.Errorf("%w: %w", vector.ErrDamagedFile, err)
	}
	if err != nil {
		return vector.File{}, err
	}
	return file, nil
}

// AppendToFile returns the file data with the vectors of add. An empty data is a new file of the recipe of add. A
// vector the file holds already is left as it is.
func (Codec) AppendToFile(ctx context.Context, data []byte, add vector.File) ([]byte, error) {
	var out []byte
	err := sqlmemory.Open(ctx, data, func(conn *sql.Conn) (err error) {
		if len(data) == 0 {
			err = createFile(ctx, conn, add.Recipe)
		} else {
			err = checkSchema(ctx, conn)
		}
		if err != nil {
			return err
		}
		if err := insert(ctx, conn, add.Vectors); err != nil {
			return err
		}
		out, err = sqlmemory.Serialize(conn)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("write a file of vectors: %w", err)
	}
	return out, nil
}

func createFile(ctx context.Context, conn *sql.Conn, recipe vector.Recipe) error {
	version := fmt.Sprintf("PRAGMA user_version = %d", vector.FileVersion)
	for _, statement := range []string{recipeTable, vectorsTable, version} {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	_, err := conn.ExecContext(ctx, "INSERT INTO recipe VALUES (?, ?, ?)", recipe.Key, recipe.Name, recipe.Width)
	return err
}

func checkSchema(ctx context.Context, conn *sql.Conn) error {
	version, err := sqlmemory.ReadVersion(ctx, conn)
	if err != nil {
		return err
	}
	if version > vector.FileVersion {
		return vector.ErrNewerFile
	}
	if version != vector.FileVersion {
		return errors.New("the tables are not those of the format")
	}
	return sqlmemory.CheckTables(ctx, conn, recipeTable, vectorsTable)
}

func readRecipe(ctx context.Context, conn *sql.Conn) (vector.Recipe, error) {
	var recipe vector.Recipe
	err := conn.QueryRowContext(ctx, "SELECT key, name, width FROM recipe").Scan(&recipe.Key, &recipe.Name, &recipe.Width)
	if err == nil && (recipe.Key == "" || recipe.Width <= 0) {
		err = errors.New("the file names no recipe")
	}
	return recipe, err
}

func readVectors(ctx context.Context, conn *sql.Conn, width int) (_ []vector.SharedVector, err error) {
	rows, err := conn.QueryContext(ctx, "SELECT hash, embedding FROM vectors ORDER BY hash")
	if err != nil {
		return nil, err
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()
	var out []vector.SharedVector
	for rows.Next() {
		var one vector.SharedVector
		if err := rows.Scan(&one.Hash, &one.Value); err != nil {
			return nil, err
		}
		if len(one.Hash) != vector.HashSize || len(one.Value) != width {
			return nil, fmt.Errorf("a vector of %d bytes under a hash of %d", len(one.Value), len(one.Hash))
		}
		out = append(out, one)
	}
	return out, rows.Err()
}

func insert(ctx context.Context, conn *sql.Conn, vectors []vector.SharedVector) (err error) {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, tx.Rollback())
		}
	}()
	for _, one := range vectors {
		if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO vectors VALUES (?, ?)", one.Hash, one.Value); err != nil {
			return err
		}
	}
	return tx.Commit()
}
