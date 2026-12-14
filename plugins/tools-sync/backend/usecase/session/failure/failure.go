// Package failure tells the person why this device cannot sign in to the sync server, and picks the wait before the next
// sign-in.
package failure

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	domain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

const (
	retryWithoutIdentity = 5 * time.Second
	retryAfterFailure    = 30 * time.Second
	longestRetry         = 5 * time.Minute
	hostCallTimeout      = 30 * time.Second
)

// Deps are what the failures report to. Jitter picks the random part of the wait after a failure, and Report writes a
// failed sign-in to the log.
type Deps struct {
	Health ports.Health
	Jitter ports.Jitter
	Report func(ctx context.Context, err error)
}

// concern is an item of health the plugin raises, how long it waits before it tries again, and its severity: an error
// for a failure that stops the sync until the person acts, a warning for one that passes by itself.
type concern struct {
	key, text string
	retry     time.Duration
	severity  health.Severity
}

func newServerUnreachableConcern() concern {
	return concern{"server-unreachable", "Could not reach the sync server", retryAfterFailure, health.Warning}
}

func newUpdateRequiredConcern() concern {
	return concern{"update-required", "Update Numen", retryAfterFailure, health.Error}
}

func newRevokedConcern() concern {
	return concern{"device-revoked", "This device was revoked", retryAfterFailure, health.Error}
}

func newAccountDeletedConcern() concern {
	return concern{"account-deleted", "Your cloud data was deleted", retryAfterFailure, health.Error}
}

func newSignInFailedConcern() concern {
	return concern{"sign-in-failed", "Could not sign in", retryAfterFailure, health.Error}
}

func newRateLimitedConcern() concern {
	return concern{"rate-limited", "The sync server is busy", retryAfterFailure, health.Warning}
}

func newKeyStoreFailedConcern() concern {
	return concern{"key-store-failed", "Could not read this device's identity. Check the system keychain.", retryAfterFailure, health.Error}
}

// Failures counts the sign-ins that failed in a row and keeps the item of health of the last one. The wait after a
// failure is picked from the upper half of a backoff that doubles after each failure in a row, up to five minutes, and is
// at least the wait a server that limits the calls names.
type Failures struct {
	deps    Deps
	mu      sync.Mutex
	raised  string
	isClean bool
	count   int
}

// NewFailures returns the failures over the dependencies.
func NewFailures(deps Deps) *Failures {
	return &Failures{deps: deps, mu: sync.Mutex{}, raised: "", isClean: false, count: 0}
}

// Record reports the failed sign-in of the cause and returns the wait before the next one. isDeleted is whether this
// device deleted the cloud data since its last sign-in; isAdopted is whether the core took the chain of a revoke the
// cause names. A device with no identity does not use Numen Sync, so its cause raises no item and clears the item of
// an earlier failure.
func (f *Failures) Record(ctx context.Context, cause error, isDeleted, isAdopted bool) time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	if errors.Is(cause, domain.ErrNoIdentity) {
		wait := f.backOff(retryWithoutIdentity)
		f.clear(ctx)
		return wait
	}
	what := getConcern(cause, isDeleted, isAdopted)
	wait := f.backOff(what.retry)
	if limited, isLimited := errors.AsType[domain.RateLimitedError](cause); isLimited {
		wait = max(wait, min(limited.RetryAfter, longestRetry))
		what.text = domain.GetBusyText(wait)
	}
	if f.raised == what.key {
		return wait
	}
	f.deps.Report(ctx, cause)
	if f.clear(ctx); f.raised != "" {
		return wait
	}
	reportCtx, cancel := context.WithTimeout(ctx, hostCallTimeout)
	defer cancel()
	if f.deps.Health.Report(reportCtx, health.Item{Key: what.key, Severity: what.severity, Text: what.text}) == nil {
		f.raised = what.key
	}
	return wait
}

// Clear ends the failures in a row after a sign-in that succeeded and clears their items of health.
func (f *Failures) Clear(ctx context.Context) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.count = 0
	f.clear(ctx)
}

// IsFailing reports whether the last sign-in failed.
func (f *Failures) IsFailing() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.count > 0
}

func (f *Failures) backOff(wait time.Duration) time.Duration {
	for range f.count {
		wait = min(2*wait, longestRetry)
	}
	f.count++
	return wait/2 + f.deps.Jitter.Pick(wait-wait/2)
}

func getConcern(cause error, isDeleted, isAdopted bool) concern {
	isRevoked := errors.As(cause, new(domain.DeviceRevokedError))
	switch {
	case isRevoked:
		if !isAdopted {
			return newSignInFailedConcern()
		}
		return newRevokedConcern()
	case isDeleted && errors.Is(cause, domain.ErrUnauthenticated):
		return newAccountDeletedConcern()
	case errors.Is(cause, domain.ErrKeyStore):
		return newKeyStoreFailedConcern()
	case errors.Is(cause, domain.ErrRateLimited):
		return newRateLimitedConcern()
	case errors.Is(cause, domain.ErrUpdateRequired):
		return newUpdateRequiredConcern()
	case errors.Is(cause, domain.ErrUnreachable):
		return newServerUnreachableConcern()
	}
	return newSignInFailedConcern()
}

func (f *Failures) clear(ctx context.Context) {
	if f.raised == "" {
		f.clearLeft(ctx)
		return
	}
	clearCtx, cancel := context.WithTimeout(ctx, hostCallTimeout)
	defer cancel()
	if f.deps.Health.Clear(clearCtx, f.raised) == nil {
		f.raised = ""
	}
}

func (f *Failures) clearLeft(ctx context.Context) {
	if f.isClean {
		return
	}
	clearCtx, cancel := context.WithTimeout(ctx, hostCallTimeout)
	defer cancel()
	for _, what := range []concern{newServerUnreachableConcern(), newUpdateRequiredConcern(), newRevokedConcern(),
		newAccountDeletedConcern(), newSignInFailedConcern(), newRateLimitedConcern(), newKeyStoreFailedConcern()} {
		if f.deps.Health.Clear(clearCtx, what.key) != nil {
			return
		}
	}
	f.isClean = true
}
