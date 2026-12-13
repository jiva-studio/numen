// Package accountdata deletes the data of the account on the sync server and exports what the server holds of it. The
// notes in the vaults of this device stay in every case.
package accountdata

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Deps are what the use cases need. Deletion is kept by the sign-in. Choice is optional: the deletion clears the choice of
// Numen Sync in it. Vaults and Links are optional together: the deletion forgets the links of the vaults of this device to
// the server, since a linked vault counts as the choice of Numen Sync. Marks is optional: without it a deletion without an
// answer is not finished after a restart.
type Deps struct {
	Identity   ports.Identity
	Challenges ports.DeleteChallenges
	Account    ports.AccountData
	Deletion   ports.Deletion
	Choice     ports.SyncChoice
	Vaults     ports.Host
	Links      Links
	Marks      Marks
}

// Marks keep, across restarts, the deletions of the cloud data that were sent and not answered yet.
type Marks interface {
	MarkDeletion(ctx context.Context, account string) error
	IsDeletionPending(ctx context.Context, account string) (bool, error)
	ClearDeletion(ctx context.Context, account string) error
}

// Links are the links of the vaults of this device. ForgetVault and ReadLink need the lock of the vault.
type Links interface {
	LockVault(ctx context.Context, id domain.VaultID) (func(), error)
	ReadLink(ctx context.Context, id domain.VaultID) (vaultlink.Link, error)
	ForgetVault(ctx context.Context, id domain.VaultID) error
}

// State is whether this device deleted the cloud data of the account.
type State struct {
	Account   string
	IsDeleted bool
}

// ReadState reads what the sign-in knows of the deletion of the account. A device with no identity gets
// session.ErrNoIdentity.
type ReadState struct{ deps Deps }

// NewReadState returns the use case over the dependencies.
func NewReadState(deps Deps) *ReadState { return &ReadState{deps: deps} }

// Execute returns the state of the deletion.
func (u *ReadState) Execute(ctx context.Context) (State, error) {
	public, err := u.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return State{}, err
	}
	return State{Account: public.AccountFingerprint, IsDeleted: u.deps.Deletion.IsDeleted()}, nil
}

// DeleteCloudData asks the server to delete the account. Nothing restores it.
type DeleteCloudData struct{ deps Deps }

// NewDeleteCloudData returns the use case over the dependencies.
func NewDeleteCloudData(deps Deps) *DeleteCloudData { return &DeleteCloudData{deps: deps} }

// Execute signs the delete challenge of the server with the key of this device, sends it, records that the cloud data is
// deleted, and forgets the links of the vaults of this device to the server, whose vaults are gone, so this device does
// not call the server again until the person chooses Numen Sync again. A device with no identity gets
// session.ErrNoIdentity and the server is not asked. A deletion whose answer does not come is asked again at once: the
// server answers a repeated deletion the same, and refuses the session of an account it deleted, so either ends it on this
// device, as does a deletion the person repeats while an earlier one waits for its answer. A deletion still without an
// answer stays marked for FinishCloudDeletion. A failure to forget one link does not stop the others; every failure is
// returned.
func (u *DeleteCloudData) Execute(ctx context.Context) error {
	public, err := u.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return err
	}
	isWaiting, err := u.deps.isWaiting(ctx, public.AccountFingerprint)
	if err != nil {
		return err
	}
	if err := u.deps.mark(ctx, public.AccountFingerprint); err != nil {
		return err
	}
	if isWaiting {
		err = u.deps.askAgain(ctx, public)
	} else if err = u.deps.deleteOnServer(ctx, public); isUnanswered(err) {
		err = u.deps.askAgain(ctx, public)
	}
	if err != nil {
		return errors.Join(err, u.deps.unmarkRefused(ctx, public.AccountFingerprint, err))
	}
	return u.deps.finish(ctx, public)
}

// FinishCloudDeletion ends on this device a deletion of the cloud data that was sent and got no answer, as after a restart:
// it asks the server again, and once the server answers that the account is deleted it forgets the links and the choice
// of Numen Sync. It does nothing where no deletion waits.
type FinishCloudDeletion struct{ deps Deps }

// NewFinishCloudDeletion returns the use case over the dependencies.
func NewFinishCloudDeletion(deps Deps) *FinishCloudDeletion { return &FinishCloudDeletion{deps: deps} }

