package share

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
)

var errNotDue = errors.New("the share needs no rotation")

// RotateDueKey rotates the key of a share one of whose readers revoked a device.
type RotateDueKey struct{ base }

// NewRotateDueKey returns the use case over the dependencies.
func NewRotateDueKey(deps Deps) *RotateDueKey { return &RotateDueKey{base: base{deps: deps}} }

// Execute appends a ROTATE entry to the open share of the folder of root when the share still needs one once its log is read again, and
// reports whether it did. The new key is sealed to the current box key of each reader. A share that another owner device rotated first,
// or whose reader was removed since, needs none.
func (u *RotateDueKey) Execute(ctx context.Context, id domain.VaultID, root domainshare.Root) (bool, error) {
	at := ref{vault: id, folder: root.Folder, missing: domainshare.ErrNotShared}
	_, err := u.change(ctx, at, func(current domainshare.Root) (draft, error) {
		if !current.IsRotationDue() {
			return draft{}, errNotDue
		}
		return u.newRotation(ctx, current, nil)
	})
	if errors.Is(err, errNotDue) {
		return false, nil
	}
	return err == nil, err
}
