// Package session keeps this device signed in to the sync server.
package session

import (
	"context"
	"errors"
	"fmt"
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
	signInTimeout        = 2 * time.Minute
	challengeLifetime    = 60 * time.Second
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

// Chains is the core that takes the chain of the server which says this device was revoked.
type Chains interface {
	// AdoptChain gives the core a chain the server holds.
	AdoptChain(ctx context.Context, chain []byte) error
}

// Deps are what Keep signs in with. Chains is optional. Jitter picks the random part of the wait after a failure, and
// Report writes a failed sign-in to the log.
type Deps struct {
	Identity Identity
	Server   Server
	Health   Health
	Clock    Clock
	Chains   Chains
	Jitter   Jitter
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

func newRateLimitedConcern() concern {
	return concern{"rate-limited", "The sync server is busy", retryAfterFailure}
}

// Keep signs in with the identity of this device, signs in again before the session ends, and tries
// again where it cannot after a wait picked from the upper half of a backoff that doubles after each failure in a row,
// up to five minutes, and at least the wait a server that limits the calls names. It signs in before the renewal when a
// call finds the session refused and cannot sign in again. It counts the lifetime of a session on the clock of the server, from the
// latest moment the server could have issued the challenge: the server gives a challenge 60 seconds and writes its expiry
// rounded down to the second.
type Keep struct {
	deps Deps

	reportMu sync.Mutex
	raised   string
	isClean  bool

	failures int

	mu        sync.Mutex
	token     string
	isDeleted bool
	deletions uint64
	signedIn  chan struct{}
	running   *sharedSignIn
	refused   chan struct{}
}

// sharedSignIn is a sign-in that the callers of the same moment share. done closes when session and err are set.
type sharedSignIn struct {
	done    chan struct{}
	session domain.Session
	err     error
}

// NewKeep returns the use case over the dependencies.
func NewKeep(deps Deps) *Keep {
	return &Keep{
		deps: deps, reportMu: sync.Mutex{}, raised: "", isClean: false, failures: 0, mu: sync.Mutex{}, token: "", isDeleted: false, deletions: 0,
		signedIn: make(chan struct{}), running: nil, refused: make(chan struct{}, 1),
	}
}

// Execute runs until ctx ends and returns its error.
func (u *Keep) Execute(ctx context.Context) error {
	for {
		wait := u.signIn(ctx)
		if err := ctx.Err(); err != nil {
			return err
		}
		if u.failures > 0 {
			if err := u.deps.Clock.Wait(ctx, wait); err != nil {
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
	current, err := u.joinSignIn(ctx)
	if err != nil {
		return u.raise(ctx, err)
	}
	u.failures = 0
	u.clearItems(ctx)
	return max(current.ExpiresAt.Sub(u.deps.Clock.Now())-renewBeforeExpiry, shortestRenewal)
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
	err := u.deps.Clock.Wait(waitCtx, wait)
	cancel()
	group.Wait()
	if err != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	return nil
}

func (u *Keep) backOff(wait time.Duration) time.Duration {
	for range u.failures {
		wait = min(2*wait, longestRetry)
	}
	u.failures++
	return wait/2 + u.deps.Jitter.Pick(wait-wait/2)
}

// Refresh signs in again after a call refused the session token failed, and returns why it could not. It returns at once
// when the session changed since. Callers of the same moment share one sign-in, which a caller that ends does not end.
func (u *Keep) Refresh(ctx context.Context, failed string) error {
	u.mu.Lock()
	if u.token != "" && u.token != failed {
		u.mu.Unlock()
		return nil
	}
	current := u.getSignIn(ctx)
	u.mu.Unlock()
	_, err := waitSignIn(ctx, current)
	if err != nil && ctx.Err() == nil {
		u.wakeOnRefusal(failed)
	}
	return err
}

func (u *Keep) wakeOnRefusal(failed string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if failed == "" || u.token != failed {
		return
	}
	select {
	case u.refused <- struct{}{}:
	default:
	}
}

func (u *Keep) joinSignIn(ctx context.Context) (domain.Session, error) {
	u.mu.Lock()
	current := u.getSignIn(ctx)
	u.mu.Unlock()
	return waitSignIn(ctx, current)
}

func (u *Keep) getSignIn(ctx context.Context) *sharedSignIn {
	if u.running == nil {
		u.running = &sharedSignIn{done: make(chan struct{}), session: domain.Session{Token: "", ExpiresAt: time.Time{}, AccountFingerprint: ""}, err: nil}
		go u.runSignIn(context.WithoutCancel(ctx), u.running)
	}
	return u.running
}

func waitSignIn(ctx context.Context, current *sharedSignIn) (domain.Session, error) {
	select {
	case <-current.done:
		return current.session, current.err
	case <-ctx.Done():
		return domain.Session{}, ctx.Err()
	}
}

func (u *Keep) runSignIn(ctx context.Context, current *sharedSignIn) {
	ctx, cancel := context.WithTimeout(ctx, signInTimeout)
	defer cancel()
	current.session, current.err = u.open(ctx)
	u.mu.Lock()
	u.running = nil
	u.mu.Unlock()
	close(current.done)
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
	u.deletions++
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
	u.mu.Lock()
	deletions := u.deletions
	u.mu.Unlock()
	identityCtx, cancelIdentity := context.WithTimeout(ctx, hostCallTimeout)
	public, err := u.deps.Identity.GetPublicIdentity(identityCtx)
	cancelIdentity()
	if err != nil {
		return domain.Session{}, err
	}
	started := u.deps.Clock.Now()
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
	if err != nil {
		return domain.Session{}, err
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.deletions != deletions {
		return domain.Session{}, fmt.Errorf("the cloud data was deleted during the sign-in: %w", domain.ErrUnauthenticated)
	}
	u.isDeleted = false
	u.token = current.Token
	close(u.signedIn)
	u.signedIn = make(chan struct{})
	current.ExpiresAt = started.Add(current.ExpiresAt.Sub(getIssuedBy(challenge)))
	return current, nil
}

func getIssuedBy(challenge domain.Challenge) time.Time {
	return challenge.ExpiresAt.Add(time.Second - challengeLifetime)
}

func (u *Keep) raise(ctx context.Context, cause error) time.Duration {
	if ctx.Err() != nil {
		return 0
	}
	u.reportMu.Lock()
	defer u.reportMu.Unlock()
	what := u.getConcern(ctx, cause)
	wait := u.backOff(what.retry)
	if limited, isLimited := errors.AsType[domain.RateLimitedError](cause); isLimited {
		wait = max(wait, min(limited.RetryAfter, longestRetry))
		what.text = GetBusyText(wait)
	}
	if u.raised == what.key {
		return wait
	}
	u.deps.Report(ctx, cause)
	if u.clear(ctx); u.raised != "" {
		return wait
	}
	reportCtx, cancel := context.WithTimeout(ctx, hostCallTimeout)
	defer cancel()
	if u.deps.Health.Report(reportCtx, health.Item{Key: what.key, Severity: health.Warning, Text: what.text}) == nil {
		u.raised = what.key
	}
	return wait
}

func (u *Keep) getConcern(ctx context.Context, cause error) concern {
	revoked, isRevoked := errors.AsType[domain.DeviceRevokedError](cause)
	switch {
	case isRevoked:
		if u.adopt(ctx, revoked) != nil {
			return newSignInFailedConcern()
		}
		return newRevokedConcern()
	case u.IsDeleted() && errors.Is(cause, domain.ErrUnauthenticated):
		return newAccountDeletedConcern()
	case errors.Is(cause, domain.ErrRateLimited):
		return newRateLimitedConcern()
	case errors.Is(cause, domain.ErrNoIdentity):
		return newNoIdentityConcern()
	case errors.Is(cause, domain.ErrUpdateRequired):
		return newUpdateRequiredConcern()
	case errors.Is(cause, domain.ErrUnreachable):
		return newServerUnreachableConcern()
	}
	return newSignInFailedConcern()
}

// GetBusyText returns what the person reads while Numen waits before it calls again a server that limits the calls.
func GetBusyText(wait time.Duration) string {
	minutes := max(1, int((wait+time.Minute-1)/time.Minute))
	if minutes == 1 {
		return "The sync server is busy. Numen tries again in 1 minute."
	}
	return fmt.Sprintf("The sync server is busy. Numen tries again in %d minutes.", minutes)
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
	for _, what := range []concern{newNoIdentityConcern(), newServerUnreachableConcern(), newUpdateRequiredConcern(),
		newRevokedConcern(), newAccountDeletedConcern(), newSignInFailedConcern(), newRateLimitedConcern()} {
		if u.deps.Health.Clear(clearCtx, what.key) != nil {
			return
		}
	}
	u.isClean = true
}
