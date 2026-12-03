package share

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
)

// RotateKey appends a ROTATE entry to the share of the folder: the next epoch, with no reader removed. No use case
// of the product appends one yet.
func RotateKey(ctx context.Context, deps Deps, id domain.VaultID, folder string) error {
	b := base{deps: deps}
	_, err := b.change(ctx, ref{vault: id, folder: folder, missing: domainshare.ErrNotShared}, func(root domainshare.Root) (draft, error) {
		return b.newRotation(ctx, root, nil)
	})
	return err
}
