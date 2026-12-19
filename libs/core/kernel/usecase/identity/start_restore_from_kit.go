package identity

import (
	"context"
)

// StartRestoreFromKit starts to restore the account of two sheets of a kit on this device.
type StartRestoreFromKit struct {
	completion restoreCompletion
	replace    unsavedReplace
}

// NewStartRestoreFromKit returns the use case that starts a restore from sheets.
func NewStartRestoreFromKit(d Deps) *StartRestoreFromKit {
	return &StartRestoreFromKit{completion: d.getCompletion()}
}

// NewStartRestoreFromKitOverUnsaved returns the use case that starts a restore from sheets in place of an identity of
// this device whose backup is not made, as NewStartRestoreOverUnsaved does for the words.
func NewStartRestoreFromKitOverUnsaved(d Deps) *StartRestoreFromKit {
	return &StartRestoreFromKit{completion: d.getCompletion(), replace: d.getUnsavedReplace()}
}

// Execute restores the recovery secret from the sheets (ErrNotEnoughSheets, ErrInvalidSheets), refuses when an
// identity exists (ErrIdentityExists) and then keeps a pending restore exactly as StartRestore does for the words. The mark is the chain mark printed on the kit; without one confirmUnmarked is needed.
func (u *StartRestoreFromKit) Execute(ctx context.Context, sheets [][]string, mark string, confirmUnmarked bool) error {
	secret, err := restoreSecret(sheets)
	if err != nil {
		return err
	}
	if _, err := checkRestoreMark(mark, confirmUnmarked); err != nil {
		return err
	}
	if err := u.replace.deleteUnsaved(ctx); err != nil {
		return err
	}
	if err := u.completion.records.checkAbsent(ctx); err != nil {
		return err
	}
	return u.completion.start(ctx, secret, mark, confirmUnmarked)
}
