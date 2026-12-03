// Package session keeps this device signed in to the sync server.
package session

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	domain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
)

const (
	retryWithoutIdentity = 5 * time.Second
	retryAfterFailure    = 30 * time.Second
	renewBeforeExpiry    = 60 * time.Second
	shortestRenewal      = 5 * time.Second
	longestRetry         = 5 * time.Minute
	hostCallTimeout      = 30 * time.Second
)

// Identity is the identity of this device, which the host keeps.
type Identity interface {
	// GetPublicIdentity returns session.ErrNoIdentity where the device holds none.
	GetPublicIdentity(ctx context.Context) (domain.Identity, error)
	// SignAsDevice signs the message with the key of the device.
	SignAsDevice(ctx context.Context, message []byte) ([]byte, error)
}

// Server is the sync server. Its errors are session.ErrUpdateRequired, session.ErrUnauthenticated and
// session.ErrUnreachable where they apply.
type Server interface {
	// GetChallenge asks for a challenge and returns it ready to sign, or an error for one it must not sign.
	GetChallenge(ctx context.Context, deviceSignKey []byte) (domain.Challenge, error)
	// SignIn sends the proof and returns the session.
	SignIn(ctx context.Context, proof domain.Proof) (domain.Session, error)
}

// Health is where the plugin says what does not work. Reporting is best effort: Report and Clear return no
// error for a host that refuses an item, and no work fails because a report did not arrive (see besthealth).
type Health interface {
	Report(ctx context.Context, item health.Item) error
	Clear(ctx context.Context, key string) error
}

// Clock reads the time and waits.
type Clock interface {
	Now() time.Time
	// Wait returns after d, or when ctx ends with its error.
	Wait(ctx context.Context, d time.Duration) error
}

// Chains is the core that takes the chain of the server which says this device was revoked.
type Chains interface {
	// AdoptChain gives the core a chain the server holds.
	AdoptChain(ctx context.Context, chain []byte) error
}

// Deps are what Keep signs in with. Chains is optional. Report writes a failed sign-in to the log.
type Deps struct {
	Identity Identity
	Server   Server
	Health   Health
	Clock    Clock
	Chains   Chains
	Report   func(ctx context.Context, err error)
}

// concern is an item of health the plugin raises, and how long it waits before it tries again.
type concern struct {
	key, text string
	retry     time.Duration
}

func newNoIdentityConcern() concern {
	return concern{"no-identity", "No identity on this device", retryWithoutIdentity}
}

func newServerUnreachableConcern() concern {
	return concern{"server-unreachable", "Could not reach the sync server", retryAfterFailure}
}

func newUpdateRequiredConcern() concern {
	return concern{"update-required", "Update Numen", retryAfterFailure}
}

func newRevokedConcern() concern {
	return concern{"device-revoked", "This device was revoked", retryAfterFailure}
}

func newAccountDeletedConcern() concern {
	return concern{"account-deleted", "Your cloud data was deleted", retryAfterFailure}
}

func newSignInFailedConcern() concern {
	return concern{"sign-in-failed", "Could not sign in", retryAfterFailure}
}

// Keep signs in with the identity of this device, signs in again before the session ends, and tries
// again where it cannot, waiting twice as long after each failure in a row, up to five minutes.
type Keep struct {
	deps Deps

	reportMu sync.Mutex
	raised   string
	isClean  bool

	failures int

	mu        sync.Mutex
	token     string
	isDeleted bool
	signedIn  chan struct{}
}

// NewKeep returns the use case over the dependencies.
func NewKeep(deps Deps) *Keep {
	return &Keep{deps: deps, reportMu: sync.Mutex{}, raised: "", isClean: false, failures: 0, mu: sync.Mutex{}, token: "", isDeleted: false, signedIn: make(chan struct{})}
}

// Execute runs until ctx ends and returns its error.
func (u *Keep) Execute(ctx context.Context) error {
	for {
		wait, isFailed := u.signIn(ctx)
		wait = u.backOff(wait, isFailed)
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := u.deps.Clock.Wait(ctx, wait); err != nil {
			return err
		}
	}
}

func (u *Keep) signIn(ctx context.Context) (time.Duration, bool) {
	current, err := u.open(ctx)
	if err != nil {
		return u.raise(ctx, err), true
	}
	u.clearItems(ctx)
	return max(current.ExpiresAt.Sub(u.deps.Clock.Now())-renewBeforeExpiry, shortestRenewal), false
}

func (u *Keep) backOff(wait time.Duration, isFailed bool) time.Duration {
	if !isFailed {
		u.failures = 0
		return wait
	}
	for range u.failures {
		wait = min(2*wait, longestRetry)
	}
	u.failures++
	return wait
}

// Refresh signs in once more and returns why it could not.
func (u *Keep) Refresh(ctx context.Context) error {
	_, err := u.open(ctx)
	return err
}

// IsDeleted reports whether this device deleted the cloud data of the account since the last sign-in that succeeded.
func (u *Keep) IsDeleted() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.isDeleted
}

