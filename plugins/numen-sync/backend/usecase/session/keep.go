// Package session keeps this device signed in to the sync server.
package session

import (
	"context"
	"errors"
	"sync"
	"time"

	domain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

const (
	renewBeforeExpiry = 60 * time.Second
	shortestRenewal   = 5 * time.Second
	// choiceReadInterval is how often a device that did not choose Numen Sync reads the choice again; the read is local.
	choiceReadInterval = 5 * time.Second
)

// SignIns signs this device in and keeps the token of the session.
type SignIns interface {
	// Execute signs in, or joins the sign-in that runs, and returns its session.
	Execute(ctx context.Context) (domain.Session, error)
	// Refresh signs in again after a call that sent the failed token was refused.
	Refresh(ctx context.Context, failed string) error
	GetToken() string
}

// Failures reports the sign-ins that failed in a row and picks the wait before the next one.
type Failures interface {
	// Record reports the failed sign-in of the cause and returns the wait before the next one. isAdopted is whether
	// the core took the chain of a revoke the cause names.
	Record(ctx context.Context, cause error, isAdopted bool) time.Duration
	// Clear ends the failures in a row after a sign-in that succeeded.
	Clear(ctx context.Context)
	IsFailing() bool
}

// Chains is the core that takes the chain of the server which says this device was revoked.
type Chains interface {
	// AdoptChain gives the core a chain the server holds.
	AdoptChain(ctx context.Context, chain []byte) error
}

// Contact keeps how the last call to the sync server ended: nil when the server answered.
type Contact interface {
	Record(err error)
}

// DeletedAccount forgets what this device keeps of an account the person deleted.
type DeletedAccount interface {
	// Execute forgets the links of the vaults and the choice of Numen Sync, and says that the account was deleted.
	Execute(ctx context.Context) error
	// ClearItem takes away what Execute said.
	ClearItem(ctx context.Context)
}

// Backoff keeps why the last sign-in failed and waits before the next one.
type Backoff interface {
	// SetFailure keeps why the last sign-in failed, nil after one that succeeded.
	SetFailure(err error)
	GetFailure() error
	// Wait waits after a failed sign-in, less after EndEarly.
	Wait(ctx context.Context, wait time.Duration) error
	// EndEarly says that the server refused the session of a call, so it answers again.
	EndEarly()
	// GetRest returns what is left of the wait EndEarly shortened when the sign-in after it did not reach the server either.
	GetRest() time.Duration
}

// Deps are what Keep signs in with. Chains, Contact and Deleted are optional.
type Deps struct {
	SignIn   SignIns
	Failures Failures
	Backoff  Backoff
	Clock    ports.Clock
	Chains   Chains
	Contact  Contact
	Deleted  DeletedAccount
}

// Keep signs in with the identity of this device, signs in again before the session ends, and tries again where it
// cannot after the wait Failures picks. It signs in before the renewal when a call finds the session refused and
// cannot sign in again, and before the wait for an identity ends when Wake is called, as after a restore of the identity. A device on which the person did not choose Numen Sync reads the choice again every few seconds, or
// when Wake is called, and raises nothing. While the sign-ins fail, a call keeps the session this device holds; one that
// was refused it, or holds none, gets the last failure and waits for the loop, which tries again after the backoff, or earlier when
// the server refuses the session of a call after a sign-in that could not reach it. A sign-in
// refused because the account was deleted forgets the account through Deleted, after which the device signs in no more
// until the person chooses Numen Sync again; a failure to forget it is tried again after the backoff, before any other
// sign-in, so the device never signs in to the new account the server opens once it erased the deleted one.
type Keep struct {
	deps  Deps
	woken chan struct{}

	forget *pendingForget
}

// NewKeep returns the use case over the dependencies.
func NewKeep(deps Deps) *Keep {
	var forget *pendingForget
	if deps.Deleted != nil {
		forget = &pendingForget{deleted: deps.Deleted, mu: sync.Mutex{}, isPending: false}
	}
	return &Keep{deps: deps, woken: make(chan struct{}, 1), forget: forget}
}

// Execute runs until ctx ends and returns its error.
func (u *Keep) Execute(ctx context.Context) error {
	for {
		wait := u.signIn(ctx)
		if err := ctx.Err(); err != nil {
			return err
		}
		if u.deps.Failures.IsFailing() && !errors.Is(u.deps.Backoff.GetFailure(), domain.ErrNoIdentity) {
			if err := u.deps.Backoff.Wait(ctx, wait); err != nil {
				return err
			}
			continue
		}
		if err := u.waitRenewal(ctx, wait); err != nil {
			return err
		}
	}
}

func (u *Keep) signIn(ctx context.Context) time.Duration {
	var current domain.Session
	var err error
	if u.forget != nil && u.forget.isUnfinished() {
		err = domain.ErrAccountDeleted
	} else {
		current, err = u.deps.SignIn.Execute(ctx)
	}
	if errors.Is(err, domain.ErrAccountDeleted) && u.forget != nil && ctx.Err() == nil {
		if forgetErr := u.forget.execute(ctx); forgetErr != nil {
			err = errors.Join(err, forgetErr)
		} else {
			u.record(err)
			err = domain.ErrSyncNotChosen
		}
	}
	if errors.Is(err, domain.ErrSyncNotChosen) {
		u.deps.Backoff.SetFailure(nil)
		u.deps.Failures.Clear(ctx)
		return choiceReadInterval
	}
	if err != nil {
		if ctx.Err() == nil {
			u.record(err)
			u.deps.Backoff.SetFailure(err)
		}
		if rest := u.deps.Backoff.GetRest(); rest > 0 {
			return rest
		}
		return u.raise(ctx, err)
	}
	u.record(nil)
	u.deps.Backoff.SetFailure(nil)
	u.deps.Failures.Clear(ctx)
	if u.deps.Deleted != nil {
		u.deps.Deleted.ClearItem(ctx)
	}
	return max(current.ExpiresAt.Sub(u.deps.Clock.Now())-renewBeforeExpiry, shortestRenewal)
}

func (u *Keep) waitRenewal(ctx context.Context, wait time.Duration) error {
	waitCtx, cancel := context.WithCancel(ctx)
	var group sync.WaitGroup
	group.Go(func() {
		select {
		case <-u.woken:
			cancel()
		case <-waitCtx.Done():
		}
	})
	err := u.deps.Clock.Wait(waitCtx, wait)
	cancel()
	group.Wait()
	if err != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	return nil
}

func (u *Keep) record(err error) {
	if u.deps.Contact != nil {
		u.deps.Contact.Record(err)
	}
}

func (u *Keep) raise(ctx context.Context, cause error) time.Duration {
	if ctx.Err() != nil {
		return 0
	}
	isAdopted := u.adopt(ctx, cause) == nil
	return u.deps.Failures.Record(ctx, cause, isAdopted)
}

func (u *Keep) adopt(ctx context.Context, cause error) error {
	revoked, isRevoked := errors.AsType[domain.DeviceRevokedError](cause)
	if !isRevoked || u.deps.Chains == nil {
		return nil
	}
	return u.deps.Chains.AdoptChain(ctx, revoked.Chain)
}

// Wake ends the wait before the next sign-in, as after the person chose Numen Sync.
func (u *Keep) Wake() {
	select {
	case u.woken <- struct{}{}:
	default:
	}
}

// Refresh signs in again after a call refused the session token failed, and returns why it could not. It returns at once
// when the session changed since. Callers of the same moment share one sign-in, which stops only when every caller ended.
// A sign-in that fails ends the wait for the renewal. While the sign-ins of the loop fail, it signs in to nothing and
// returns the last failure, unless it holds a session other than the failed one: the loop tries again after its backoff.
// A loop that found no identity asked the server nothing, so Refresh signs in, as after a restore the loop still waits for.
// A call refused with a session shows that the server answers again, so the loop does not wait out the backoff.
// A sign-in refused because the account was deleted leaves the forget of the account to the loop, and until it is done
// Refresh signs in to nothing and returns domain.ErrAccountDeleted.
func (u *Keep) Refresh(ctx context.Context, failed string) error {
	if u.forget != nil && u.forget.isUnfinished() {
		return domain.ErrAccountDeleted
	}
	if cause := u.deps.Backoff.GetFailure(); cause != nil && u.deps.Failures.IsFailing() && !errors.Is(cause, domain.ErrNoIdentity) {
		return u.refreshInBackoff(failed, cause)
	}
	err := u.deps.SignIn.Refresh(ctx, failed)
	if errors.Is(err, domain.ErrAccountDeleted) && u.forget != nil {
		u.forget.markUnfinished()
		u.Wake()
	}
	if ctx.Err() == nil {
		u.record(err)
	}
	if err != nil && ctx.Err() == nil {
		u.wakeOnRefusal(failed)
	}
	return err
}

func (u *Keep) refreshInBackoff(failed string, cause error) error {
	if u.isReplaced(failed) {
		return nil
	}
	if failed != "" {
		u.deps.Backoff.EndEarly()
	}
	return cause
}

func (u *Keep) isReplaced(failed string) bool {
	token := u.deps.SignIn.GetToken()
	return token != "" && token != failed
}

func (u *Keep) wakeOnRefusal(failed string) {
	if failed == "" || u.deps.SignIn.GetToken() != failed {
		return
	}
	u.Wake()
}

// pendingForget forgets a deleted account through DeletedAccount and keeps whether that is unfinished: the last forget
// failed, or a refresh found the account deleted and the loop has not forgotten it yet.
type pendingForget struct {
	deleted DeletedAccount

	mu        sync.Mutex
	isPending bool
}

func (f *pendingForget) execute(ctx context.Context) error {
	err := f.deleted.Execute(ctx)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.isPending = err != nil
	return err
}

func (f *pendingForget) isUnfinished() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.isPending
}

func (f *pendingForget) markUnfinished() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.isPending = true
}
