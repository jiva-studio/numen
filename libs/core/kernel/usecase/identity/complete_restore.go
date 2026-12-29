package identity

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

// CompleteRestore joins the identity a restore from the recovery words wrote to the chain an identity:link plugin read for the
// same root.
type CompleteRestore struct {
	completion restoreCompletion
	pending    restoreReader
}

// NewCompleteRestore returns the use case that joins a restored identity to the chain of its root.
func NewCompleteRestore(d Deps) *CompleteRestore {
	return &CompleteRestore{completion: d.getCompletion(), pending: d.progress.pending}
}

// Execute joins the restored identity to the chain of chainBytes: the chain must verify, have the root of the words, be no shorter
// than a chain of the root this device held and contain the chain mark of the kit when one was given; the recovery key unwraps
// the account keys of the latest epoch, appends this device on the head of the chain and starts a new epoch of keys for every
// device of the chain, which only the words can do, so what the chain wrapped for the words is not the keys in use. The joined
// record and chain take the place of the ones the restore wrote. A chain that is the chain of this device or extends it, as after a
// sign-in that opened the account before the join, is adopted as it is: this device is in it already. Empty chainBytes means no
// chain exists for the root, and the identity the restore wrote stays as it is, unless the kit named a chain mark or this device
// held a longer chain of the root (ErrChainOutdated). The secret of the words is erased once the join is done. ErrNoPendingRestore, ErrInvalidChain and
// ErrChainOutdated refuse it and leave the identity and the pending join as they were; a restored identity that was removed or
// replaced since ends the join with ErrNoPendingRestore.
func (u *CompleteRestore) Execute(ctx context.Context, pluginID string, chainBytes []byte) error {
	if pluginID == "" {
		return errNoPluginID
	}
	restore := u.pending.read(ctx)
	if restore == nil {
		return identitydomain.ErrNoPendingRestore
	}
	return u.completion.complete(ctx, restore, chainBytes)
}

// restoreCompletion writes the identity of a restore and joins it to the chain of its root.
type restoreCompletion struct {
	records  records
	restores restoreHold
	builder  stateBuilder
	gate     CreateGate
}

func (c restoreCompletion) complete(ctx context.Context, restore *pendingRestore, chainBytes []byte) error {
	store, release := c.restores.hold(ctx)
	defer release()
	if store.current != restore {
		return identitydomain.ErrNoPendingRestore
	}
	write, err := c.gate.acquire(ctx)
	if err != nil {
		return fmt.Errorf("wait for the write of the identity: %w", err)
	}
	defer write()
	if err := c.checkRestoreRecord(ctx, restore); err != nil {
		if errors.Is(err, identitydomain.ErrNoPendingRestore) {
			store.clearLocked()
			return errors.Join(err, store.forgetLocked(ctx))
		}
		return err
	}
	if err := c.join(ctx, restore, chainBytes); err != nil {
		return err
	}
	store.clearLocked()
	return store.forgetLocked(ctx)
}

func (c restoreCompletion) checkRestoreRecord(ctx context.Context, restore *pendingRestore) error {
	record, err := c.records.readRecord(ctx)
	if isNoKey(err) {
		return fmt.Errorf("%w: the restored identity was removed", identitydomain.ErrNoPendingRestore)
	}
	if err != nil {
		return err
	}
	if !record.Device.Public().Sign.Equal(restore.device.Public().Sign) {
		return fmt.Errorf("%w: another identity took the place of the restored one", identitydomain.ErrNoPendingRestore)
	}
	return nil
}

