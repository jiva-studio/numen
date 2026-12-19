// Package signin signs this device in for Numen Compute with its identity and keeps the session: Compute opens
// no session of its own and takes one of the sign-in server, made for this plugin.
package signin

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/ports"
)

const (
	// renewBeforeExpiry is how long before its end a session is renewed.
	renewBeforeExpiry = 60 * time.Second
	// challengeLifetime is how long the server gives a challenge; it writes the expiry rounded down to the second.
	challengeLifetime = 60 * time.Second
)

// Deps are what the sign-in needs.
type Deps struct {
	Identity ports.Identity
	Server   ports.SignInServer
	Clock    ports.Clock
	Servers  ports.Servers
}

// SignIn keeps the session of this device. One sign-in runs at a time; a caller that waits for it uses the session
// it opened. It counts the lifetime of a session on the clock of this machine, from the latest moment the server
// could have issued the challenge, so a clock that differs from the server's does not shorten or stretch it.
type SignIn struct {
	deps Deps
	turn chan struct{}

	current session.Session
	servers session.Addresses
}

// New returns the sign-in over the dependencies.
func New(deps Deps) *SignIn {
	return &SignIn{
		deps: deps, turn: make(chan struct{}, 1), current: session.Session{Token: "", ExpiresAt: time.Time{}},
		servers: session.Addresses{Server: "", SignInServer: ""},
	}
}

// GetToken returns the token of the session, signing in first when there is none, it ends within a minute or it was
// opened for other server addresses than the settings hold now: a session never goes to a server it was not
// opened for.
func (s *SignIn) GetToken(ctx context.Context) (string, error) {
	if err := s.lock(ctx); err != nil {
		return "", err
	}
	defer s.unlock()
	if s.isUsable() {
		return s.current.Token, nil
	}
	return s.signIn(ctx)
}

// GetLiveToken returns the token of the session while it lasts a minute more and was opened for the server addresses
// the settings hold now, and an empty token otherwise. It never signs in.
func (s *SignIn) GetLiveToken(ctx context.Context) (string, error) {
	if err := s.lock(ctx); err != nil {
		return "", err
	}
	defer s.unlock()
	if s.isUsable() {
		return s.current.Token, nil
	}
	return "", nil
}

// Refresh signs in again after a server refused the failed token. It returns at once when the session changed
// since and lasts a minute more.
func (s *SignIn) Refresh(ctx context.Context, failed string) error {
	if err := s.lock(ctx); err != nil {
		return err
	}
	defer s.unlock()
	if s.current.Token != failed && s.isUsable() {
		return nil
	}
	_, err := s.signIn(ctx)
	return err
}

func (s *SignIn) isUsable() bool {
	return s.current.IsLive(s.deps.Clock.Now(), renewBeforeExpiry) && s.servers == s.deps.Servers.GetAddresses()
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

func (s *SignIn) signIn(ctx context.Context) (string, error) {
	s.current = session.Session{Token: "", ExpiresAt: time.Time{}}
	addresses := s.deps.Servers.GetAddresses()
	public, err := s.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return "", err
	}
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
	s.current = session.Session{Token: opened.Token, ExpiresAt: started.Add(opened.ExpiresAt.Sub(issuedBy))}
	s.servers = addresses
	return s.current.Token, nil
}
