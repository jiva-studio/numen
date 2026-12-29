// Package historylog stores the history of the vaults in the index: one row for each write through the core, and
// the recorder the vault writer hands each write to.
package historylog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/sqlwrite"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/history"
)

// Repository is the history over the two pools of the index database.
type Repository struct {
	read  *sql.DB
	write *sql.DB
}

// NewRepository is the history over the index database's two pools.
func NewRepository(read, write *sql.DB) *Repository {
	return &Repository{read: read, write: write}
}

// ListFileEntries returns the entries of the file at path, oldest first.
func (r *Repository) ListFileEntries(ctx context.Context, vaultID domain.VaultID, path string) ([]history.Entry, error) {
	entries, err := r.list(ctx, vaultID, listOfFileSQL, path)
	if err != nil {
		return nil, fmt.Errorf("list the history of %s in %s: %w", path, vaultID, err)
	}
	return entries, nil
}

// ListChangeSetEntries returns the entries of the change set, oldest first.
func (r *Repository) ListChangeSetEntries(ctx context.Context, vaultID domain.VaultID, changeSet string) ([]history.Entry, error) {
	entries, err := r.list(ctx, vaultID, listOfChangeSetSQL, changeSet)
	if err != nil {
		return nil, fmt.Errorf("list the history of change set %s in %s: %w", changeSet, vaultID, err)
	}
	return entries, nil
}

// ListChanges returns the entries of the vault the query keeps, newest first.
func (r *Repository) ListChanges(ctx context.Context, vaultID domain.VaultID, q history.Query) ([]history.Entry, error) {
	entries, err := r.list(ctx, vaultID, listChangesSQL, q.Before, q.Path, string(q.Source), q.Caller, q.GetLimit())
	if err != nil {
		return nil, fmt.Errorf("list the history of %s: %w", vaultID, err)
	}
	return entries, nil
}

// FindEntry fails with history.ErrEntryNotFound for an id another vault holds or none does.
func (r *Repository) FindEntry(ctx context.Context, vaultID domain.VaultID, id history.EntryID) (history.Entry, error) {
	_, entry, err := scan(r.read.QueryRowContext(ctx, findEntrySQL, string(vaultID), id))
	if errors.Is(err, sql.ErrNoRows) {
		return history.Entry{}, fmt.Errorf("find change %d in %s: %w", id, vaultID, history.ErrEntryNotFound)
	}
	if err != nil {
		return history.Entry{}, fmt.Errorf("find change %d in %s: %w", id, vaultID, err)
	}
	return entry, nil
}

// HasChangeAfter reports whether an entry of the vault after the position wrote the path, or moved or removed the file or a
// folder above it.
func (r *Repository) HasChangeAfter(ctx context.Context, vaultID domain.VaultID, path string, after history.Position) (bool, error) {
	var isChanged bool
	if err := r.read.QueryRowContext(ctx, hasChangeAfterSQL, string(vaultID), after.Time.UnixNano(), path, after.ID).Scan(&isChanged); err != nil {
		return false, fmt.Errorf("find the changes of %s after %d in %s: %w", path, after.ID, vaultID, err)
	}
	return isChanged, nil
}

// RemoveEntriesBefore drops the entries of every vault recorded before the instant.
func (r *Repository) RemoveEntriesBefore(ctx context.Context, before time.Time) error {
	if _, err := r.write.ExecContext(ctx, removeBeforeSQL, before.UnixNano()); err != nil {
		return fmt.Errorf("drop the history before %s: %w", before.Format(time.RFC3339), err)
	}
	return nil
}

