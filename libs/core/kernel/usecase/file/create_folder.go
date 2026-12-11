package file

import (
	"context"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// CreateFolder makes an empty folder with the folders above it.
// Only the failure to make the folder wraps its cause.
type CreateFolder struct {
	writers   vaultport.FolderWriters
	admission vaultport.WriteAdmission
}

func NewCreateFolder(writers vaultport.FolderWriters, admission vaultport.WriteAdmission) *CreateFolder {
	return &CreateFolder{writers: writers, admission: admission}
}

func (u *CreateFolder) Execute(ctx context.Context, v domain.Vault, path string) error {
	if err := vaultdomain.CheckWrite(ctx, v); err != nil {
		return err
	}
	release, err := u.admission.Begin()
	if err != nil {
		return err
	}
	defer release()
	writer, err := u.writers.OpenFolderWriter(v)
	if err != nil {
		return newVaultFailure(err)
	}
	return writer.MakeFolder(ctx, path)
}
