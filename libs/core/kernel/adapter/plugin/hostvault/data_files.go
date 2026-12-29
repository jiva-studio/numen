package hostvault

import (
	"context"
	"fmt"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/datafiles"
)

// The file calls of a vault provider on a path of the service folder reach the declared files of the vault; the
// vault itself stays closed there for every caller.

func (f Files) isData(ctx context.Context, path string) bool {
	return f.Data != nil && vaultdomain.IsVaultProvider(ctx) && f.Data.IsInServiceFolder(path)
}

func (w Writer) isData(ctx context.Context, path string) bool {
	return w.Data != nil && vaultdomain.IsVaultProvider(ctx) && w.Data.IsInServiceFolder(path)
}

// ListVaultData returns every declared entry of files of the vault, with the files of each. A caller that is not
// a vault provider gets vault.ErrOutside.
func (f Files) ListVaultData(ctx context.Context) ([]datafiles.Listed, error) {
	v, err := f.session.open()
	if err != nil {
		return nil, err
	}
	if f.List == nil || !vaultdomain.IsVaultProvider(ctx) {
		return nil, fmt.Errorf("list the data of the vault: %w", vaultdomain.ErrOutside)
	}
	return f.List.Execute(ctx, v)
}
