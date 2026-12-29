package hostvault

import (
	"context"
	"errors"
	"io"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
)

// MoveFile moves a file or a folder and updates the index. A checked move between
// two spellings of the same file preserves its bytes. It returns the count of files under to.
func (w Writer) MoveFile(ctx context.Context, from, to string, baseline *domain.FileStat) (int, error) {
	v, err := w.session.open()
	if err != nil {
		return 0, err
	}
	count, err := w.Move.Execute(ctx, v, from, to, baseline)
	w.session.ReportWrites(v.ID, err)
	return count, err
}

// RemoveFile moves a file to the trash. It returns edit.ErrNotANote for a folder.
func (w Writer) RemoveFile(ctx context.Context, path string, baseline *domain.FileStat) (int, error) {
	v, err := w.session.open()
	if err != nil {
		return 0, err
	}
	count, err := w.Remove.Execute(ctx, v, path, baseline)
	w.session.ReportWrites(v.ID, err)
	return count, err
}

// PlaceFile puts the staged file of the plugin in the vault at path and drops it from the store folder.
func (w Writer) PlaceFile(
	ctx context.Context, pluginID, name, path, expectedHash string, baseline *domain.FileStat,
) (domain.FileStat, error) {
	v, err := w.session.open()
	if err != nil {
		return domain.FileStat{}, err
	}
	in := file.PlaceInput{Path: path, ExpectedHash: expectedHash, Baseline: baseline}
	stat, err := w.place(ctx, v, pluginID, name, in)
	w.session.ReportWrites(v.ID, err)
	if err != nil {
		return domain.FileStat{}, err
	}
	if err := w.dropStagedFile(ctx, v, pluginID, name); err != nil {
		return domain.FileStat{}, err
	}
	return stat, nil
}

func (w Writer) dropStagedFile(ctx context.Context, v domain.Vault, pluginID, name string) error {
	writer, err := w.StoreWriters(v, pluginID)
	if err != nil {
		return err
	}
	return writer.Delete(ctx, name)
}

func (w Writer) readStagedFile(ctx context.Context, v domain.Vault, pluginID, name string) (io.ReadSeekCloser, error) {
	reader, err := w.StoreReaders(v, pluginID)
	if err != nil {
		return nil, err
	}
	staged, _, err := reader.Open(ctx, name)
	return staged, err
}

func (w Writer) place(
	ctx context.Context, v domain.Vault, pluginID, name string, in file.PlaceInput,
) (_ domain.FileStat, err error) {
	staged, err := w.readStagedFile(ctx, v, pluginID, name)
	if err != nil {
		return domain.FileStat{}, err
	}
	defer func() { err = errors.Join(err, staged.Close()) }()
	in.Staged = staged
	return w.Place.Execute(ctx, v, in)
}
