package share

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// CloseShares closes every open share of a vault.
type CloseShares struct {
	read Reader
	stop *StopShare
}

// NewCloseShares returns the use case over the dependencies.
func NewCloseShares(deps Deps) *CloseShares {
	return &CloseShares{read: deps.Reader, stop: NewStopShare(deps)}
}

// Execute appends the entry that closes each share of the vault that is open. A vault with no share, or one that is not
// connected, has nothing to close.
func (u *CloseShares) Execute(ctx context.Context, id domain.VaultID) error {
	roots, err := u.read.Execute(ctx, id)
	if err != nil {
		return err
	}
	for _, root := range roots {
		if root.IsClosed {
			continue
		}
		if err := u.stop.Execute(ctx, id, root.Folder); err != nil {
			return err
		}
	}
	return nil
}
