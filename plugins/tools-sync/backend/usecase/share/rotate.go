package share

import (
	"bytes"
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
)

var errNotDue = errors.New("the share needs no rotation")

// RotateDueKey rotates the key of a share that a revoked device may hold: a reader revoked a device, or the owner revoked one since the
// key was sealed.
type RotateDueKey struct{ base }

// NewRotateDueKey returns the use case over the dependencies.
func NewRotateDueKey(deps Deps) *RotateDueKey { return &RotateDueKey{base: base{deps: deps}} }

// Execute appends a ROTATE entry to the open share of the folder of root when the share still needs one once its log is read again, and
// reports whether it did. The new key is sealed to the current box key of each reader. A share that another owner device rotated first,
// or whose reader was removed since, needs none. Nor does it rotate while the chain of a reader cannot be read or checked:
// the new key would go to a box the revoked device may hold, and the health warning of the boxes says so.
func (u *RotateDueKey) Execute(ctx context.Context, id domain.VaultID, root domainshare.Root) (bool, error) {
	at := ref{vault: id, folder: root.Folder, missing: domainshare.ErrNotShared}
	_, err := u.change(ctx, at, func(current domainshare.Root) (draft, error) {
		if !current.IsRotationDue() {
			return draft{}, errNotDue
		}
		d, err := u.newRotation(ctx, current, nil)
		if err == nil && !d.hasCurrentBoxes {
			return draft{}, errNotDue
		}
		return d, err
	})
	if errors.Is(err, errNotDue) {
		return false, nil
	}
	return err == nil, err
}

func (u *ReadShares) readSummary(ctx context.Context, old domainshare.Summary) (domainshare.Summary, error) {
	summaries, err := u.deps.Shares.ListOwnedShares(ctx)
	if err != nil {
		return domainshare.Summary{}, err
	}
	for _, summary := range summaries {
		if bytes.Equal(summary.ShareRootID, old.ShareRootID) {
			return summary, nil
		}
	}
	return old, nil
}
