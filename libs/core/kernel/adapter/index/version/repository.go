// Package version stores the text versions of vault files in the index database.
package version

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/changefeed"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/sqlfile"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/sqlwrite"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

//go:embed sql/*.sql
var files embed.FS

func getStatement(name string) string { return sqlfile.Read(files, "sql", name) }

// Repository is the text versions of every vault. Reads go through read and
// writes through write, the pools the index database opens.
type Repository struct {
	read  *sql.DB
	write *sql.DB
	feed  *changefeed.Changes
}

// NewRepository is the versions over the index database's two pools. feed receives each change stored in the change feed.
func NewRepository(read, write *sql.DB, feed *changefeed.Changes) *Repository {
	return &Repository{read: read, write: write, feed: feed}
}

// ListContentVersions is the versions made from the content of the hash, the oldest first.
func (r *Repository) ListContentVersions(ctx context.Context, vaultID domain.VaultID, hash string) ([]text.Record, error) {
	return r.query(ctx, listContentSQL, string(vaultID), hash)
}

// ListNoteVersions is the versions made from a property the index holds of the note at the path, and those made from
// a property that are filed at it, the oldest first.
func (r *Repository) ListNoteVersions(ctx context.Context, vaultID domain.VaultID, path string) ([]text.Record, error) {
	return r.query(ctx, listNoteSQL, string(vaultID), path)
}

// ListVersionsUnder is the versions filed at a file, or at everything under a folder, the oldest first.
// The folder "" is the whole vault, with the versions filed at no file.
func (r *Repository) ListVersionsUnder(ctx context.Context, vaultID domain.VaultID, path string) ([]text.Record, error) {
	if path == "" {
		return r.query(ctx, listSQL, string(vaultID))
	}
	first, past := getRangeUnder(path)
	return r.query(ctx, listUnderSQL, string(vaultID), path, first, past)
}

// HasContentSize reports whether a version was made from content of the size.
func (r *Repository) HasContentSize(ctx context.Context, vaultID domain.VaultID, size int64) (bool, error) {
	var isThere bool
	if err := r.read.QueryRowContext(ctx, hasSizeSQL, string(vaultID), size).Scan(&isThere); err != nil {
		return false, fmt.Errorf("find versions of the size %d: %w", size, err)
	}
	return isThere, nil
}

// ListRootPaths is the files of the vault that have one of the roots, held or listed. A file of the size of a root whose
// hash the index does not hold is one of them.
func (r *Repository) ListRootPaths(ctx context.Context, vaultID domain.VaultID, roots []text.Root) (paths []string, err error) {
	if len(roots) == 0 {
		return nil, nil
	}
	encoded, err := encodeRoots(roots)
	if err != nil {
		return nil, err
	}
	rows, err := r.read.QueryContext(ctx, listRootPathsSQL, string(vaultID), encoded)
	if err != nil {
		return nil, fmt.Errorf("find the files of a text: %w", err)
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			return nil, fmt.Errorf("find the files of a text: %w", err)
		}
		paths = append(paths, path)
	}
	return paths, rows.Err()
}

// rootRow is a root as an element of the array list_root_paths.sql takes.
type rootRow struct {
	Size  int64  `json:"size"`
	Hash  string `json:"hash"`
	Key   string `json:"key"`
	Value string `json:"value"`
}

func encodeRoots(roots []text.Root) (string, error) {
	rows := make([]rootRow, 0, len(roots))
	for _, one := range roots {
		rows = append(rows, rootRow{Size: one.Size, Hash: one.Hash, Key: one.Property.Key, Value: one.Property.Value})
	}
	encoded, err := json.Marshal(rows)
	if err != nil {
		return "", fmt.Errorf("encode the roots of texts: %w", err)
	}
	return string(encoded), nil
}

// ListVersionsWithoutFile is the versions whose root no file of the vault has, held or listed, the oldest first. A file
// of the size of a root whose hash the index does not hold has it.
func (r *Repository) ListVersionsWithoutFile(ctx context.Context, vaultID domain.VaultID) ([]text.Record, error) {
	return r.query(ctx, listWithoutFileSQL, string(vaultID))
}

// SetVersionLost files the version of a file at no path, lost at the time.
func (r *Repository) SetVersionLost(ctx context.Context, vaultID domain.VaultID, file string, lostTime time.Time) error {
	if _, err := sqlwrite.Exec(ctx, r.write, getStatement("set_lost"), lostTime.UnixNano(), string(vaultID), file); err != nil {
		return fmt.Errorf("mark the version of the file %s as lost: %w", file, err)
	}
	return nil
}

