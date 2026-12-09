// Package signin signs this device in to the sync server with its identity and keeps the token of the session.
package signin

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	domain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

const (
	hostCallTimeout   = 30 * time.Second
	signInTimeout     = 2 * time.Minute
	challengeLifetime = 60 * time.Second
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

// Chains is the core that takes the chain of the server which says this device was revoked.
type Chains interface {
	// AdoptChain gives the core a chain the server holds.
	AdoptChain(ctx context.Context, chain []byte) error
}

// Choice reports whether the person chose Numen Sync on this device, so that it may call the sync server.
type Choice interface {
	Execute(ctx context.Context) (bool, error)
}

// Deps are what the sign-in needs. Chains and Choice are optional: without Choice every identity may sign in.
type Deps struct {
	Identity Identity
	Server   Server
	Clock    ports.Clock
	Chains   Chains
	Choice   Choice
}

// SignIn signs in and keeps the token of the session. Callers of the same moment share one sign-in, which runs while
// one of them waits and is canceled when the last one stops waiting. It counts the lifetime of a session on the clock of
// the server, from the latest moment the server could have issued the challenge: the server gives a challenge 60 seconds
// and writes its expiry rounded down to the second. It counts the deletions of the cloud data since the last sign-in that
// succeeded.
type SignIn struct {
	deps Deps

	mu        sync.Mutex
	token     string
	deletions uint64
	signedIn  chan struct{}
	running   *sharedSignIn
}

// sharedSignIn is a sign-in that the callers of the same moment share. done closes when session and err are set; cancel
// stops it once callers, the callers that wait for it, falls to none.
type sharedSignIn struct {
	done    chan struct{}
	session domain.Session
	err     error
	callers int
	cancel  context.CancelFunc
}

// NewSignIn returns the sign-in over the dependencies.
func NewSignIn(deps Deps) *SignIn {
	return &SignIn{deps: deps, mu: sync.Mutex{}, token: "", deletions: 0, signedIn: make(chan struct{}), running: nil}
}

// Execute signs in, or joins the sign-in that runs, and returns its session. Before the person chose Numen Sync on this
// device it returns session.ErrSyncNotChosen and asks the server nothing. A joined sign-in that read the choice before the
// person made it is followed by one more.
func (s *SignIn) Execute(ctx context.Context) (domain.Session, error) {
	current, err := s.join(ctx)
	if !isChosenSince(ctx, s, err) {
		return current, err
	}
	return s.join(ctx)
}

func (s *SignIn) join(ctx context.Context) (domain.Session, error) {
	s.mu.Lock()
	current := s.getSignIn(ctx)
	s.mu.Unlock()
	return waitSignIn(ctx, s, current)
}

func isChosenSince(ctx context.Context, s *SignIn, err error) bool {
	return errors.Is(err, domain.ErrSyncNotChosen) && s.checkChoice(ctx) == nil
}

// Refresh signs in again after a call that sent the failed token was refused, as Execute does. It returns at once when the
// session changed since.
func (s *SignIn) Refresh(ctx context.Context, failed string) error {
	s.mu.Lock()
	if s.token != "" && s.token != failed {
		s.mu.Unlock()
		return nil
	}
	current := s.getSignIn(ctx)
	s.mu.Unlock()
	_, err := waitSignIn(ctx, s, current)
	if isChosenSince(ctx, s, err) {
		_, err = s.join(ctx)
	}
	return err
}

func (s *SignIn) getSignIn(ctx context.Context) *sharedSignIn {
	if s.running == nil {
		runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
		s.running = &sharedSignIn{
			done: make(chan struct{}), session: domain.Session{Token: "", ExpiresAt: time.Time{}, AccountFingerprint: ""}, err: nil, callers: 0, cancel: cancel,
		}
		go s.run(runCtx, s.running)
	}
	s.running.callers++
	return s.running
}

func waitSignIn(ctx context.Context, s *SignIn, current *sharedSignIn) (domain.Session, error) {
	select {
	case <-current.done:
		stopWaiting(s, current)
		return current.session, current.err
	case <-ctx.Done():
		stopWaiting(s, current)
		return domain.Session{}, ctx.Err()
	}
}

func stopWaiting(s *SignIn, current *sharedSignIn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current.callers--
	if current.callers > 0 {
		return
	}
	current.cancel()
	if s.running == current {
		s.running = nil
	}
}

func (s *SignIn) run(ctx context.Context, current *sharedSignIn) {
	ctx, cancel := context.WithTimeout(ctx, signInTimeout)
	defer cancel()
	current.session, current.err = s.open(ctx)
	s.mu.Lock()
	if s.running == current {
		s.running = nil
	}
	s.mu.Unlock()
	close(current.done)
}

// IsDeleted reports whether this device deleted the cloud data of the account since the last sign-in that succeeded.
func (s *SignIn) IsDeleted() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.deletions > 0
}

