package note

import (
	"context"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// EmptyTrash deletes everything the vault's trash holds.
type EmptyTrash struct {
	writers   TrashEmptiers
	admission vaultport.WriteAdmission
}

func NewEmptyTrash(writers TrashEmptiers, admission vaultport.WriteAdmission) EmptyTrash {
	return EmptyTrash{writers: writers, admission: admission}
}

// Execute deletes the trash content permanently and returns the paths it could
// not delete. The trash is not indexed, so the index is left as it is.
func (u EmptyTrash) Execute(ctx context.Context, v domain.Vault) ([]string, error) {
	if err := vaultdomain.CheckWrite(ctx, v); err != nil {
		return nil, err
	}
	release, err := u.admission.Begin()
	if err != nil {
		return nil, err
	}
	defer release()
	writer, err := u.writers.OpenTrashEmptier(v)
	if err != nil {
		return nil, err
	}
	return writer.ClearTrash(ctx)
}
