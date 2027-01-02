package vault

import (
	"context"
	"errors"
	"path"
	"strconv"
	"strings"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// Import copies files from this machine into a folder of the vault.
//
// A file dropped onto the tree is imported through this use case. The bytes are
// copied, and the source file is left in place.
type Import struct {
	writers vaultport.FolderWriters
	files   ImportedFiles
}

// NewImport creates an Import from the writers of the target vault and the port
// that reads imported files.
func NewImport(writers vaultport.FolderWriters, files ImportedFiles) Import {
	return Import{writers: writers, files: files}
}

// Execute copies each handle into the folder under its own name. A folder is
// copied with everything under it. Failures are collected per handle in the
// result; a name the folder already contains is one such error.
func (u Import) Execute(
	ctx context.Context,
	v domain.Vault,
	into string,
	handles []string,
) (vaultdomain.ImportResult, error) {
	return u.execute(ctx, v, into, handles, false)
}

func (u Import) execute(
	ctx context.Context,
	v domain.Vault,
	into string,
	handles []string,
	useUniqueNames bool,
) (vaultdomain.ImportResult, error) {
	if err := vaultdomain.CheckWrite(ctx, v); err != nil {
		return vaultdomain.ImportResult{}, err
	}
	if len(handles) == 0 {
		return vaultdomain.ImportResult{}, nil
	}
	writer, err := u.writers.OpenFolderWriter(v)
	if err != nil {
		return vaultdomain.ImportResult{}, err
	}

	var result vaultdomain.ImportResult

	for _, handle := range handles {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		name := u.files.GetName(handle)
		dst := path.Join(into, name)
		err := u.importEntry(ctx, writer, v, handle, dst, &result)
		if useUniqueNames && errors.Is(err, vaultdomain.ErrAlreadyExists) {
			err = u.importWithUniqueName(ctx, writer, v, handle, dst, &result)
		}
		if err != nil {
			result.Errors = append(result.Errors, vaultdomain.ImportFailure{Name: name, Why: err})
		}
	}
	return result, nil
}

func (u Import) importWithUniqueName(
	ctx context.Context, writer vaultport.FolderWriter, v domain.Vault,
	handle, dst string, result *vaultdomain.ImportResult,
) error {
	ext := path.Ext(dst)
	stem := strings.TrimSuffix(dst, ext)
	for n := 2; ; n++ {
		name := stem + "-" + strconv.Itoa(n) + ext
		err := u.importEntry(ctx, writer, v, handle, name, result)
		if !errors.Is(err, vaultdomain.ErrAlreadyExists) {
			return err
		}
	}
}

func (u Import) importEntry(
	ctx context.Context,
	writer vaultport.FolderWriter,
	v domain.Vault,
	from, to string,
	result *vaultdomain.ImportResult,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := u.files.GetImportedFile(ctx, from)
	if err != nil {
		return err
	}

	switch {
	case info.IsFolder:
		return u.importFolder(ctx, writer, v, from, to, result)
	case info.IsFile:
		return u.importFile(ctx, writer, from, to, result)
	default:
		return vaultdomain.ErrNotAFile
	}
}

func (u Import) importFolder(
	ctx context.Context,
	writer vaultport.FolderWriter,
	v domain.Vault,
	from, to string,
	result *vaultdomain.ImportResult,
) error {
	if u.files.HasHandle(from, v.Path, path.Dir(to)) {
		return vaultdomain.ErrIntoItself
	}
	if err := writer.MakeFolder(ctx, to); err != nil {
		return err
	}
	result.Imported = append(result.Imported, to)
	entries, err := u.files.List(ctx, from)
	if err != nil {
		return err
	}
	for _, one := range entries {
		if err := u.importEntry(ctx, writer, v, one.Handle, path.Join(to, one.Name), result); err != nil {
			result.Errors = append(result.Errors, vaultdomain.ImportFailure{Name: one.Name, Why: err})
		}
	}
	return nil
}

func (u Import) importFile(
	ctx context.Context, writer vaultport.FolderWriter, from, to string, result *vaultdomain.ImportResult,
) (err error) {
	file, err := u.files.Open(ctx, from)
	if err != nil {
		return err
	}
	defer closeAndJoin(&err, file)
	if err := writer.Import(ctx, to, file); err != nil {
		return err
	}
	result.Imported = append(result.Imported, to)
	return nil
}
