package hostvault

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/datafiles"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// The file calls of a vault provider on a path of the service folder reach the declared files of the vault; the
// vault itself stays closed there for every caller.

// DataFiles are the use cases over the declared files of a vault.
type DataFiles struct {
	Read  *datafiles.Read
	Write *datafiles.Write
	List  *datafiles.List
}

// ListVaultData returns every declared entry of files of the vault, with the files of each. A caller that is not
// a vault provider gets vault.ErrOutside.
func (f Files) ListVaultData(ctx context.Context) ([]datafiles.EntryFiles, error) {
	v, err := f.session.open()
	if err != nil {
		return nil, err
	}
	if f.Data.List == nil || !vaultdomain.IsVaultProvider(ctx) {
		return nil, fmt.Errorf("list the data of the vault: %w", vaultdomain.ErrOutside)
	}
	return f.Data.List.Execute(ctx, v)
}

type stagedFiles interface {
	readStagedFile(ctx context.Context, v domain.Vault, pluginID, name string) (io.ReadSeekCloser, error)
	dropStagedFile(ctx context.Context, v domain.Vault, pluginID, name string) error
}

// dataWriter takes the writes of the declared files and hands every other one to the writer of the vault.
type dataWriter struct {
	vault.FileWriter
	vault.FileOperations

	data    *datafiles.Write
	staged  stagedFiles
	session sessionAccess
}

func (w dataWriter) isData(ctx context.Context, path string) bool {
	return vaultdomain.IsVaultProvider(ctx) && w.data.IsInServiceFolder(path)
}

func (w dataWriter) WriteFile(ctx context.Context, path string, content []byte, baseline domain.FileStat) (domain.FileStat, error) {
	if !w.isData(ctx, path) {
		return w.FileWriter.WriteFile(ctx, path, content, baseline)
	}
	v, err := w.session.open()
	if err != nil {
		return domain.FileStat{}, err
	}
	return w.data.Execute(ctx, v, path, content, baseline)
}

func (w dataWriter) CreateFile(ctx context.Context, path string, content []byte) error {
	if !w.isData(ctx, path) {
		return w.FileWriter.CreateFile(ctx, path, content)
	}
	v, err := w.session.open()
	if err != nil {
		return err
	}
	return w.data.ExecuteCreate(ctx, v, path, content)
}

func (w dataWriter) RemoveFile(ctx context.Context, path string, baseline *domain.FileStat) (int, error) {
	if !w.isData(ctx, path) {
		return w.FileOperations.RemoveFile(ctx, path, baseline)
	}
	v, err := w.session.open()
	if err != nil {
		return 0, err
	}
	return w.data.ExecuteRemove(ctx, v, path, baseline)
}

func (w dataWriter) PlaceFile(
	ctx context.Context, pluginID, name, path, expectedHash string, baseline *domain.FileStat,
) (_ domain.FileStat, err error) {
	if !w.isData(ctx, path) {
		return w.FileOperations.PlaceFile(ctx, pluginID, name, path, expectedHash, baseline)
	}
	v, err := w.session.open()
	if err != nil {
		return domain.FileStat{}, err
	}
	staged, err := w.staged.readStagedFile(ctx, v, pluginID, name)
	if err != nil {
		return domain.FileStat{}, err
	}
	defer func() { err = errors.Join(err, staged.Close()) }()
	placed, err := w.data.ExecutePlace(ctx, v, path, staged, expectedHash, baseline)
	if err != nil {
		return domain.FileStat{}, err
	}
	return placed, w.staged.dropStagedFile(ctx, v, pluginID, name)
}

// dataReader takes the reads of the declared files and hands every other one to the files of the vault.
type dataReader struct {
	vault.FileReader
	vault.FileRanges

	data    *datafiles.Read
	session sessionAccess
}

func (r dataReader) isData(ctx context.Context, path string) bool {
	return vaultdomain.IsVaultProvider(ctx) && r.data.IsInServiceFolder(path)
}

func (r dataReader) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	if !r.isData(ctx, path) {
		return r.FileReader.StatFile(ctx, path)
	}
	v, err := r.session.open()
	if err != nil {
		return domain.FileStat{}, err
	}
	return r.data.Execute(ctx, v, path)
}

func (r dataReader) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	if !r.isData(ctx, path) {
		return r.FileReader.Read(ctx, path)
	}
	v, err := r.session.open()
	if err != nil {
		return nil, domain.FileStat{}, err
	}
	return r.data.ExecuteContent(ctx, v, path)
}

func (r dataReader) ReadRange(ctx context.Context, path string, start, length int) (plugin.FileRange, error) {
	if !r.isData(ctx, path) {
		return r.FileReader.ReadRange(ctx, path, start, length)
	}
	v, err := r.session.open()
	if err != nil {
		return plugin.FileRange{}, err
	}
	return r.data.ExecuteFileRange(ctx, v, path, start, length)
}

func (r dataReader) ReadFileRange(ctx context.Context, path string, start, length int64) ([]byte, domain.FileStat, error) {
	if !r.isData(ctx, path) {
		return r.FileRanges.ReadFileRange(ctx, path, start, length)
	}
	v, err := r.session.open()
	if err != nil {
		return nil, domain.FileStat{}, err
	}
	return r.data.ExecuteBytes(ctx, v, path, start, length)
}
