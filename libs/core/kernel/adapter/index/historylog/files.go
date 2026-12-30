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
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/revisions"
)

// FileRepository reads and writes what the history holds of its files, and counts the changes of the history of
// each vault that did not come from a write on this device.
type FileRepository struct {
	read, write *sql.DB
	changes     *revisions.Counter[domain.VaultID]
}

// NewFileRepository returns the repository over the pools of the index, counting into changes.
func NewFileRepository(read, write *sql.DB, changes *revisions.Counter[domain.VaultID]) *FileRepository {
	return &FileRepository{read: read, write: write, changes: changes}
}

// GetRevision returns the count of the changes of the history of the vault that came from elsewhere, and a channel
// that closes at the next change of any vault.
func (r *FileRepository) GetRevision(vaultID domain.VaultID) (uint64, <-chan struct{}) {
	return r.changes.GetRevision(vaultID)
}

// ListUnwritten returns the entries of the vault that are in no file and were recorded no later than until, oldest
// first.
func (r *FileRepository) ListUnwritten(ctx context.Context, vaultID domain.VaultID, until time.Time) (entries []history.SharedEntry, err error) {
	rows, err := r.read.QueryContext(ctx, listUnwrittenSQL, string(vaultID), until.UnixNano())
	if err != nil {
		return nil, fmt.Errorf("list the unwritten history of %s: %w", vaultID, err)
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()
	for rows.Next() {
		one, err := scanShared(rows)
		if err != nil {
			return nil, fmt.Errorf("list the unwritten history of %s: %w", vaultID, err)
		}
		entries = append(entries, one)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list the unwritten history of %s: %w", vaultID, err)
	}
	return entries, nil
}

// ClaimEntries puts the entries that are in no file into the file, each no earlier than notBefore, and returns them
// as they are after it. No save merges into a claimed entry.
func (r *FileRepository) ClaimEntries(
	ctx context.Context, ids []history.EntryID, file string, notBefore time.Time,
) (claimed []history.SharedEntry, err error) {
	var floor int64
	if !notBefore.IsZero() {
		floor = notBefore.UnixNano()
	}
	err = sqlwrite.RunInTransaction(ctx, r.write, func(tx *sqlwrite.Transaction) error {
		claimed = nil
		for _, id := range ids {
			one, err := scanShared(tx.QueryRowContext(ctx, claimSQL, file, floor, id))
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			claimed = append(claimed, one)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("put the history into %s: %w", file, err)
	}
	return claimed, nil
}

// ConfirmEntries records that the file holds the entries claimed for it.
func (r *FileRepository) ConfirmEntries(ctx context.Context, ids []history.EntryID, file string) error {
	err := sqlwrite.RunInTransaction(ctx, r.write, func(tx *sqlwrite.Transaction) error {
		for _, id := range ids {
			if _, err := tx.ExecContext(ctx, confirmSQL, file, id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("record the history of %s: %w", file, err)
	}
	return nil
}

// ReleaseEntries takes the entries out of the file they were claimed for.
func (r *FileRepository) ReleaseEntries(ctx context.Context, ids []history.EntryID) error {
	err := sqlwrite.RunInTransaction(ctx, r.write, func(tx *sqlwrite.Transaction) error {
		for _, id := range ids {
			if _, err := tx.ExecContext(ctx, releaseSQL, id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("release the history: %w", err)
	}
	return nil
}

// ListUnknown returns the entries whose ULID the history of the vault does not hold.
func (r *FileRepository) ListUnknown(
	ctx context.Context, vaultID domain.VaultID, entries []history.SharedEntry,
) ([]history.SharedEntry, error) {
	var unknown []history.SharedEntry
	for _, one := range entries {
		var isKnown bool
		if err := r.read.QueryRowContext(ctx, hasEntrySQL, string(vaultID), one.UID).Scan(&isKnown); err != nil {
			return nil, fmt.Errorf("find the change %s in %s: %w", one.UID, vaultID, err)
		}
		if !isKnown {
			unknown = append(unknown, one)
		}
	}
	return unknown, nil
}

func (r *FileRepository) AddShared(ctx context.Context, vaultID domain.VaultID, file string, entries []history.SharedEntry) error {
	err := sqlwrite.RunInTransaction(ctx, r.write, func(tx *sqlwrite.Transaction) error {
		for _, one := range entries {
			e := one.Entry
			if _, err := tx.ExecContext(ctx, addSharedSQL, string(vaultID), string(e.Kind), e.Path, e.PathBefore,
				e.HashBefore, e.HashAfter, e.Caller, e.ChangeSet, e.Time.UnixNano(), e.RevertsChangeSet,
				one.UID, file); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("add the history of %s to %s: %w", file, vaultID, err)
	}
	r.changes.Report(vaultID)
	return nil
}

// ListFiles returns what is known of the files of the history of the vault.
func (r *FileRepository) ListFiles(ctx context.Context, vaultID domain.VaultID) (files []history.FileState, err error) {
	rows, err := r.read.QueryContext(ctx, listFilesSQL, string(vaultID))
	if err != nil {
		return nil, fmt.Errorf("list the history files of %s: %w", vaultID, err)
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()
	for rows.Next() {
		var (
			one            history.FileState
			modified, last int64
		)
		if err := rows.Scan(&one.Name, &one.Size, &modified, &last, &one.IsCurrent); err != nil {
			return nil, fmt.Errorf("list the history files of %s: %w", vaultID, err)
		}
		one.ModTime = time.Unix(0, modified).UTC()
		if last != 0 {
			one.LastTime = time.Unix(0, last).UTC()
		}
		files = append(files, one)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list the history files of %s: %w", vaultID, err)
	}
	return files, nil
}

// SaveFile keeps what is known of the file. A current file closes the one that was current before it.
func (r *FileRepository) SaveFile(ctx context.Context, vaultID domain.VaultID, file history.FileState) error {
	var last int64
	if !file.LastTime.IsZero() {
		last = file.LastTime.UnixNano()
	}
	err := sqlwrite.RunInTransaction(ctx, r.write, func(tx *sqlwrite.Transaction) error {
		if file.IsCurrent {
			if _, err := tx.ExecContext(ctx, closeFilesSQL, string(vaultID)); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, saveFileSQL, string(vaultID), file.Name, file.Size, file.ModTime.UnixNano(), last, file.IsCurrent)
		return err
	})
	if err != nil {
		return fmt.Errorf("keep the history file %s of %s: %w", file.Name, vaultID, err)
	}
	return nil
}

// ForgetFile drops what is known of the file and leaves its entries.
func (r *FileRepository) ForgetFile(ctx context.Context, vaultID domain.VaultID, name string) error {
	if _, err := r.write.ExecContext(ctx, forgetFileSQL, string(vaultID), name); err != nil {
		return fmt.Errorf("forget the history file %s of %s: %w", name, vaultID, err)
	}
	return nil
}

// RemoveFileEntries drops the entries of the file and what is known of it.
func (r *FileRepository) RemoveFileEntries(ctx context.Context, vaultID domain.VaultID, name string) error {
	err := sqlwrite.RunInTransaction(ctx, r.write, func(tx *sqlwrite.Transaction) error {
		if _, err := tx.ExecContext(ctx, removeOfFileSQL, string(vaultID), name); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, forgetFileSQL, string(vaultID), name)
		return err
	})
	if err != nil {
		return fmt.Errorf("drop the history of %s in %s: %w", name, vaultID, err)
	}
	r.changes.Report(vaultID)
	return nil
}

// RemoveVaultEntries drops the history of the vault and what is known of its files.
func (r *FileRepository) RemoveVaultEntries(ctx context.Context, vaultID domain.VaultID) error {
	err := sqlwrite.RunInTransaction(ctx, r.write, func(tx *sqlwrite.Transaction) error {
		if _, err := tx.ExecContext(ctx, removeOfVaultSQL, string(vaultID)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, forgetFilesSQL, string(vaultID))
		return err
	})
	if err != nil {
		return fmt.Errorf("delete the history of %s: %w", vaultID, err)
	}
	r.changes.Report(vaultID)
	return nil
}

// ListVaultHashes returns every content hash an entry of the vault references.
func (r *FileRepository) ListVaultHashes(ctx context.Context, vaultID domain.VaultID) (hashes []string, err error) {
	rows, err := r.read.QueryContext(ctx, listVaultHashesSQL, string(vaultID))
	if err != nil {
		return nil, fmt.Errorf("list the contents of the history of %s: %w", vaultID, err)
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()
	for rows.Next() {
		var hash string
		if err := rows.Scan(&hash); err != nil {
			return nil, fmt.Errorf("list the contents of the history of %s: %w", vaultID, err)
		}
		hashes = append(hashes, hash)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list the contents of the history of %s: %w", vaultID, err)
	}
	return hashes, nil
}

func scanShared(s scanner) (history.SharedEntry, error) {
	var (
		one   history.SharedEntry
		kind  string
		nanos int64
	)
	e := &one.Entry
	if err := s.Scan(&e.ID, &kind, &e.Path, &e.PathBefore, &e.HashBefore, &e.HashAfter, &e.Caller, &e.ChangeSet, &nanos,
		&e.RevertsChangeSet, &one.UID); err != nil {
		return history.SharedEntry{}, err
	}
	e.Kind, e.Time = history.Kind(kind), time.Unix(0, nanos).UTC()
	return one, nil
}