// SaveVersion records a version, replacing the record of the same file, and in the same transaction marks the files that
// have its content to be read again. A version with no path keeps the one its file was filed at.
func (r *Repository) SaveVersion(ctx context.Context, vaultID domain.VaultID, one text.Record) error {
	v, root := one.Version, one.Root
	err := sqlwrite.RunInTransaction(ctx, r.write, func(tx *sqlwrite.Transaction) error {
		if _, err := tx.ExecContext(ctx, getStatement("save"),
			string(vaultID), v.File, one.FileSize, one.FileTime.UnixNano(), v.Path, v.PluginID, v.Key, string(v.Source), string(v.Kind),
			v.InputHash, v.TextHash, root.Size, root.Hash, root.Property.Key, root.Property.Value, v.IsPartial,
			v.CreateTime.UnixNano(), one.WriteTime.UnixNano()); err != nil {
			return err
		}
		if root.IsProperty() {
			return nil
		}
		_, err := tx.ExecContext(ctx, getStatement("clear_reading"), string(vaultID), root.Size, root.Hash)
		return err
	})
	if err != nil {
		return fmt.Errorf("save version %s of %s: %w", v.GetID(), v.Path, err)
	}
	return nil
}

// RemoveVersion removes the record of a file. A record that is not there is removed.
func (r *Repository) RemoveVersion(ctx context.Context, vaultID domain.VaultID, file string) error {
	if _, err := sqlwrite.Exec(ctx, r.write, getStatement("remove"), string(vaultID), file); err != nil {
		return fmt.Errorf("remove the version of the file %s: %w", file, err)
	}
	return nil
}

// SetVersionPath files the version at the path, where the moves and the deletions of the vault find it.
func (r *Repository) SetVersionPath(ctx context.Context, vaultID domain.VaultID, file, path string) error {
	if _, err := sqlwrite.Exec(ctx, r.write, getStatement("set_path"), path, string(vaultID), file); err != nil {
		return fmt.Errorf("file the version of the file %s at %s: %w", file, path, err)
	}
	return nil
}

// RecordFilesChanged stores the event of a change of each file in the change feed of the vault, so the plugins that
// follow it look at the files again. A path the index holds no file at is left out.
func (r *Repository) RecordFilesChanged(ctx context.Context, vaultID domain.VaultID, paths []string) error {
	err := sqlwrite.RunInTransaction(ctx, r.write, func(tx *sqlwrite.Transaction) error {
		for _, path := range paths {
			var vault, source int64
			err := tx.QueryRowContext(ctx, getStatement("source_row"), string(vaultID), path).Scan(&vault, &source)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return fmt.Errorf("find the source at %s: %w", path, err)
			}
			if err := changefeed.Record(ctx, tx, vault, source, manifest.EventFileChanged); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	r.feed.Publish(vaultID)
	return nil
}

// MoveVersions files the versions of what was at one path, and of everything
// under it, at the path it now has.
func (r *Repository) MoveVersions(ctx context.Context, vaultID domain.VaultID, from, to string) error {
	return sqlwrite.RunInTransaction(ctx, r.write, func(tx *sqlwrite.Transaction) error {
		return MoveVersionsInTx(ctx, tx, vaultID, from, to)
	})
}

// MoveVersionsInTx files the versions of what was at one path, and of
// everything under it, at the path it now has inside an open write transaction.
func MoveVersionsInTx(ctx context.Context, tx *sqlwrite.Transaction, vaultID domain.VaultID, from, to string) error {
	if from == to {
		return nil
	}
	first, past := getRangeUnder(from)
	// substr counts characters from one.
	fromLen := utf8.RuneCountInString(from) + 1
	if _, err := tx.ExecContext(ctx, getStatement("move"), to, fromLen, string(vaultID), from, first, past); err != nil {
		return fmt.Errorf("move the versions of %s to %s: %w", from, to, err)
	}
	return nil
}

// ReleaseVersions files the versions of the path, and of everything under it, at no file: they wait for a file that
// has their root.
func (r *Repository) ReleaseVersions(ctx context.Context, vaultID domain.VaultID, path string) error {
	first, past := getRangeUnder(path)
	if _, err := sqlwrite.Exec(ctx, r.write, getStatement("release"), string(vaultID), path, first, past); err != nil {
		return fmt.Errorf("release the versions of %s: %w", path, err)
	}
	return nil
}

func getRangeUnder(folder string) (first, past string) {
	return folder + "/", folder + "0"
}

func (r *Repository) query(ctx context.Context, query string, args ...any) ([]text.Record, error) {
	return scan(r.read.QueryContext(ctx, query, args...))
}

func scan(rows *sql.Rows, queryErr error) (out []text.Record, err error) {
	if queryErr != nil {
		return nil, fmt.Errorf("read versions: %w", queryErr)
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()
	for rows.Next() {
		var one text.Record
		var fileTime, created, written, lost int64
		v, root := &one.Version, &one.Root
		if err := rows.Scan(&v.File, &one.FileSize, &fileTime, &v.Path, &v.PluginID, &v.Key, &v.Source, &v.Kind, &v.InputHash, &v.TextHash,
			&root.Size, &root.Hash, &root.Property.Key, &root.Property.Value, &v.IsPartial, &created, &written, &lost); err != nil {
			return nil, fmt.Errorf("read versions: %w", err)
		}
		if v.Source == "" {
			v.SourceProperty = root.Property
		}
		one.FileTime, one.WriteTime, v.CreateTime = getTime(fileTime), getTime(written), getTime(created)
		if lost != 0 {
			one.LostTime = getTime(lost)
		}
		out = append(out, one)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read versions: %w", err)
	}
	return out, nil
}

func getTime(nanos int64) time.Time { return time.Unix(0, nanos).UTC() }
