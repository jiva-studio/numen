package textversion

import (
	"context"
	"fmt"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// TextData is the texts of the files of a vault as data the person deletes.
type TextData struct {
	texts   *Texts
	changes versionReporter
}

// NewTextData returns the deletion over the texts. changes receives every file that lost its versions, and the vault.
func NewTextData(texts *Texts, changes *Changes) *TextData {
	return &TextData{texts: texts, changes: changes}
}

// RemoveData deletes every text of the vault with its record. The files are reported to the plugins as changed, so a
// plugin of this device that extracts texts by itself makes them again.
func (u *TextData) RemoveData(ctx context.Context, v domain.Vault) error {
	if err := u.removeTexts(ctx, v); err != nil {
		return fmt.Errorf("delete the texts of %s: %w", v.ID, err)
	}
	u.changes.ReportTextFiles(v.ID)
	return nil
}

func (u *TextData) removeTexts(ctx context.Context, v domain.Vault) error {
	reader, err := u.texts.records.stores.OpenVersionReader(v)
	if err != nil {
		return err
	}
	records, err := reader.ListVersionsUnder(ctx, "")
	if err != nil {
		return err
	}
	paths, err := listRecordPaths(ctx, reader, records)
	if err != nil {
		return err
	}
	if err := u.texts.records.deleteRecords(ctx, v, records); err != nil {
		return err
	}
	if err := u.removeFilesWithoutRecord(ctx, v); err != nil {
		return err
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
	return writer.RecordFilesChanged(ctx, paths)
}

func (u *TextData) removeFilesWithoutRecord(ctx context.Context, v domain.Vault) error {
	files, err := u.texts.records.files.Open(v)
	if err != nil {
		return err
	}
	found, err := files.ListTextFiles(ctx)
	if err != nil {
		return err
	}
	for _, one := range found {
		if err := files.DeleteTextFile(ctx, one.Path); err != nil {
			return err
		}
	}
	return nil
}