// SetDeleted records that this device deleted the cloud data of the account, and drops the token of the session the
// server ended.
func (s *SignIn) SetDeleted() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.token = ""
	s.deletions++
}

// WatchSignIn returns a channel that closes at the next sign-in that succeeds.
func (s *SignIn) WatchSignIn() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.signedIn
}

// GetToken returns the token of the session, empty before the first sign-in.
func (s *SignIn) GetToken() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.token
}

func (s *SignIn) open(ctx context.Context) (domain.Session, error) {
	current, err := s.signInOnce(ctx)
	stale, isStale := errors.AsType[domain.ChainStaleError](err)
	if !isStale || s.deps.Chains == nil {
		return current, err
	}
	if err := s.deps.Chains.AdoptChain(ctx, stale.Head); err != nil {
		return domain.Session{}, err
	}
	return s.signInOnce(ctx)
}

func (s *SignIn) signInOnce(ctx context.Context) (domain.Session, error) {
	s.mu.Lock()
	deletions := s.deletions
	s.mu.Unlock()
	identityCtx, cancelIdentity := context.WithTimeout(ctx, hostCallTimeout)
	public, err := s.deps.Identity.GetPublicIdentity(identityCtx)
	cancelIdentity()
	if err != nil {
		return domain.Session{}, err
	}
	if err := s.checkChoice(ctx); err != nil {
		return domain.Session{}, err
	}
	started := s.deps.Clock.Now()
	challenge, err := s.deps.Server.GetChallenge(ctx, public.DeviceSignKey)
	if err != nil {
		return domain.Session{}, err
	}
	signCtx, cancelSign := context.WithTimeout(ctx, hostCallTimeout)
	signature, err := s.deps.Identity.SignAsDevice(signCtx, challenge.Message)
	cancelSign()
	if err != nil {
		return domain.Session{}, err
	}
	current, err := s.deps.Server.SignIn(ctx, domain.Proof{
		ChallengeID: challenge.ID, DeviceSignKey: public.DeviceSignKey, Signature: signature, Chain: public.Chain,
	})
	if err != nil {
		return domain.Session{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.deletions != deletions {
		return domain.Session{}, fmt.Errorf("the cloud data was deleted during the sign-in: %w", domain.ErrUnauthenticated)
	}
	s.deletions = 0
	s.token = current.Token
	close(s.signedIn)
	s.signedIn = make(chan struct{})
	current.ExpiresAt = started.Add(current.ExpiresAt.Sub(getIssuedBy(challenge)))
	return current, nil
}

func (s *SignIn) checkChoice(ctx context.Context) error {
	if s.deps.Choice == nil {
		return nil
	}
	isChosen, err := s.deps.Choice.Execute(ctx)
	if err != nil {
		return err
	}
	if !isChosen {
		return domain.ErrSyncNotChosen
	}
	return nil
}

func getIssuedBy(challenge domain.Challenge) time.Time {
	return challenge.ExpiresAt.Add(time.Second - challengeLifetime)
}