// SetDeleted records that this device deleted the cloud data of the account, and drops the token of the session the
// server ended.
func (u *Keep) SetDeleted() {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.isDeleted, u.token = true, ""
}

// WatchSignIn returns a channel that closes at the next sign-in that succeeds.
func (u *Keep) WatchSignIn() <-chan struct{} {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.signedIn
}

// GetToken returns the token of the session, empty before the first sign-in.
func (u *Keep) GetToken() string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.token
}

func (u *Keep) open(ctx context.Context) (domain.Session, error) {
	current, err := u.signInOnce(ctx)
	stale, isStale := errors.AsType[domain.ChainStaleError](err)
	if !isStale || u.deps.Chains == nil {
		return current, err
	}
	if err := u.deps.Chains.AdoptChain(ctx, stale.Head); err != nil {
		return domain.Session{}, err
	}
	return u.signInOnce(ctx)
}

func (u *Keep) signInOnce(ctx context.Context) (domain.Session, error) {
	identityCtx, cancelIdentity := context.WithTimeout(ctx, hostCallTimeout)
	public, err := u.deps.Identity.GetPublicIdentity(identityCtx)
	cancelIdentity()
	if err != nil {
		return domain.Session{}, err
	}
	challenge, err := u.deps.Server.GetChallenge(ctx, public.DeviceSignKey)
	if err != nil {
		return domain.Session{}, err
	}
	signCtx, cancelSign := context.WithTimeout(ctx, hostCallTimeout)
	signature, err := u.deps.Identity.SignAsDevice(signCtx, challenge.Message)
	cancelSign()
	if err != nil {
		return domain.Session{}, err
	}
	current, err := u.deps.Server.SignIn(ctx, domain.Proof{
		ChallengeID: challenge.ID, DeviceSignKey: public.DeviceSignKey, Signature: signature, Chain: public.Chain,
	})
	u.mu.Lock()
	defer u.mu.Unlock()
	if err != nil {
		return domain.Session{}, err
	}
	u.isDeleted = false
	u.token = current.Token
	close(u.signedIn)
	u.signedIn = make(chan struct{})
	return current, nil
}

func (u *Keep) raise(ctx context.Context, cause error) time.Duration {
	if ctx.Err() != nil {
		return 0
	}
	u.reportMu.Lock()
	defer u.reportMu.Unlock()
	what := newSignInFailedConcern()
	revoked, isRevoked := errors.AsType[domain.DeviceRevokedError](cause)
	isDeleted := u.IsDeleted() && errors.Is(cause, domain.ErrUnauthenticated)
	switch {
	case isRevoked:
		what = newRevokedConcern()
		if u.adopt(ctx, revoked) != nil {
			what = newSignInFailedConcern()
		}
	case isDeleted:
		what = newAccountDeletedConcern()
	case errors.Is(cause, domain.ErrNoIdentity):
		what = newNoIdentityConcern()
	case errors.Is(cause, domain.ErrUpdateRequired):
		what = newUpdateRequiredConcern()
	case errors.Is(cause, domain.ErrUnreachable):
		what = newServerUnreachableConcern()
	}
	if u.raised == what.key {
		return what.retry
	}
	u.deps.Report(ctx, cause)
	if u.clear(ctx); u.raised != "" {
		return what.retry
	}
	reportCtx, cancel := context.WithTimeout(ctx, hostCallTimeout)
	defer cancel()
	if u.deps.Health.Report(reportCtx, health.Item{Key: what.key, Severity: health.Warning, Text: what.text}) == nil {
		u.raised = what.key
	}
	return what.retry
}

func (u *Keep) clearItems(ctx context.Context) {
	u.reportMu.Lock()
	defer u.reportMu.Unlock()
	u.clear(ctx)
}

func (u *Keep) clear(ctx context.Context) {
	if u.raised == "" {
		u.clearLeft(ctx)
		return
	}
	clearCtx, cancel := context.WithTimeout(ctx, hostCallTimeout)
	defer cancel()
	if u.deps.Health.Clear(clearCtx, u.raised) == nil {
		u.raised = ""
	}
}

func (u *Keep) adopt(ctx context.Context, revoked domain.DeviceRevokedError) error {
	if u.deps.Chains == nil {
		return nil
	}
	return u.deps.Chains.AdoptChain(ctx, revoked.Chain)
}

func (u *Keep) clearLeft(ctx context.Context) {
	if u.isClean {
		return
	}
	clearCtx, cancel := context.WithTimeout(ctx, hostCallTimeout)
	defer cancel()
	for _, what := range []concern{newNoIdentityConcern(), newServerUnreachableConcern(), newUpdateRequiredConcern(), newRevokedConcern(), newAccountDeletedConcern(), newSignInFailedConcern()} {
		if u.deps.Health.Clear(clearCtx, what.key) != nil {
			return
		}
	}
	u.isClean = true
}
