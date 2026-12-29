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
)

// listFileVersions lists the versions of the file at the path as it is now, and the hash of its content, which is empty
// where no version was made from content of its size.
func (u *Texts) listFileVersions(ctx context.Context, v domain.Vault, path string) ([]domain.TextVersion, string, error) {
	contentHash, err := u.findVersionedHash(ctx, v, path)
	if err != nil {
		return nil, "", fmt.Errorf("read %s: %w", path, err)
	}
	versions, err := u.listContentVersions(ctx, v, path, contentHash)
	return versions, contentHash, err
}

func (u *Texts) listContentVersions(ctx context.Context, v domain.Vault, path, contentHash string) ([]domain.TextVersion, error) {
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

func (u *Texts) findVersionedHash(ctx context.Context, v domain.Vault, path string) (string, error) {
	vault, err := u.readers.Open(v)
	if err != nil {
		return "", err
	}
	stat, err := vault.StatFile(ctx, path)
	if errors.Is(err, edit.ErrNotANote) {
		return u.GetContentHash(ctx, v, path)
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
	return u.GetContentHash(ctx, v, path)
}

// listRecords lists the records of the versions of the file at the path, for the content of the hash, and files at the
// path those that are filed at no file that has their root.
func (u *Texts) listRecords(ctx context.Context, v domain.Vault, path, contentHash string) ([]text.Record, error) {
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
		if err := u.fileRecord(ctx, v, reader, one, path); err != nil {
			return nil, err
		}
		records[i].Version.Path = path
	}
	return records, nil
}

func (u *Texts) fileRecord(ctx context.Context, v domain.Vault, reader textport.VersionReader, one text.Record, path string) error {
	if one.Version.Path != "" {
		paths, err := reader.ListRootPaths(ctx, one.Root)
		if err != nil || slices.Contains(paths, one.Version.Path) {
			return err
		}
	}
	writer, err := u.stores.OpenVersionWriter(v)
	if err != nil {
		return err
	}
	return writer.FileVersion(ctx, one.Version.File, path)
}

// takeFile records the version of the file of a text from the file itself, filed at the path. The device that made
// the text and one that received it both record it here.
func (u *Texts) takeFile(ctx context.Context, v domain.Vault, name, path string) (text.Record, error) {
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

func (u *Texts) deleteRecords(ctx context.Context, v domain.Vault, records []text.Record) error {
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

func (u *Texts) listVaultRecords(ctx context.Context, v domain.Vault) (textport.VersionReader, []text.Record, error) {
	reader, err := u.stores.OpenVersionReader(v)
	if err != nil {
		return nil, nil, err
	}
	records, err := reader.ListVersionsUnder(ctx, "")
	return reader, records, err
}

// listRecordPaths lists each file of the vault that has the root of one of the records once.
func listRecordPaths(ctx context.Context, reader textport.VersionReader, records []text.Record) ([]string, error) {
	roots := map[text.Root]bool{}
	var paths []string
	for _, one := range records {
		if roots[one.Root] {
			continue
		}
		roots[one.Root] = true
		found, err := reader.ListRootPaths(ctx, one.Root)
		if err != nil {
			return nil, err
		}
		paths = append(paths, found...)
	}
	slices.Sort(paths)
	return slices.Compact(paths), nil
}
