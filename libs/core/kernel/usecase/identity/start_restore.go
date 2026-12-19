package identity

import (
	"context"
	"fmt"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/keyentry"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

// StartRestore starts to restore the account of recovery words on this device.
type StartRestore struct {
	completion restoreCompletion
	backup     BackupSource
}

// NewStartRestore returns the use case that starts a restore.
func NewStartRestore(d Deps) *StartRestore {
	return &StartRestore{completion: d.getCompletion(), backup: d.backup}
}

// Execute parses the words (ErrInvalidWords), refuses when an identity exists (ErrIdentityExists), derives the
// recovery key, makes a device key and keeps the secret of the words, the device key and the mark in the key store until a plugin
// completes the restore, replacing an earlier pending restore. No chain and no identity record is written: nothing joins or creates an
// account before the account server has answered, however long that takes, and no timer completes or drops the restore. The mark is the chain
// mark printed on the recovery kit: the restore is refused when the chain of the server does not contain it (ErrInvalidChainMark for a text
// that is no mark). Without a mark the restore needs confirmUnmarked, the explicit confirmation of the person, and is refused with
// ErrInvalidChainMark otherwise. A key store that refuses the write refuses the start (ErrKeyStore).
func (u *StartRestore) Execute(ctx context.Context, words []string, mark string, confirmUnmarked bool) error {
	return u.start(ctx, words, mark, confirmUnmarked, nil)
}

// ExecuteOverUnsaved starts the restore as Execute does, in place of an identity of this device whose backup is not
// made: once the words and the mark are valid it removes that identity first. A backed up identity still refuses the
// restore (ErrIdentityExists).
func (u *StartRestore) ExecuteOverUnsaved(ctx context.Context, words []string, mark string, confirmUnmarked bool) error {
	return u.start(ctx, words, mark, confirmUnmarked, u.backup)
}

func (u *StartRestore) start(ctx context.Context, words []string, mark string, confirmUnmarked bool, replaced BackupSource) error {
	parsed, err := identitylib.ParseRecoveryWords(words)
	if err != nil {
		return fmt.Errorf("%w: %w", identitydomain.ErrInvalidWords, err)
	}
	return u.completion.startOver(ctx, parsed.DeriveRecoverySecret(), restoreMark{text: mark, isUnmarkedConfirmed: confirmUnmarked}, replaced)
}

// restoreMark is the chain mark a restore names, and whether the person confirmed a restore without one.
type restoreMark struct {
	text                string
	isUnmarkedConfirmed bool
}

func (c restoreCompletion) startOver(ctx context.Context, secret identitylib.RecoverySecret, mark restoreMark, replaced BackupSource) error {
	if _, err := checkRestoreMark(mark.text, mark.isUnmarkedConfirmed); err != nil {
		return err
	}
	store, releaseRestores := c.restores.hold(ctx)
	defer releaseRestores()
	release, err := c.gate.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	if replaced != nil {
		return c.startOverUnsaved(ctx, store, secret, mark, replaced)
	}
	if err := c.records.checkAbsent(ctx); err != nil {
		return err
	}
	return c.start(ctx, store, secret, mark.text, mark.isUnmarkedConfirmed)
}

func readMark(text string) (identitylib.Mark, error) {
	if text == "" {
		return identitylib.Mark{}, nil
	}
	mark, err := identitylib.ParseMark(text)
	if err != nil {
		return identitylib.Mark{}, fmt.Errorf("%w: %w", identitydomain.ErrInvalidChainMark, err)
	}
	return mark, nil
}

func checkRestoreMark(markText string, confirmUnmarked bool) (identitylib.Mark, error) {
	mark, err := readMark(markText)
	if err != nil {
		return identitylib.Mark{}, err
	}
	if mark.IsZero() && !confirmUnmarked {
		return identitylib.Mark{}, fmt.Errorf("%w: the restore names no chain mark and the person did not confirm a restore without one", identitydomain.ErrInvalidChainMark)
	}
	return mark, nil
}

func (c restoreCompletion) start(ctx context.Context, store *pendingStore, secret identitylib.RecoverySecret, markText string, confirmUnmarked bool) error {
	mark, err := checkRestoreMark(markText, confirmUnmarked)
	if err != nil {
		return err
	}
	recovery, err := secret.DeriveRecoveryKey()
	if err != nil {
		return err
	}
	device, err := identitylib.NewDeviceKey(c.builder.random)
	if err != nil {
		return err
	}
	pending := identitylib.PendingRestore{Secret: secret, Device: device, Mark: mark}
	if err := c.records.keys.SetKey(ctx, keyentry.PendingRestore, encodePendingRestore(pending)); err != nil {
		return fmt.Errorf("%w: keep the restore: %w", identitydomain.ErrKeyStore, err)
	}
	store.replaceLocked(&pendingRestore{recovery: recovery, device: device, mark: mark})
	return nil
}
