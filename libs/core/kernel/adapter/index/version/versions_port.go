package version

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/port/textport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// IndexVersions is the text versions the index database records, one vault at a time.
type IndexVersions struct {
	repo *Repository
}

// NewIndexVersions wraps a Repository as a textversion.VersionStores.
func NewIndexVersions(r *Repository) IndexVersions {
	return IndexVersions{repo: r}
}

func (r IndexVersions) OpenVersionReader(v domain.Vault) (textport.VersionReader, error) {
	return vaultVersions{repo: r.repo, vault: v.ID}, nil
}

func (r IndexVersions) OpenVersionWriter(v domain.Vault) (textport.VersionWriter, error) {
	return vaultVersions{repo: r.repo, vault: v.ID}, nil
}

func (r IndexVersions) OpenLostVersions(v domain.Vault) (textport.LostVersions, error) {
	return vaultVersions{repo: r.repo, vault: v.ID}, nil
}

func (r IndexVersions) OpenContentHashes(v domain.Vault) (textport.ContentHashes, error) {
	return vaultVersions{repo: r.repo, vault: v.ID}, nil
}

type vaultVersions struct {
	repo  *Repository
	vault domain.VaultID
}

func (r vaultVersions) ListContentVersions(ctx context.Context, hash string) ([]text.Record, error) {
	return r.repo.ListContentVersions(ctx, r.vault, hash)
}

func (r vaultVersions) ListNoteVersions(ctx context.Context, path string) ([]text.Record, error) {
	return r.repo.ListNoteVersions(ctx, r.vault, path)
}

func (r vaultVersions) ListVersionsUnder(ctx context.Context, path string) ([]text.Record, error) {
	return r.repo.ListVersionsUnder(ctx, r.vault, path)
}

func (r vaultVersions) HasContentSize(ctx context.Context, size int64) (bool, error) {
	return r.repo.HasContentSize(ctx, r.vault, size)
}

func (r vaultVersions) ListRootPaths(ctx context.Context, roots []text.Root) ([]string, error) {
	return r.repo.ListRootPaths(ctx, r.vault, roots)
}

func (r vaultVersions) SaveVersion(ctx context.Context, version text.Record) error {
	return r.repo.SaveVersion(ctx, r.vault, version)
}

func (r vaultVersions) RemoveVersion(ctx context.Context, file string) error {
	return r.repo.RemoveVersion(ctx, r.vault, file)
}

func (r vaultVersions) SetVersionPath(ctx context.Context, file, path string) error {
	return r.repo.SetVersionPath(ctx, r.vault, file, path)
}

func (r vaultVersions) ListVersionsWithoutFile(ctx context.Context) ([]text.Record, error) {
	return r.repo.ListVersionsWithoutFile(ctx, r.vault)
}

func (r vaultVersions) SetVersionLost(ctx context.Context, file string, lostTime time.Time) error {
	return r.repo.SetVersionLost(ctx, r.vault, file, lostTime)
}

func (r vaultVersions) RecordFilesChanged(ctx context.Context, paths []string) error {
	return r.repo.RecordFilesChanged(ctx, r.vault, paths)
}

func (r vaultVersions) FindContentHash(ctx context.Context, path string) (text.ContentHash, bool, error) {
	return r.repo.FindContentHash(ctx, r.vault, path)
}

func (r vaultVersions) SaveContentHash(ctx context.Context, record text.ContentHash) error {
	return r.repo.SaveContentHash(ctx, r.vault, record)
}
