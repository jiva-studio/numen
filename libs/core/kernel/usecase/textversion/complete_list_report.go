package textversion

import (
	"context"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// DeletableTexts reports whether a vault has a text that can be deleted.
type DeletableTexts interface {
	HasDeletable(ctx context.Context, v domain.Vault) (bool, error)
}

// CompleteListReport asks for a pass over a vault once its list of files lets a lost text be deleted.
type CompleteListReport struct {
	lost DeletableTexts
	wake VaultReport
}

// NewCompleteListReport returns the report over the lost texts and the wake of the pass that runs it.
func NewCompleteListReport(lost DeletableTexts, wake VaultReport) CompleteListReport {
	return CompleteListReport{lost: lost, wake: wake}
}

// Report wakes the pass when a text of the vault can be deleted. A vault that cannot be checked is woken too: its pass
// shows why.
func (u CompleteListReport) Report(ctx context.Context, v domain.Vault) {
	hasDeletable, err := u.lost.HasDeletable(ctx, v)
	if err == nil && !hasDeletable {
		return
	}
	u.wake(v.ID)
}
