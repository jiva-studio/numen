package identity

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

var errProof = errors.New("give the recovery words or sheets, not both and not none")

// KitSaver writes a recovery kit as a document to the file the person chooses.
type KitSaver interface {
	// SaveKit asks the person where to save the kit and writes it there. It returns false when the
	// person chose no file.
	SaveKit(ctx context.Context, kit identitydomain.Kit) (bool, error)
}

// SaveRecoveryKit makes a new kit of three sheets for the account of this device and saves it.
type SaveRecoveryKit struct {
	records records
	random  io.Reader
	clock   Clock
	saver   KitSaver
	check   UserCheck
}

// NewSaveRecoveryKit returns the use case that makes a recovery kit and saves it through saver.
func NewSaveRecoveryKit(d Deps, saver KitSaver) *SaveRecoveryKit {
	return &SaveRecoveryKit{records: d.records, random: d.random, clock: d.getClock(), saver: saver, check: d.userCheck}
}

// Execute proves the account first with at most one of words and sheets, then makes the kit and hands it to the
// saver. The proof must belong to the account of this device (ErrOtherAccount). Without words and sheets the proof is
// the words this device keeps until the backup (ErrNoKeptWords when it keeps none), and the check of the system is
// asked first. The key store is not written: saving a kit does not make the backup, the check of the words does. It
// returns false when the person chose no file.
func (u *SaveRecoveryKit) Execute(ctx context.Context, words []string, sheets [][]string) (bool, error) {
	secret, err := u.readSecret(ctx, words, sheets)
	if err != nil {
		return false, err
	}
	account, err := u.records.proveAccount(ctx, secret)
	if err != nil {
		return false, err
	}
	state, err := u.records.readState(ctx)
	if err != nil {
		return false, err
	}
	made, err := identitylib.NewKit(u.random, secret)
	if err != nil {
		return false, err
	}
	return u.saver.SaveKit(ctx, writeKit(made, account, state.Chain.GetMark().String(), u.clock.Now()))
}

func (u *SaveRecoveryKit) readSecret(ctx context.Context, words []string, sheets [][]string) (identitylib.RecoverySecret, error) {
	if len(words) > 0 || len(sheets) > 0 {
		return proveSecret(words, sheets)
	}
	kept, err := readKeptWords(ctx, u.records)
	if err != nil {
		return identitylib.RecoverySecret{}, err
	}
	if err := u.check.CheckUser(ctx, saveKitReason); err != nil {
		return identitylib.RecoverySecret{}, err
	}
	return kept.DeriveRecoverySecret(), nil
}

const saveKitReason = "Save the recovery kit of your identity"

func proveSecret(words []string, sheets [][]string) (identitylib.RecoverySecret, error) {
	if (len(words) > 0) == (len(sheets) > 0) {
		return identitylib.RecoverySecret{}, errProof
	}
	if len(sheets) > 0 {
		return restoreSecret(sheets)
	}
	recovery, err := identitylib.ParseRecoveryWords(words)
	if err != nil {
		return identitylib.RecoverySecret{}, fmt.Errorf("%w: %w", identitydomain.ErrInvalidWords, err)
	}
	return recovery.DeriveRecoverySecret(), nil
}

func writeKit(made identitylib.Kit, account, mark string, now time.Time) identitydomain.Kit {
	sheets := make([]identitydomain.Sheet, len(made.Sheets))
	for i, sheet := range made.Sheets {
		sheets[i] = identitydomain.Sheet{Number: sheet.Number(), Words: sheet.Words()}
	}
	return identitydomain.Kit{ID: made.ID, AccountFingerprint: account, ChainMark: mark, CreatedAt: now, Sheets: sheets}
}
