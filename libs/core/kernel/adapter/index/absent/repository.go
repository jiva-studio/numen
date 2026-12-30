// Package absent stores the registry of the files a vault lists and does not hold.
package absent

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/sqlwrite"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
)

// Repository is the registry over the two pools of the index database.
type Repository struct {
	read  *sql.DB
	write *sql.DB
}

// NewRepository is the registry over the index database's two pools.
func NewRepository(read, write *sql.DB) *Repository {
	return &Repository{read: read, write: write}
}

// PutAbsentFiles replaces the entry of each path.
func (r *Repository) PutAbsentFiles(ctx context.Context, v domain.Vault, files []vault.AbsentFile) error {
	err := sqlwrite.RunInTransaction(ctx, r.write, func(tx *sqlwrite.Transaction) error {
		for _, f := range files {
			if _, err := tx.ExecContext(ctx, putSQL, string(v.ID), f.Path, f.Size, f.Mtime.UnixNano(), f.Hash, f.Provider); err != nil {
				return fmt.Errorf("put %s: %w", f.Path, err)
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("put absent files of %s: %w", v.ID, err)
	}
	return nil
}

// ListAbsentFiles returns every entry of the vault, by path.
func (r *Repository) ListAbsentFiles(ctx context.Context, v domain.Vault) (files []vault.AbsentFile, err error) {
	rows, err := r.read.QueryContext(ctx, listSQL, string(v.ID))
	if err != nil {
		return nil, fmt.Errorf("list absent files of %s: %w", v.ID, err)
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()
	for rows.Next() {
		f, scanErr := scan(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("list absent files of %s: %w", v.ID, scanErr)
		}
		files = append(files, f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list absent files of %s: %w", v.ID, err)
	}
	return files, nil
}

// GetAbsentFile returns the entry of the path, and false where there is none.
func (r *Repository) GetAbsentFile(ctx context.Context, v domain.Vault, path string) (vault.AbsentFile, bool, error) {
	f, err := scan(r.read.QueryRowContext(ctx, getSQL, string(v.ID), path))
	if errors.Is(err, sql.ErrNoRows) {
		return vault.AbsentFile{}, false, nil
	}
	if err != nil {
		return vault.AbsentFile{}, false, fmt.Errorf("get absent file %s of %s: %w", path, v.ID, err)
	}
	return f, true, nil
}

func (r *Repository) RemoveAbsentFiles(ctx context.Context, v domain.Vault, paths []string) error {
	err := sqlwrite.RunInTransaction(ctx, r.write, func(tx *sqlwrite.Transaction) error {
		for _, p := range paths {
			if _, err := tx.ExecContext(ctx, removeSQL, string(v.ID), p); err != nil {
				return fmt.Errorf("remove %s: %w", p, err)
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("remove absent files of %s: %w", v.ID, err)
	}
	return nil
}

type scanner interface{ Scan(dest ...any) error }

func scan(s scanner) (vault.AbsentFile, error) {
	var f vault.AbsentFile
	var mtime int64
	if err := s.Scan(&f.Path, &f.Size, &mtime, &f.Hash, &f.Provider); err != nil {
		return vault.AbsentFile{}, err
	}
	f.Mtime = time.Unix(0, mtime).UTC()
	return f, nil
}

// RemoveAbsentFilesOfProviders deletes the entries of the providers in every vault. The text versions of the files stay, and so do
// the lists of the providers: a text of a file that only they listed is not deleted.
func (r *Repository) RemoveAbsentFilesOfProviders(ctx context.Context, providers []string) error {
	err := sqlwrite.RunInTransaction(ctx, r.write, func(tx *sqlwrite.Transaction) error {
		for _, provider := range providers {
			for _, statement := range []string{releaseTextsSQL, removeProviderSQL} {
				if _, err := tx.ExecContext(ctx, statement, provider); err != nil {
					return fmt.Errorf("remove the entries of %s: %w", provider, err)
				}
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("remove absent files of providers: %w", err)
	}
	return nil
}

// PutFileList records that the provider lists files of the vault. A list that is recorded keeps its time.
func (r *Repository) PutFileList(ctx context.Context, v domain.Vault, provider string) error {
	if _, err := r.write.ExecContext(ctx, putFileListSQL, string(v.ID), provider); err != nil {
		return fmt.Errorf("put the list of the files %s lists of %s: %w", provider, v.ID, err)
	}
	return nil
}

// PutCompleteTime replaces the time since when the files the provider lists of the vault are complete.
func (r *Repository) PutCompleteTime(ctx context.Context, v domain.Vault, provider string, at time.Time) error {
	if _, err := r.write.ExecContext(ctx, putCompleteTimeSQL, string(v.ID), provider, at.UnixNano()); err != nil {
		return fmt.Errorf("put the time of the files %s lists of %s: %w", provider, v.ID, err)
	}
	return nil
}

// ListCompleteTimes returns the time of each provider that lists files of the vault, by its id. The time of a list that
// was never complete is zero.
func (r *Repository) ListCompleteTimes(ctx context.Context, v domain.Vault) (times map[string]time.Time, err error) {
	rows, err := r.read.QueryContext(ctx, listCompleteTimesSQL, string(v.ID))
	if err != nil {
		return nil, fmt.Errorf("list the times of the file lists of %s: %w", v.ID, err)
	}
	defer func() { err = sqlwrite.JoinClose(err, rows.Close()) }()
	times = map[string]time.Time{}
	for rows.Next() {
		var provider string
		var at int64
		if err := rows.Scan(&provider, &at); err != nil {
			return nil, fmt.Errorf("list the times of the file lists of %s: %w", v.ID, err)
		}
		times[provider] = time.Time{}
		if at != 0 {
			times[provider] = time.Unix(0, at).UTC()
		}
	}
	return times, rows.Err()
}