// Execute finishes the deletion that waits, and returns session.ErrUnreachable while the server does not answer.
func (u *FinishCloudDeletion) Execute(ctx context.Context) error {
	if u.deps.Marks == nil {
		return nil
	}
	public, err := u.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return err
	}
	isWaiting, err := u.deps.isWaiting(ctx, public.AccountFingerprint)
	if err != nil || !isWaiting {
		return err
	}
	if err := u.deps.askAgain(ctx, public); err != nil {
		return errors.Join(err, u.deps.unmarkRefused(ctx, public.AccountFingerprint, err))
	}
	return u.deps.finish(ctx, public)
}

// refusalError is the answer of the server to the deletion itself: only it says that the account was not deleted.
type refusalError struct{ err error }

func (r refusalError) Error() string { return r.err.Error() }

func (r refusalError) Unwrap() error { return r.err }

func isUnanswered(err error) bool {
	return errors.Is(err, session.ErrUnreachable) || errors.Is(err, context.DeadlineExceeded)
}

func (d Deps) isWaiting(ctx context.Context, account string) (bool, error) {
	if d.Marks == nil {
		return false, nil
	}
	return d.Marks.IsDeletionPending(ctx, account)
}

func (d Deps) mark(ctx context.Context, account string) error {
	if d.Marks == nil {
		return nil
	}
	return d.Marks.MarkDeletion(ctx, account)
}

func (d Deps) unmarkRefused(ctx context.Context, account string, err error) error {
	var refused refusalError
	if d.Marks == nil || !errors.As(err, &refused) || isUnanswered(err) || errors.Is(err, context.Canceled) || errors.Is(err, session.ErrRateLimited) {
		return nil
	}
	return d.Marks.ClearDeletion(ctx, account)
}

func (d Deps) deleteOnServer(ctx context.Context, public session.Identity) error {
	challenge, err := d.Challenges.GetAccountDeleteChallenge(ctx, public.DeviceSignKey)
	if err != nil {
		return err
	}
	signature, err := d.Identity.SignAsDevice(ctx, challenge.Message)
	if err != nil {
		return err
	}
	if err := d.Account.DeleteAccount(ctx, challenge.ID, signature); err != nil {
		return refusalError{err: err}
	}
	return nil
}

func (d Deps) askAgain(ctx context.Context, public session.Identity) error {
	err := d.deleteOnServer(ctx, public)
	if errors.Is(err, session.ErrUnauthenticated) {
		return nil
	}
	return err
}

func (d Deps) finish(ctx context.Context, public session.Identity) error {
	d.Deletion.SetDeleted()
	failed := d.forgetLinks(ctx)
	if d.Choice != nil {
		failed = errors.Join(failed, d.Choice.Clear(ctx, public.AccountFingerprint))
	}
	if failed != nil || d.Marks == nil {
		return failed
	}
	return d.Marks.ClearDeletion(ctx, public.AccountFingerprint)
}

func (d Deps) forgetLinks(ctx context.Context) error {
	if d.Vaults == nil {
		return nil
	}
	vaults, err := d.Vaults.GetVaults(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, vault := range vaults {
		if err := d.forgetLink(ctx, vault.ID); err != nil {
			failed = append(failed, fmt.Errorf("forget the link of the vault %s: %w", vault.ID, err))
		}
	}
	return errors.Join(failed...)
}

func (d Deps) forgetLink(ctx context.Context, id domain.VaultID) error {
	unlock, err := d.Links.LockVault(ctx, id)
	if err != nil {
		return err
	}
	defer unlock()
	_, err = d.Links.ReadLink(ctx, id)
	if errors.Is(err, vaultlink.ErrNotConnected) || errors.Is(err, vaultlink.ErrOtherServer) {
		return nil
	}
	if err != nil {
		return err
	}
	return d.Links.ForgetVault(ctx, id)
}

// ExportAccount reads what the server holds of the account.
type ExportAccount struct{ deps Deps }

// NewExportAccount returns the use case over the dependencies.
func NewExportAccount(deps Deps) *ExportAccount { return &ExportAccount{deps: deps} }

// Execute returns the JSON document of the server. A device with no identity gets session.ErrNoIdentity and the
// server is not asked.
func (u *ExportAccount) Execute(ctx context.Context) ([]byte, error) {
	if _, err := u.deps.Identity.GetPublicIdentity(ctx); err != nil {
		return nil, err
	}
	return u.deps.Subscription.ExportAccount(ctx)
}
