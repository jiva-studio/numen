// Package session keeps this device signed in to the sync server.
package session

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	domain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/session/failure"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/session/signin"
)

const (
	renewBeforeExpiry = 60 * time.Second
	shortestRenewal   = 5 * time.Second
)

// Health is where the plugin says what does not work. Reporting is best effort: Report and Clear return no
// error for a host that refuses an item, and no work fails because a report did not arrive (see besthealth).
type Health interface {
	Report(ctx context.Context, item health.Item) error
	Clear(ctx context.Context, key string) error
}

// Jitter picks random durations.
type Jitter interface {
	// Pick returns a duration from 0 to limit, both included.
	Pick(limit time.Duration) time.Duration
}

// Clock reads the time and waits.
type Clock interface {
	Now() time.Time
	// Wait returns after d, or when ctx ends with its error.
	Wait(ctx context.Context, d time.Duration) error
}

// Deps are what Keep signs in with. Chains is optional. Jitter picks the random part of the wait after a failure, and
// Report writes a failed sign-in to the log.
type Deps struct {
	Identity signin.Identity
	Server   signin.Server
	Health   Health
	Clock    Clock
	Chains   signin.Chains
	Jitter   Jitter
	Report   func(ctx context.Context, err error)
}

// Keep signs in with the identity of this device, signs in again before the session ends, and tries again where it
// cannot after a wait the failures pick. It signs in before the renewal when a call finds the session refused and cannot
// sign in again.
type Keep struct {
	clock    Clock
	chains   signin.Chains
	signer   *signin.SignIn
	failures *failure.Failures
	refused  chan struct{}
}

// NewKeep returns the use case over the dependencies.
func NewKeep(deps Deps) *Keep {
	return &Keep{
		clock: deps.Clock, chains: deps.Chains,
		signer:   signin.NewSignIn(signin.Deps{Identity: deps.Identity, Server: deps.Server, Clock: deps.Clock, Chains: deps.Chains}),
		failures: failure.NewFailures(failure.Deps{Health: deps.Health, Jitter: deps.Jitter, Report: deps.Report}),
		refused:  make(chan struct{}, 1),
	}
}

// Execute runs until ctx ends and returns its error.
func (u *Keep) Execute(ctx context.Context) error {
	for {
		wait := u.signIn(ctx)
		if err := ctx.Err(); err != nil {
			return err
		}
		if u.failures.IsFailing() {
			if err := u.clock.Wait(ctx, wait); err != nil {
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
	current, err := u.signer.Execute(ctx)
	if err != nil {
		return u.raise(ctx, err)
	}
	u.failures.Clear(ctx)
	return max(current.ExpiresAt.Sub(u.clock.Now())-renewBeforeExpiry, shortestRenewal)
}

func (u *Keep) waitRenewal(ctx context.Context, wait time.Duration) error {
	waitCtx, cancel := context.WithCancel(ctx)
	var group sync.WaitGroup
	group.Go(func() {
		select {
		case <-u.refused:
			cancel()
		case <-waitCtx.Done():
		}
	})
	err := u.clock.Wait(waitCtx, wait)
	cancel()
	group.Wait()
	if err != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	return nil
}

func (u *Keep) raise(ctx context.Context, cause error) time.Duration {
	if ctx.Err() != nil {
		return 0
	}
	isAdopted := u.adopt(ctx, cause) == nil
	return u.failures.Record(ctx, cause, u.signer.IsDeleted(), isAdopted)
}

func (u *Keep) adopt(ctx context.Context, cause error) error {
	revoked, isRevoked := errors.AsType[domain.DeviceRevokedError](cause)
	if !isRevoked || u.chains == nil {
		return nil
	}
	return u.chains.AdoptChain(ctx, revoked.Chain)
}

// Refresh signs in again after a call refused the session token failed, and returns why it could not. It returns at once
// when the session changed since. Callers of the same moment share one sign-in, which a caller that ends does not end.
func (u *Keep) Refresh(ctx context.Context, failed string) error {
	err := u.signer.Refresh(ctx, failed)
	if err != nil && ctx.Err() == nil {
		u.wakeOnRefusal(failed)
	}
	return err
}

func (u *Keep) wakeOnRefusal(failed string) {
	if failed == "" || u.signer.GetToken() != failed {
		return
	}
	select {
	case u.refused <- struct{}{}:
	default:
	}
}

// IsDeleted reports whether this device deleted the cloud data of the account since the last sign-in that succeeded.
func (u *Keep) IsDeleted() bool { return u.signer.IsDeleted() }

// SetDeleted records that this device deleted the cloud data of the account, and drops the token of the session the
// server ended.
func (u *Keep) SetDeleted() { u.signer.SetDeleted() }

// WatchSignIn returns a channel that closes at the next sign-in that succeeds.
func (u *Keep) WatchSignIn() <-chan struct{} { return u.signer.WatchSignIn() }

// GetToken returns the token of the session, empty before the first sign-in.
func (u *Keep) GetToken() string { return u.signer.GetToken() }