// ListReferencedHashes returns every content hash an entry references, the one whose last reference is oldest first.
func (r *Repository) ListReferencedHashes(ctx context.Context) (hashes []string, err error) {
	rows, err := r.read.QueryContext(ctx, listHashesSQL)
	if err != nil {
		return nil, fmt.Errorf("list the contents the history references: %w", err)
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()
	for rows.Next() {
		var hash string
		if err := rows.Scan(&hash); err != nil {
			return nil, fmt.Errorf("list the contents the history references: %w", err)
		}
		hashes = append(hashes, hash)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list the contents the history references: %w", err)
	}
	return hashes, nil
}

func (r *Repository) list(
	ctx context.Context, vaultID domain.VaultID, query string, args ...any,
) ([]history.Entry, error) {
	entries, err := r.listEntries(ctx, query, append([]any{string(vaultID)}, args...)...)
	if err != nil {
		return nil, err
	}
	reverts, err := r.listReverts(ctx, vaultID)
	if err != nil {
		return nil, err
	}
	history.MarkReverted(entries, reverts)
	return entries, nil
}

func (r *Repository) listReverts(ctx context.Context, vaultID domain.VaultID) (reverts []history.Revert, err error) {
	rows, err := r.read.QueryContext(ctx, listRevertsSQL, string(vaultID))
	if err != nil {
		return nil, err
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()
	for rows.Next() {
		var (
			one   history.Revert
			nanos int64
		)
		if err := rows.Scan(&one.ChangeSet, &one.Reverts, &nanos, &one.Last.ID); err != nil {
			return nil, err
		}
		one.Last.Time = time.Unix(0, nanos).UTC()
		reverts = append(reverts, one)
	}
	return reverts, rows.Err()
}

func (r *Repository) listEntries(ctx context.Context, query string, args ...any) (entries []history.Entry, err error) {
	rows, err := r.read.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()
	for rows.Next() {
		_, entry, err := scan(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

func (r *Repository) addEntry(ctx context.Context, vaultID domain.VaultID, entry history.Entry, uid string, window time.Duration) error {
	err := sqlwrite.RunInTransaction(ctx, r.write, func(tx *sqlwrite.Transaction) error {
		entry, err := limitTime(ctx, tx, vaultID, entry)
		if err != nil {
			return err
		}
		isMerged, err := mergeEntry(ctx, tx, vaultID, entry, window)
		if err != nil || isMerged {
			return err
		}
		_, err = tx.ExecContext(ctx, addSQL, string(vaultID), string(entry.Kind), entry.Path, entry.PathBefore,
			entry.HashBefore, entry.HashAfter, entry.Caller, entry.ChangeSet, entry.Time.UnixNano(),
			entry.RevertsChangeSet, uid)
		return err
	})
	if err != nil {
		return fmt.Errorf("record the %s of %s in %s: %w", entry.Kind, entry.Path, vaultID, err)
	}
	return nil
}

func limitTime(
	ctx context.Context, tx *sqlwrite.Transaction, vaultID domain.VaultID, entry history.Entry,
) (history.Entry, error) {
	var last int64
	err := tx.QueryRowContext(ctx, lastTimeOfCurrentFileSQL, string(vaultID)).Scan(&last)
	if errors.Is(err, sql.ErrNoRows) {
		return entry, nil
	}
	if err != nil {
		return history.Entry{}, err
	}
	if entry.Time.UnixNano() < last {
		entry.Time = time.Unix(0, last).UTC()
	}
	return entry, nil
}

func mergeEntry(
	ctx context.Context, tx *sqlwrite.Transaction, vaultID domain.VaultID, entry history.Entry, window time.Duration,
) (bool, error) {
	id, last, err := scan(tx.QueryRowContext(ctx, lastOfFileSQL, string(vaultID), entry.Path))
	if errors.Is(err, sql.ErrNoRows) || err == nil && !history.CanMerge(last, entry, window) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	merged, err := tx.ExecContext(ctx, mergeSQL, entry.HashAfter, entry.Time.UnixNano(), id)
	if err != nil {
		return false, err
	}
	count, err := merged.RowsAffected()
	return count > 0, err
}

type scanner interface{ Scan(dest ...any) error }

func scan(s scanner) (history.EntryID, history.Entry, error) {
	var (
		id    history.EntryID
		e     history.Entry
		kind  string
		nanos int64
	)
	if err := s.Scan(&id, &kind, &e.Path, &e.PathBefore, &e.HashBefore, &e.HashAfter, &e.Caller, &e.ChangeSet, &nanos,
		&e.RevertsChangeSet); err != nil {
		return 0, history.Entry{}, err
	}
	e.ID = id
	e.Kind = history.Kind(kind)
	e.Time = time.Unix(0, nanos).UTC()
	return id, e, nil
}