func (c restoreCompletion) join(ctx context.Context, restore *pendingRestore, chainBytes []byte) error {
	fingerprint := restore.recovery.Public().Fingerprint().String()
	if len(chainBytes) == 0 {
		return c.checkWithoutChain(ctx, restore, fingerprint)
	}
	chain, err := c.readChain(ctx, restore, chainBytes, fingerprint)
	if err != nil {
		return err
	}
	restored, err := c.records.readState(ctx)
	if err != nil && !errors.Is(err, identitydomain.ErrNoIdentity) {
		return err
	}
	if err == nil && chain.IsExtensionOf(restored.Chain) {
		_, err = c.records.adoptState(ctx, restored, chain)
		return err
	}
	state, err := c.buildJoinedState(restore, chain)
	if err != nil {
		return err
	}
	return c.records.writeNewState(ctx, state.Record, state.Chain)
}

func (c restoreCompletion) buildJoinedState(restore *pendingRestore, chain identitylib.Chain) (identitylib.State, error) {
	account, err := c.openRecoveryKeys(restore.recovery, chain)
	if err != nil {
		return identitylib.State{}, err
	}
	name := identitydomain.NormalizeDeviceName(c.builder.names.GetInstanceName())
	now := c.builder.clock.Now()
	chain, err = chain.AppendDevice(restore.recovery, restore.device.Public(), name, now)
	if err != nil {
		return identitylib.State{}, err
	}
	chain, _, err = chain.RotateKeys(restore.recovery, account, c.builder.random, now)
	if err != nil {
		return identitylib.State{}, err
	}
	wrapped, ok := chain.GetKeyHistory().GetWrappedFor(restore.device.SignerKey())
	if !ok {
		return identitylib.State{}, fmt.Errorf("%w: the rotation holds no keys for this device", identitylib.ErrUnwrap)
	}
	return identitylib.NewState(identitylib.Record{Device: restore.device, Wrapped: wrapped}, chain)
}

func (c restoreCompletion) checkWithoutChain(ctx context.Context, restore *pendingRestore, fingerprint string) error {
	if err := checkHighWater(ctx, c.records.keys, fingerprint, 0); err != nil {
		return err
	}
	if !restore.mark.IsZero() {
		return fmt.Errorf("%w: no chain exists for the root and the kit names a chain mark", identitydomain.ErrChainOutdated)
	}
	return nil
}

func (c restoreCompletion) readChain(ctx context.Context, restore *pendingRestore, chainBytes []byte, fingerprint string) (identitylib.Chain, error) {
	chain, err := identitylib.ParseChain(chainBytes)
	if err != nil {
		return identitylib.Chain{}, fmt.Errorf("%w: %w", identitydomain.ErrInvalidChain, err)
	}
	if err := chain.VerifyAt(c.builder.clock.Now()); err != nil {
		return identitylib.Chain{}, fmt.Errorf("%w: %w", identitydomain.ErrInvalidChain, err)
	}
	if !bytes.Equal(chain.Root().Sign, restore.recovery.Public().Sign) {
		return identitylib.Chain{}, fmt.Errorf("%w: the chain has another root", identitydomain.ErrInvalidChain)
	}
	if err := checkHighWater(ctx, c.records.keys, fingerprint, chain.Len()); err != nil {
		return identitylib.Chain{}, err
	}
	if !restore.mark.IsZero() && !chain.HasMark(restore.mark) {
		return identitylib.Chain{}, fmt.Errorf("%w: the chain has %d entries and does not contain the mark %v", identitydomain.ErrChainOutdated, chain.Len(), restore.mark)
	}
	return chain, nil
}

func (c restoreCompletion) openRecoveryKeys(recovery identitylib.RecoveryKey, chain identitylib.Chain) (identitylib.AccountKeys, error) {
	account, err := recovery.UnwrapAccountKeys(chain.GetKeyHistory().WrappedForRecovery())
	if err != nil {
		return identitylib.AccountKeys{}, fmt.Errorf("%w: %w", identitydomain.ErrInvalidChain, err)
	}
	history, err := chain.GetKeyHistory().Open(account)
	if err != nil {
		return identitylib.AccountKeys{}, fmt.Errorf("%w: %w", identitydomain.ErrInvalidChain, err)
	}
	return history, nil
}
