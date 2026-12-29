package textversion

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/port/textport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// textRecords finds the records of the texts of a file, and changes the records together with their files.
type textRecords struct {
	stores  VersionStores
	files   TextFileStores
	readers vaultport.VaultReaders
	hashes  contentHasher
}

func (u textRecords) listFileVersions(ctx context.Context, v domain.Vault, path string) ([]domain.TextVersion, string, error) {
	contentHash, err := u.findVersionedHash(ctx, v, path)
	if err != nil {
		return nil, "", fmt.Errorf("read %s: %w", path, err)
	}
	versions, err := u.listContentVersions(ctx, v, path, contentHash)
	return versions, contentHash, err
}

func (u textRecords) listContentVersions(ctx context.Context, v domain.Vault, path, contentHash string) ([]domain.TextVersion, error) {
	records, err := u.listRecords(ctx, v, path, contentHash)
	if err != nil {
		return nil, err
	}
	var versions []domain.TextVersion
	for _, one := range text.ChooseRecords(records) {
		versions = append(versions, one.Version)
	}
	return versions, nil
}

func (u textRecords) findVersionedHash(ctx context.Context, v domain.Vault, path string) (string, error) {
	vault, err := u.readers.Open(v)
	if err != nil {
		return "", err
	}
	stat, err := vault.StatFile(ctx, path)
	if errors.Is(err, edit.ErrNotANote) {
		return u.hashes.getContentHash(ctx, v, path)
	}
	if err != nil {
		return "", markFileFailure(ctx, err)
	}
	reader, err := u.stores.OpenVersionReader(v)
	if err != nil {
		return "", err
	}
	hasVersions, err := reader.HasContentSize(ctx, stat.Size)
	if err != nil || !hasVersions {
		return "", err
	}
	return u.hashes.getContentHash(ctx, v, path)
}

func (u textRecords) listRecords(ctx context.Context, v domain.Vault, path, contentHash string) ([]text.Record, error) {
	reader, err := u.stores.OpenVersionReader(v)
	if err != nil {
		return nil, err
	}
	records, err := reader.ListNoteVersions(ctx, path)
	if err != nil {
		return nil, err
	}
	if contentHash != "" {
		found, err := reader.ListContentVersions(ctx, contentHash)
		if err != nil {
			return nil, err
		}
		records = append(records, found...)
	}
	for i, one := range records {
		if one.Version.Path == path {
			continue
		}
		if err := u.setRecordPath(ctx, v, reader, one, path); err != nil {
			return nil, err
		}
		records[i].Version.Path = path
	}
	return records, nil
}

func (u textRecords) setRecordPath(ctx context.Context, v domain.Vault, reader textport.VersionReader, one text.Record, path string) error {
	if one.Version.Path != "" {
		paths, err := reader.ListRootPaths(ctx, []text.Root{one.Root})
		if err != nil || slices.Contains(paths, one.Version.Path) {
			return err
		}
	}
	writer, err := u.stores.OpenVersionWriter(v)
	if err != nil {
		return err
	}
	return writer.SetVersionPath(ctx, one.Version.File, path)
}

func (u textRecords) takeFile(ctx context.Context, v domain.Vault, name, path string) (text.Record, error) {
	files, err := u.files.Open(v)
	if err != nil {
		return text.Record{}, err
	}
	record, err := files.ReadTextRecord(ctx, name)
	if err != nil {
		return text.Record{}, err
	}
	file, err := files.ReadTextFile(ctx, name)
	if err != nil {
		return text.Record{}, err
	}
	if file.TextHash != record.Version.TextHash {
		return text.Record{}, fmt.Errorf("%w: %s has not the text of its header", text.ErrDamagedFile, name)
	}
	record.Version.Path = path
	writer, err := u.stores.OpenVersionWriter(v)
	if err != nil {
		return text.Record{}, err
	}
	return record, writer.SaveVersion(ctx, record)
}

func (u textRecords) deleteRecords(ctx context.Context, v domain.Vault, records []text.Record) error {
	if len(records) == 0 {
		return nil
	}
	files, err := u.files.Open(v)
	if err != nil {
		return err
	}
	writer, err := u.stores.OpenVersionWriter(v)
	if err != nil {
		return err
	}
	var failed []error
	for _, one := range records {
		// The record goes last: a file that stays is a text that is still there.
		if err := files.DeleteTextFile(ctx, one.Version.File); err != nil {
			failed = append(failed, fmt.Errorf("delete the text %s of %s: %w", one.Version.GetID(), one.Version.Path, err))
			continue
		}
		if err := writer.RemoveVersion(ctx, one.Version.File); err != nil {
			failed = append(failed, fmt.Errorf("remove version %s of %s: %w", one.Version.GetID(), one.Version.Path, err))
		}
	}
	return errors.Join(failed...)
}

// findRootPath finds a file of the vault that has the root now, and returns "" where none has. A file whose content cannot be
// read has it not.
func (u textRecords) findRootPath(ctx context.Context, v domain.Vault, root text.Root) (string, error) {
	reader, err := u.stores.OpenVersionReader(v)
	if err != nil {
		return "", err
	}
	paths, err := reader.ListRootPaths(ctx, []text.Root{root})
	if err != nil {
		return "", err
	}
	for _, path := range paths {
		if root.IsProperty() {
			return path, nil
		}
		hash, err := u.hashes.getContentHash(ctx, v, path)
		if err != nil && !errors.Is(err, text.ErrFileUnreadable) {
			return "", err
		}
		if err == nil && hash == root.Hash {
			return path, nil
		}
	}
	return "", nil
}

func listRecordPaths(ctx context.Context, reader textport.VersionReader, records []text.Record) ([]string, error) {
	seen := map[text.Root]bool{}
	var roots []text.Root
	for _, one := range records {
		if !seen[one.Root] {
			seen[one.Root] = true
			roots = append(roots, one.Root)
		}
	}
	return reader.ListRootPaths(ctx, roots)
}
