package share

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
)

// RotateKey appends a ROTATE entry to the share of the folder: the next epoch, with no reader removed, whether or not a
// reader revoked a device.
func RotateKey(ctx context.Context, deps Deps, id domain.VaultID, folder string) error {
	at := domainshare.FolderRef{Vault: id, Folder: folder, Missing: domainshare.ErrNotShared}
	_, err := deps.Writer.Change(ctx, at, func(root domainshare.Root) (domainshare.LogDraft, error) {
		return deps.Rotation.Prepare(ctx, root, nil)
	})
	return err
}
