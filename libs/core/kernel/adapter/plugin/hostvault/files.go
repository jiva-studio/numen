package hostvault

import (
	"context"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/datafiles"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
)

// Files reads the files of the vault.
type Files struct {
	Stat        *file.HashFile
	ReadFile    *file.ReadFile
	RangeReader file.Read
	Bytes       *file.ReadBytes
	Data        *datafiles.Read
	List        *datafiles.List

	session sessionAccess
}

// fileMover moves a file or a folder after the baseline of the caller is checked, which the use case note.MoveChecked does.
type fileMover interface {
	Execute(ctx context.Context, v domain.Vault, from, to string, baseline *domain.FileStat) (int, error)
}

// fileRemover removes a file or a folder after the baseline of the caller is checked, which the use case
// note.RemoveChecked does.
type fileRemover interface {
	Execute(ctx context.Context, v domain.Vault, path string, baseline *domain.FileStat) (int, error)
}

// filePlacer puts a staged file in the vault, which the use case file.PlaceStaged does.
type filePlacer interface {
	Execute(ctx context.Context, v domain.Vault, in file.PlaceInput) (domain.FileStat, error)
}

// Writer writes the files of the vault and indexes them. Locks, where set, holds the writers of the vault
// apart while a call writes.
type Writer struct {
	Write   file.WriteFile
	Create  file.CreateFile
	Related note.CreateInRelation
	Index   file.ScanFiles
	Locks   vault.Locks
	Absent  *Absent

	Move         fileMover
	Remove       fileRemover
	Place        filePlacer
	StoreReaders func(v domain.Vault, pluginID string) (vault.StoreReader, error)
	StoreWriters func(v domain.Vault, pluginID string) (vault.StoreWriter, error)
	Data         *datafiles.Write

	session sessionAccess
}

func (f Files) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	v, err := f.session.open()
	if err != nil {
		return domain.FileStat{}, err
	}
	if f.isData(ctx, path) {
		return f.Data.Execute(ctx, v, path)
	}
	return f.Stat.Execute(ctx, v, path)
}

func (f Files) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	v, err := f.session.open()
	if err != nil {
		return nil, domain.FileStat{}, err
	}
	if f.isData(ctx, path) {
		return f.Data.ExecuteContent(ctx, v, path)
	}
	res, err := f.ReadFile.Execute(ctx, v, path)
	if err != nil {
		return nil, domain.FileStat{}, err
	}
	return res.Content, res.Stat, nil
}

// ReadRange reads the range through the read of usecase/file, with the file stat taken before the
// bytes are read.
func (f Files) ReadRange(ctx context.Context, path string, start, length int) (plugin.FileRange, error) {
	v, err := f.session.open()
	if err != nil {
		return plugin.FileRange{}, err
	}
	if f.isData(ctx, path) {
		return f.Data.ExecuteFileRange(ctx, v, path, start, length)
	}
	return f.RangeReader.ExecuteFileRange(ctx, v, path, start, length)
}

// WriteFile replaces the file if it still matches the baseline, and indexes it.
func (w Writer) WriteFile(
	ctx context.Context, path string, content []byte, baseline domain.FileStat,
) (domain.FileStat, error) {
	v, err := w.session.open()
	if err != nil {
		return domain.FileStat{}, err
	}
	if w.isData(ctx, path) {
		return w.Data.Execute(ctx, v, path, content, baseline)
	}
	written, err := w.Write.Execute(ctx, v, path, content, baseline)
	w.session.ReportWrites(v.ID, err)
	return written.FileStat, err
}

func (w Writer) CreateFile(ctx context.Context, path string, content []byte) error {
	v, err := w.session.open()
	if err != nil {
		return err
	}
	if w.isData(ctx, path) {
		return w.Data.ExecuteCreate(ctx, v, path, content)
	}
	err = w.Create.Execute(ctx, v, path, content)
	w.session.ReportWrites(v.ID, err)
	return err
}

// CreateRelatedNote creates a note with a connection to an existing note.
func (w Writer) CreateRelatedNote(ctx context.Context, input domain.NewRelatedNote) (string, error) {
	v, err := w.session.open()
	if err != nil {
		return "", err
	}
	created, err := w.Related.Execute(ctx, v, input)
	w.session.ReportWrites(v.ID, err)
	if created.Path != "" {
		return created.Path, nil
	}
	return "", err
}

// ScanFiles updates the index for the files named, which the plugin wrote outside the vault calls.
func (w Writer) ScanFiles(ctx context.Context, paths []string) error {
	v, err := w.session.open()
	if err != nil {
		return err
	}
	err = w.Index.Execute(ctx, v, paths)
	w.session.ReportWrites(v.ID, err)
	return err
}

// ReadFileRange reads bytes of any file as they are, with the file stat taken before them.
func (f Files) ReadFileRange(ctx context.Context, path string, start, length int64) ([]byte, domain.FileStat, error) {
	v, err := f.session.open()
	if err != nil {
		return nil, domain.FileStat{}, err
	}
	if f.isData(ctx, path) {
		return f.Data.ExecuteBytes(ctx, v, path, start, length)
	}
	return f.Bytes.Execute(ctx, v, path, start, length)
}
