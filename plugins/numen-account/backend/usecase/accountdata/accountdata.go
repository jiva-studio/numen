// Package accountdata deletes the account on the account server and exports what the servers hold of it. The notes in the
// vaults of this device stay in every case.
package accountdata

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/ports"
)

// Deps are what the use cases need. Deletion is kept by the sign-in.
type Deps struct {
	Core       Core
	Identity   ports.Identity
	Challenges ports.DeleteChallenges
	Account    ports.AccountData
	Deletion   ports.Deletion
	Marks      Marks
}

// Core is the core of this device, which holds how long the chain of the account was.
type Core interface {
	// PutAccountDeleted tells the core that the server deleted the account, so it accepts the shorter chain of a new one.
	PutAccountDeleted(ctx context.Context, account string) error
}

// Marks keep, across restarts, the deletions of the cloud data that are not finished on this device.
type Marks interface {
	MarkDeletion(ctx context.Context, account string) error
	// IsDeletionPending reports whether a deletion was sent and the server did not confirm it yet.
	IsDeletionPending(ctx context.Context, account string) (bool, error)
	// ConfirmDeletion records that the server confirmed the deletion and forgets the choice of the server in the same write, so no
	// retry sends a deletion again to an account the person opened since.
	ConfirmDeletion(ctx context.Context, account string) error
	// IsDeletionConfirmed reports whether the server confirmed a deletion that the core does not know of yet.
	IsDeletionConfirmed(ctx context.Context, account string) (bool, error)
	ClearDeletion(ctx context.Context, account string) error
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
// deleted, forgets the choice of the account server, so this device signs in to it no more until the person chooses it again, and tells the core. At their next sign-in the other plugins get a refusal for the account and drop their data of it. A device with no identity gets
// session.ErrNoIdentity and the server is not asked. A deletion whose answer does not come is asked again at once: the
// server answers a repeated deletion the same, and refuses the session of an account it deleted, so either ends it on this
// device, as does a deletion the person repeats while an earlier one waits for its answer. A deletion still without an
// answer stays marked for FinishCloudDeletion. A deletion the server confirmed before and the core does not know of is finished first;
// the server is then asked only if the person opened the account again since.
func (u *DeleteCloudData) Execute(ctx context.Context) error {
	public, err := u.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return err
	}
	isConfirmed, err := u.deps.finishConfirmed(ctx, public.AccountFingerprint)
	if err != nil {
		return err
	}
	err = u.delete(ctx, public)
	if isConfirmed && errors.Is(err, session.ErrNotChosen) {
		return nil
	}
	return err
}

func (u *DeleteCloudData) delete(ctx context.Context, public session.Identity) error {
	isWaiting, err := u.deps.Marks.IsDeletionPending(ctx, public.AccountFingerprint)
	if err != nil {
		return err
	}
	if err := u.deps.Marks.MarkDeletion(ctx, public.AccountFingerprint); err != nil {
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
// it asks the server again, and once the server answers that the account is deleted it records the deletion. A deletion the server
// confirmed is finished without another request: only the core gets it. It does nothing where no deletion waits.
type FinishCloudDeletion struct{ deps Deps }

// NewFinishCloudDeletion returns the use case over the dependencies.
func NewFinishCloudDeletion(deps Deps) *FinishCloudDeletion { return &FinishCloudDeletion{deps: deps} }

// Execute finishes the deletion that waits, and returns session.ErrUnreachable while the server does not answer.
func (u *FinishCloudDeletion) Execute(ctx context.Context) error {
	public, err := u.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return err
	}
	if isConfirmed, err := u.deps.finishConfirmed(ctx, public.AccountFingerprint); err != nil || isConfirmed {
		return err
	}
	isWaiting, err := u.deps.Marks.IsDeletionPending(ctx, public.AccountFingerprint)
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

func (d Deps) unmarkRefused(ctx context.Context, account string, err error) error {
	var refused refusalError
	if !errors.As(err, &refused) || isUnanswered(err) || errors.Is(err, context.Canceled) || errors.Is(err, session.ErrRateLimited) {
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
	err = d.Account.DeleteAccount(ctx, challenge.ID, signature)
	if errors.Is(err, session.ErrAccountDeleted) {
		return nil
	}
	if err != nil {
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
	if err := d.Marks.ConfirmDeletion(ctx, public.AccountFingerprint); err != nil {
		return err
	}
	return d.tellCore(ctx, public.AccountFingerprint)
}

func (d Deps) finishConfirmed(ctx context.Context, account string) (bool, error) {
	isConfirmed, err := d.Marks.IsDeletionConfirmed(ctx, account)
	if err != nil || !isConfirmed {
		return false, err
	}
	return true, d.tellCore(ctx, account)
}

func (d Deps) tellCore(ctx context.Context, account string) error {
	// A device whose identity was removed since has no chain length to forget: a restore learns of the deletion from the server.
	if err := d.Core.PutAccountDeleted(ctx, account); err != nil && !errors.Is(err, session.ErrNoIdentity) {
		return err
	}
	return d.Marks.ClearDeletion(ctx, account)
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
	return u.deps.Account.ExportAccount(ctx)
}
