// Package historyfile reads and writes a file of the history: a SQLite database of entries and of their contents,
// compressed. A file is read from outside the device, so it is opened read-only, with no trusted schema, and only
// with the tables of the format.
package historyfile

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	// The driver registers itself under the name a connection opens it by.
	_ "modernc.org/sqlite"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/sqlwrite"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/ulid"
)

const (
	entriesTable = "CREATE TABLE entries (ulid TEXT PRIMARY KEY, kind TEXT NOT NULL, path TEXT NOT NULL, " +
		"path_before TEXT NOT NULL, hash_before TEXT NOT NULL, hash_after TEXT NOT NULL, caller TEXT NOT NULL, " +
		"change_set TEXT NOT NULL, time INTEGER NOT NULL, reverts_change_set TEXT NOT NULL)"
	contentsTable = "CREATE TABLE contents (hash TEXT PRIMARY KEY, data BLOB NOT NULL)"
)

type serializer interface {
	Serialize() ([]byte, error)
	Deserialize([]byte) error
}

// Codec reads and writes the files of the history.
type Codec struct{}

// DecodeFile returns what the file holds. A file of a newer version returns history.ErrNewerFile; a file that is
// not of the format, holds an entry or a content that is not valid, or a content larger than maxContentSize returns
// history.ErrDamagedFile.
func (Codec) DecodeFile(ctx context.Context, data []byte, maxContentSize int64) (history.File, error) {
	var file history.File
	err := openInMemory(ctx, data, func(conn *sql.Conn) error {
		if _, err := conn.ExecContext(ctx, "PRAGMA query_only = ON"); err != nil {
			return err
		}
		if err := checkSchema(ctx, conn); err != nil {
			return err
		}
		var err error
		if file.Entries, err = readEntries(ctx, conn); err != nil {
			return err
		}
		file.Contents, err = readContents(ctx, conn, maxContentSize)
		return err
	})
	if err != nil && !errors.Is(err, history.ErrNewerFile) && ctx.Err() == nil {
		err = fmt.Errorf("%w: %w", history.ErrDamagedFile, err)
	}
	if err != nil {
		return history.File{}, err
	}
	return file, nil
}

// AppendToFile returns the file data with the entries and contents of add. An empty data is a new file. An entry or
// a content the file holds already is left as it is.
func (Codec) AppendToFile(ctx context.Context, data []byte, add history.File) ([]byte, error) {
	var out []byte
	err := openInMemory(ctx, data, func(conn *sql.Conn) (err error) {
		if len(data) == 0 {
			version := fmt.Sprintf("PRAGMA user_version = %d", history.FileVersion)
			for _, statement := range []string{entriesTable, contentsTable, version} {
				if _, err := conn.ExecContext(ctx, statement); err != nil {
					return err
				}
			}
		} else if err := checkSchema(ctx, conn); err != nil {
			return err
		}
		if err := insert(ctx, conn, add); err != nil {
			return err
		}
		out, err = serialize(conn)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("write a history file: %w", err)
	}
	return out, nil
}

func serialize(conn *sql.Conn) (out []byte, err error) {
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

// openInMemory runs run over one connection to a database in memory that holds data.
func openInMemory(ctx context.Context, data []byte, run func(*sql.Conn) error) (err error) {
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

// checkSchema reports whether the database is of the format of this version: the two tables and nothing else.
func checkSchema(ctx context.Context, conn *sql.Conn) (err error) {
	var version int
	if err := conn.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version > history.FileVersion {
		return history.ErrNewerFile
	}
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
	if version != history.FileVersion || !slices.Equal(found, []string{contentsTable, entriesTable}) {
		return errors.New("the tables are not those of the format")
	}
	return nil
}

func readEntries(ctx context.Context, conn *sql.Conn) (entries []history.SharedEntry, err error) {
	rows, err := conn.QueryContext(ctx, "SELECT ulid, kind, path, path_before, hash_before, hash_after, caller, "+
		"change_set, time, reverts_change_set FROM entries ORDER BY time, ulid")
	if err != nil {
		return nil, err
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()
	for rows.Next() {
		var (
			one   history.SharedEntry
			kind  string
			nanos int64
		)
		e := &one.Entry
		if err := rows.Scan(&one.UID, &kind, &e.Path, &e.PathBefore, &e.HashBefore, &e.HashAfter, &e.Caller,
			&e.ChangeSet, &nanos, &e.RevertsChangeSet); err != nil {
			return nil, err
		}
		e.Kind, e.Time = history.Kind(kind), time.Unix(0, nanos).UTC()
		if !ulid.IsValid(one.UID) || !one.IsValid() {
			return nil, fmt.Errorf("the entry %q is not valid", one.UID)
		}
		entries = append(entries, one)
	}
	return entries, rows.Err()
}

func readContents(ctx context.Context, conn *sql.Conn, maxSize int64) (contents map[string][]byte, err error) {
	rows, err := conn.QueryContext(ctx, "SELECT hash, data FROM contents")
	if err != nil {
		return nil, err
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()
	contents = map[string][]byte{}
	for rows.Next() {
		var (
			hash   string
			packed []byte
		)
		if err := rows.Scan(&hash, &packed); err != nil {
			return nil, err
		}
		content, err := decompress(packed, maxSize)
		if err != nil {
			return nil, fmt.Errorf("the content %q: %w", hash, err)
		}
		if domain.HashContent(content) != hash {
			return nil, fmt.Errorf("the content %q does not match its hash", hash)
		}
		contents[hash] = content
	}
	return contents, rows.Err()
}

func decompress(packed []byte, maxSize int64) ([]byte, error) {
	zipped, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return nil, err
	}
	content, err := io.ReadAll(io.LimitReader(zipped, maxSize+1))
	if err := errors.Join(err, zipped.Close()); err != nil {
		return nil, err
	}
	if int64(len(content)) > maxSize {
		return nil, fmt.Errorf("larger than %d bytes", maxSize)
	}
	return content, nil
}

func compress(content []byte) ([]byte, error) {
	var packed bytes.Buffer
	zipped := gzip.NewWriter(&packed)
	_, err := zipped.Write(content)
	if err := errors.Join(err, zipped.Close()); err != nil {
		return nil, err
	}
	return packed.Bytes(), nil
}

func insert(ctx context.Context, conn *sql.Conn, add history.File) (err error) {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, tx.Rollback())
		}
	}()
	for _, one := range add.Entries {
		e := one.Entry
		if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO entries VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
			one.UID, string(e.Kind), e.Path, e.PathBefore, e.HashBefore, e.HashAfter, e.Caller, e.ChangeSet,
			e.Time.UnixNano(), e.RevertsChangeSet); err != nil {
			return err
		}
	}
	for hash, content := range add.Contents {
		packed, err := compress(content)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO contents VALUES (?, ?)", hash, packed); err != nil {
			return err
		}
	}
	return tx.Commit()
}
