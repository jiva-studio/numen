package textversion

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
)

// ReadFiles brings the records of the text versions of a vault up to date with the files of its texts: another device
// adds, replaces and deletes them.
type ReadFiles struct {
	texts   *Texts
	changes versionReporter

	mu      sync.Mutex
	skipped map[skippedFile]time.Time
}

// skippedFile is a file of a text that could not be read, and is reported once for each time it was written.
type skippedFile struct {
	vault domain.VaultID
	name  string
}

// NewReadFiles returns the use case over the texts. changes receives every file of a vault whose versions changed.
func NewReadFiles(texts *Texts, changes *Changes) *ReadFiles {
	return &ReadFiles{texts: texts, changes: changes, skipped: map[skippedFile]time.Time{}}
}

// Execute records the files that are new or changed and drops the records of those that are gone. The files of the
// vault whose texts changed are read again by the index. It returns in skipped the files that are damaged or of a
// newer version; the others are recorded.
func (u *ReadFiles) Execute(ctx context.Context, v domain.Vault) (skipped SkippedFiles, err error) {
	// The records come first: a text written between the two lists has a file and no record here, never the reverse.
	reader, err := u.texts.records.stores.OpenVersionReader(v)
	if err != nil {
		return nil, err
	}
	records, err := reader.ListVersionsUnder(ctx, "")
	if err != nil {
		return nil, err
	}
	files, err := u.texts.records.files.Open(v)
	if err != nil {
		return nil, err
	}
	found, err := files.ListTextFiles(ctx)
	if err != nil {
		return nil, err
	}
	known := make(map[string]text.Record, len(records))
	for _, one := range records {
		known[one.Version.File] = one
	}
	var changed []text.Record
	for _, file := range found {
		record, isKnown := known[file.Path]
		if isKnown && record.FileSize == file.Size && record.FileTime.Equal(file.ModTime) {
			delete(known, file.Path)
			continue
		}
		taken, err := u.texts.records.takeFile(ctx, v, file.Path, "")
		if errors.Is(err, text.ErrDamagedFile) || errors.Is(err, text.ErrNewerFile) {
			skipped = append(skipped, u.skip(v.ID, file, err)...)
			continue
		}
		if errors.Is(err, text.ErrNoText) {
			continue
		}
		if err != nil {
			return skipped, err
		}
		delete(known, file.Path)
		if !isKnown {
			changed = append(changed, taken)
		}
	}
	// What is left has no file, or one that is damaged now.
	gone, err := u.dropRecords(ctx, v, known)
	if err != nil {
		return skipped, err
	}
	paths, err := listRecordPaths(ctx, reader, append(changed, gone...))
	if err != nil {
		return skipped, err
	}
	return skipped, u.reportPaths(ctx, v, paths)
}

func (u *ReadFiles) dropRecords(ctx context.Context, v domain.Vault, gone map[string]text.Record) ([]text.Record, error) {
	if len(gone) == 0 {
		return nil, nil
	}
	writer, err := u.texts.records.stores.OpenVersionWriter(v)
	if err != nil {
		return nil, err
	}
	dropped := make([]text.Record, 0, len(gone))
	for name, one := range gone {
		if err := writer.RemoveVersion(ctx, name); err != nil {
			return nil, err
		}
		dropped = append(dropped, one)
	}
	return dropped, nil
}

func (u *ReadFiles) reportPaths(ctx context.Context, v domain.Vault, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	writer, err := u.texts.records.stores.OpenVersionWriter(v)
	if err != nil {
		return err
	}
	if err := writer.ClearReading(ctx, paths); err != nil {
		return err
	}
	for _, path := range paths {
		u.changes.report(ctx, v, path)
	}
	return nil
}

func (u *ReadFiles) skip(vaultID domain.VaultID, file domain.FileStat, reason error) SkippedFiles {
	u.mu.Lock()
	defer u.mu.Unlock()
	key := skippedFile{vault: vaultID, name: file.Path}
	if reported, isReported := u.skipped[key]; isReported && reported.Equal(file.ModTime) {
		return nil
	}
	u.skipped[key] = file.ModTime
	return SkippedFiles{reason}
}
