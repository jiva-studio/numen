package testsupport

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// Window shows the vault, or returns Err when it is set.
type Window struct {
	Vault domain.Vault
	Err   error
}

func (w *Window) GetVault(ctx context.Context) (domain.Vault, error) {
	if err := ctx.Err(); err != nil {
		return domain.Vault{}, err
	}
	return w.Vault, w.Err
}
