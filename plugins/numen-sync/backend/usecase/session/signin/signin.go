// Package signin signs this device in to the sync server with its identity and keeps the token of the session.
package signin

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"time"

	domain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

const (
	hostCallTimeout   = 30 * time.Second
	signInTimeout     = 2 * time.Minute
	challengeLifetime = 60 * time.Second
	// chainReadInterval and maxChainReads bound the wait for a restored identity to join the chain of its account. They
	// outlast one retry of the join, which Numen Account makes every fifteen seconds.
	chainReadInterval = 500 * time.Millisecond
	maxChainReads     = 40
)

var errSameChain = errors.New("the identity of this device did not join the chain of its account")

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
// succeeded. A sign-in that ran while the account was dropped keeps no token and signs in again. Where the server holds a
// chain the core cannot take, as before a restored identity joined its account, it waits for the core to have another chain
// and signs in with that one.
type SignIn struct {
	deps Deps

	mu      sync.Mutex
	state   domain.TokenState
	signIns *Count
	running sessionCall
}

// NewSignIn returns the sign-in over the dependencies.
func NewSignIn(deps Deps) *SignIn {
	return &SignIn{deps: deps, mu: sync.Mutex{}, state: domain.TokenState{}, signIns: NewCount(), running: nil}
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
	return current.wait(ctx)
}

func isChosenSince(ctx context.Context, s *SignIn, err error) bool {
	return errors.Is(err, domain.ErrSyncNotChosen) && checkChoice(ctx, s.deps.Choice) == nil
}

// Refresh signs in again after a call that sent the failed token was refused, as Execute does. It returns at once when the
// session changed since.
func (s *SignIn) Refresh(ctx context.Context, failed string) error {
	s.mu.Lock()
	if token := s.state.GetToken(); token != "" && token != failed {
		s.mu.Unlock()
		return nil
	}
	current := s.getSignIn(ctx)
	s.mu.Unlock()
	_, err := current.wait(ctx)
	if isChosenSince(ctx, s, err) {
		_, err = s.join(ctx)
	}
	return err
}

func (s *SignIn) getSignIn(ctx context.Context) sessionCall {
	if s.running == nil || !s.running.join() {
		s.running = startFlight(ctx, s.run)
		s.running.join()
	}
	return s.running
}

func (s *SignIn) run(ctx context.Context) (domain.Session, error) {
	ctx, cancel := context.WithTimeout(ctx, signInTimeout)
	defer cancel()
	current, err := s.open(ctx)
	if errors.Is(err, domain.ErrAccountDropped) {
		return s.open(ctx)
	}
	return current, err
}

// DropAccount drops the token of the session, for an identity that is gone or belongs to another account.
func (s *SignIn) DropAccount() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.DropAccount()
}

// GetSignIns returns the count the watch of changes waits on after the server refuses its open for want of a session.
func (s *SignIn) GetSignIns() *Count {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.signIns
}

// GetToken returns the token of the session, empty before the first sign-in.
func (s *SignIn) GetToken() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.GetToken()
}

func (s *SignIn) open(ctx context.Context) (domain.Session, error) {
	current, presented, err := s.signInOnce(ctx)
	stale, isStale := errors.AsType[domain.ChainStaleError](err)
	if !isStale || s.deps.Chains == nil {
		return current, err
	}
	if err := s.deps.Chains.AdoptChain(ctx, stale.Head); err != nil {
		if waitErr := s.waitForOtherChain(ctx, presented); waitErr != nil {
			return domain.Session{}, errors.Join(err, waitErr)
		}
	}
	current, _, err = s.signInOnce(ctx)
	return current, err
}

func (s *SignIn) waitForOtherChain(ctx context.Context, presented []byte) error {
	for range maxChainReads {
		public, err := s.readIdentity(ctx)
		if err != nil {
			return err
		}
		if !bytes.Equal(public.Chain, presented) {
			return nil
		}
		if err := s.deps.Clock.Wait(ctx, chainReadInterval); err != nil {
			return err
		}
	}
	return errSameChain
}

func (s *SignIn) readIdentity(ctx context.Context) (domain.Identity, error) {
	ctx, cancel := context.WithTimeout(ctx, hostCallTimeout)
	defer cancel()
	return s.deps.Identity.GetPublicIdentity(ctx)
}

func (s *SignIn) signInOnce(ctx context.Context) (current domain.Session, presented []byte, err error) {
	s.mu.Lock()
	initial := s.state
	s.mu.Unlock()
	public, err := s.readIdentity(ctx)
	if err != nil {
		return domain.Session{}, nil, err
	}
	current, err = s.signInAs(ctx, public, initial)
	return current, public.Chain, err
}

func (s *SignIn) signInAs(ctx context.Context, public domain.Identity, initial domain.TokenState) (domain.Session, error) {
	if err := checkChoice(ctx, s.deps.Choice); err != nil {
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
	if err := s.state.SetToken(initial, current.Token); err != nil {
		return domain.Session{}, err
	}
	s.signIns.AddSignIn()
	current.ExpiresAt = started.Add(current.ExpiresAt.Sub(getIssuedBy(challenge)))
	return current, nil
}

func checkChoice(ctx context.Context, choice Choice) error {
	if choice == nil {
		return nil
	}
	isChosen, err := choice.Execute(ctx)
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
