package textversion

import (
	"context"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// LostTextPass reports whether the pass over the texts of a vault would mark or delete a lost text.
type LostTextPass interface {
	IsPassNeeded(ctx context.Context, v domain.Vault) (bool, error)
}

// CompleteListReport asks for a pass over a vault with a lost text once the files of the vault are known.
type CompleteListReport struct {
	pass LostTextPass
	wake VaultReport
}

// NewCompleteListReport returns the report over the pass and its wake.
func NewCompleteListReport(pass LostTextPass, wake VaultReport) CompleteListReport {
	return CompleteListReport{pass: pass, wake: wake}
}

// Report wakes the pass when it is needed. A vault that cannot be checked is woken too: its pass
// shows why.
func (u CompleteListReport) Report(ctx context.Context, v domain.Vault) {
	isNeeded, err := u.pass.IsPassNeeded(ctx, v)
	if err == nil && !isNeeded {
		return
	}
	u.wake(v.ID)
}
