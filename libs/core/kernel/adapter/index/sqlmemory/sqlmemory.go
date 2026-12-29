// Package sqlmemory reads and writes a whole SQLite database held in memory: a file that comes from another device,
// opened with no trusted schema, and the bytes of one to write.
package sqlmemory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	// The driver registers itself under the name a connection opens it by.
	_ "modernc.org/sqlite"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/sqlwrite"
)

type serializer interface {
	Serialize() ([]byte, error)
	Deserialize([]byte) error
}

// Open runs run over a database in memory that holds data, or an empty one for no data.
func Open(ctx context.Context, data []byte, run func(*sql.Conn) error) (err error) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return err
	}
	defer func() { err = sqlwrite.JoinClose(err, db.Close()) }()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { err = sqlwrite.JoinClose(err, conn.Close()) }()
	if _, err := conn.ExecContext(ctx, "PRAGMA trusted_schema = OFF"); err != nil {
		return err
	}
	if len(data) > 0 {
		if err := conn.Raw(func(raw any) error {
			db, ok := raw.(serializer)
			if !ok {
				return errors.New("the driver does not deserialize a database")
			}
			return db.Deserialize(data)
		}); err != nil {
			return err
		}
	}
	return run(conn)
}

// Serialize returns the bytes of the database of conn.
func Serialize(conn *sql.Conn) (out []byte, err error) {
	err = conn.Raw(func(raw any) (err error) {
		db, ok := raw.(serializer)
		if !ok {
			return errors.New("the driver does not serialize a database")
		}
		out, err = db.Serialize()
		return err
	})
	return out, err
}

// ReadVersion returns the version the database states for its format.
func ReadVersion(ctx context.Context, conn *sql.Conn) (version int, err error) {
	err = conn.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version)
	return version, err
}

// CheckTables returns an error unless the database holds the tables created by statements and nothing else.
func CheckTables(ctx context.Context, conn *sql.Conn, statements ...string) (err error) {
	rows, err := conn.QueryContext(ctx, "SELECT type, sql FROM sqlite_schema WHERE sql IS NOT NULL")
	if err != nil {
		return err
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()
	var found []string
	for rows.Next() {
		var kind, statement string
		if err := rows.Scan(&kind, &statement); err != nil {
			return err
		}
		if kind != "table" {
			return fmt.Errorf("the file holds a %s", kind)
		}
		found = append(found, statement)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	slices.Sort(found)
	if !slices.Equal(found, slices.Sorted(slices.Values(statements))) {
		return errors.New("the tables are not those of the format")
	}
	return nil
}
