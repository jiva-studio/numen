// Package signin signs this device in at the account server under Numen Account with its identity and keeps the
// session.
package signin

import (
	"bytes"
	"context"
	"sync"
	"time"

	"github.com/jiva-studio/numen/plugins/account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/account/backend/ports"
)

const (
	// renewBeforeExpiry is how long before its end a session is renewed.
	renewBeforeExpiry = 60 * time.Second
	// challengeLifetime is how long the server gives a challenge; it writes the expiry rounded down to the second.
	challengeLifetime = 60 * time.Second
)

// Server is the sign-in service of the account server.
type Server interface {
	GetChallenge(ctx context.Context, deviceSignKey []byte) (session.Challenge, error)
	SignIn(ctx context.Context, proof session.Proof) (session.Session, error)
	GetAddress() string
}

// Deps are what the sign-in needs. Choices hold whether the person chose to use the server for the identity: it signs
// in only after the choice.
type Deps struct {
	Identity ports.Identity
	Server   Server
	Clock    ports.Clock
	Choices  ports.Choices
}

// SignIn keeps the session of this device. One sign-in runs at a time; a caller that waits for it uses the session it
// opened. It counts the lifetime of a session on the clock of this machine, from the latest moment the server could have
// issued the challenge, so a clock that differs from the server's does not shorten or stretch it.
type SignIn struct {
	deps    Deps
	turn    chan struct{}
	current held

	mu        sync.Mutex
	count     uint64
	watches   []watch
	isDeleted bool
}

// held is the session of this device and the server address, device and account it was opened for.
type held struct {
	session.Session
	address string
	device  []byte
	account string
}

type watch struct {
	after uint64
	done  chan struct{}
}

// New returns the sign-in over the dependencies.
func New(deps Deps) *SignIn {
	return &SignIn{
		deps: deps, turn: make(chan struct{}, 1), current: held{Session: session.Session{Token: "", ExpiresAt: time.Time{}}, address: "", device: nil, account: ""},
		mu: sync.Mutex{}, count: 0, watches: nil, isDeleted: false,
	}
}

// GetToken returns the token of the session, signing in first when there is none, it ends within a minute, it was
// opened at another server address than the setting holds now or by another identity than the device holds now. Before
// the person chose to use the server for the identity it signs in to nothing and returns session.ErrNotChosen.
func (s *SignIn) GetToken(ctx context.Context) (string, error) {
	if err := s.lock(ctx); err != nil {
		return "", err
	}
	defer s.unlock()
	public, err := s.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return "", err
	}
	if s.isUsable(public) {
		return s.current.Token, nil
	}
	return s.signIn(ctx, public)
}

// Refresh signs in again after a server refused the failed token. It returns at once when the session changed since and
// lasts a minute more.
func (s *SignIn) Refresh(ctx context.Context, failed string) error {
	if err := s.lock(ctx); err != nil {
		return err
	}
	defer s.unlock()
	public, err := s.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return err
	}
	if s.current.Token != failed && s.isUsable(public) {
		return nil
	}
	_, err = s.signIn(ctx, public)
	return err
}

// IsDeleted reports whether this device deleted the account since the last sign-in that succeeded.
func (s *SignIn) IsDeleted() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.isDeleted
}

// SetDeleted records that this device deleted the account.
func (s *SignIn) SetDeleted() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.isDeleted = true
}

// CountSignIns returns how many sign-ins succeeded so far.
func (s *SignIn) CountSignIns() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.count
}

// WatchSignIn returns a channel that closes once more than count sign-ins succeeded.
func (s *SignIn) WatchSignIn(count uint64) <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	done := make(chan struct{})
	if s.count > count {
		close(done)
		return done
	}
	s.watches = append(s.watches, watch{after: count, done: done})
	return done
}

func (s *SignIn) isUsable(public session.Identity) bool {
	return s.current.IsLive(s.deps.Clock.Now(), renewBeforeExpiry) && s.current.address == s.deps.Server.GetAddress() &&
		bytes.Equal(s.current.device, public.DeviceSignKey) && s.current.account == public.AccountFingerprint
}

func (s *SignIn) lock(ctx context.Context) error {
	select {
	case s.turn <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *SignIn) unlock() { <-s.turn }

func (s *SignIn) signIn(ctx context.Context, public session.Identity) (string, error) {
	s.current = held{Session: session.Session{Token: "", ExpiresAt: time.Time{}}, address: "", device: nil, account: ""}
	isChosen, err := s.deps.Choices.IsChosen(ctx, public.AccountFingerprint)
	if err != nil {
		return "", err
	}
	if !isChosen {
		return "", session.ErrNotChosen
	}
	address := s.deps.Server.GetAddress()
	started := s.deps.Clock.Now()
	challenge, err := s.deps.Server.GetChallenge(ctx, public.DeviceSignKey)
	if err != nil {
		return "", err
	}
	signature, err := s.deps.Identity.SignAsDevice(ctx, challenge.Message)
	if err != nil {
		return "", err
	}
	opened, err := s.deps.Server.SignIn(ctx, session.Proof{
		ChallengeID: challenge.ID, DeviceSignKey: public.DeviceSignKey, Signature: signature, Chain: public.Chain,
	})
	if err != nil {
		return "", err
	}
	issuedBy := challenge.ExpiresAt.Add(time.Second - challengeLifetime)
	s.current = held{
		Session: session.Session{Token: opened.Token, ExpiresAt: started.Add(opened.ExpiresAt.Sub(issuedBy))},
		address: address, device: public.DeviceSignKey, account: public.AccountFingerprint,
	}
	s.countSignIn()
	return s.current.Token, nil
}

func (s *SignIn) countSignIn() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.count++
	s.isDeleted = false
	kept := s.watches[:0]
	for _, one := range s.watches {
		if s.count > one.after {
			close(one.done)
			continue
		}
		kept = append(kept, one)
	}
	s.watches = kept
}
