package identity

import (
	"context"
)

// StartRestoreFromKit starts to restore the account of two sheets of a kit on this device.
type StartRestoreFromKit struct {
	completion restoreCompletion
	backup     BackupSource
}

// NewStartRestoreFromKit returns the use case that starts a restore from sheets.
func NewStartRestoreFromKit(d Deps) *StartRestoreFromKit {
	return &StartRestoreFromKit{completion: d.getCompletion(), backup: d.backup}
}

// Execute restores the recovery secret from the sheets (ErrNotEnoughSheets, ErrInvalidSheets), refuses when an
// identity exists (ErrIdentityExists) and then keeps a pending restore exactly as StartRestore does for the words. The mark is the chain mark printed on the kit; without one confirmUnmarked is needed.
func (u *StartRestoreFromKit) Execute(ctx context.Context, sheets [][]string, mark string, confirmUnmarked bool) error {
	return u.start(ctx, sheets, restoreMark{text: mark, isUnmarkedConfirmed: confirmUnmarked}, nil)
}

// ExecuteOverUnsaved starts the restore from sheets in place of an identity of this device whose backup is not made,
// as StartRestore.ExecuteOverUnsaved does for the words.
func (u *StartRestoreFromKit) ExecuteOverUnsaved(ctx context.Context, sheets [][]string, mark string, confirmUnmarked bool) error {
	return u.start(ctx, sheets, restoreMark{text: mark, isUnmarkedConfirmed: confirmUnmarked}, u.backup)
}

func (u *StartRestoreFromKit) start(ctx context.Context, sheets [][]string, mark restoreMark, replaced BackupSource) error {
	secret, err := restoreSecret(sheets)
	if err != nil {
		return err
	}
	return u.completion.startOver(ctx, secret, mark, replaced)
}
