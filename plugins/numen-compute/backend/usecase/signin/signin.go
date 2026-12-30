// Package signin signs this device in for Numen Compute with its identity and keeps the session: Compute opens
// no session of its own and takes one of the sign-in server, made for this plugin.
package signin

import (
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/ports"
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
// could have issued the challenge, so a clock that differs from the server's does not shorten or stretch it. A session
// is kept with the account it was opened for and used only while the identity of this device belongs to that account.
type SignIn struct {
	deps Deps
	turn chan struct{}

	current session.Session
	servers session.Addresses
	account string
}

// New returns the sign-in over the dependencies.
func New(deps Deps) *SignIn {
	return &SignIn{
		deps: deps, turn: make(chan struct{}, 1), current: session.Session{Token: "", ExpiresAt: time.Time{}},
		servers: session.Addresses{Server: "", SignInServer: ""}, account: "",
	}
}

// GetAccess returns the token of the session with the server addresses it was opened for, read in the same turn, so a
// caller sends the token to those addresses even when the settings change after. It signs in first when there is no
// session, it ends within a minute, it was opened for other server addresses than the settings hold now or for another
// identity than the one of this device: a session never goes to a server it was not opened for and never counts on
// another account. Where the device holds no identity, the host creates one first. An account that was deleted stays deleted: the
// sign-in gets session.ErrUnauthenticated.
func (s *SignIn) GetAccess(ctx context.Context) (session.Access, error) {
	return s.getAccessFor(ctx, s.deps.Identity.GetOrCreateIdentity, false)
}

// GetAccessForPerson returns what GetAccess does for a request the person made just now, such as a message to the chat: its
// sign-in opens an account again that was deleted.
func (s *SignIn) GetAccessForPerson(ctx context.Context) (session.Access, error) {
	return s.getAccessFor(ctx, s.deps.Identity.GetOrCreateIdentity, true)
}

// GetExistingAccess returns what GetAccess does for the identity this device holds, and session.ErrNoIdentity where it
// holds none: it creates no identity.
func (s *SignIn) GetExistingAccess(ctx context.Context) (session.Access, error) {
	return s.getAccessFor(ctx, s.deps.Identity.GetPublicIdentity, false)
}

func (s *SignIn) getAccessFor(ctx context.Context, read func(context.Context) (session.Identity, error), isReopening bool) (session.Access, error) {
	if err := s.lock(ctx); err != nil {
		return session.Access{}, err
	}
	defer s.unlock()
	public, err := s.readIdentity(ctx, read)
	if err != nil {
		return session.Access{}, err
	}
	if !s.isUsable(public.AccountFingerprint) {
		if err := s.signIn(ctx, public, isReopening); err != nil {
			return session.Access{}, err
		}
	}
	return session.Access{Token: s.current.Token, Addresses: s.servers}, nil
}

// GetLiveAccess returns the token of the session with the server addresses it was opened for while it lasts a minute
// more and was opened for the server addresses the settings hold now and for the identity of this device, and an empty
// token with the server addresses the settings hold now otherwise. It never signs in and creates no identity.
func (s *SignIn) GetLiveAccess(ctx context.Context) (session.Access, error) {
	if err := s.lock(ctx); err != nil {
		return session.Access{}, err
	}
	defer s.unlock()
	none := session.Access{Token: "", Addresses: s.deps.Servers.GetAddresses()}
	public, err := s.readIdentity(ctx, s.deps.Identity.GetPublicIdentity)
	if errors.Is(err, session.ErrNoIdentity) {
		return none, nil
	}
	if err != nil {
		return session.Access{}, err
	}
	if s.isUsable(public.AccountFingerprint) {
		return session.Access{Token: s.current.Token, Addresses: s.servers}, nil
	}
	return none, nil
}

// Refresh signs in again after a server refused the failed token. It returns at once when the session changed
// since and lasts a minute more. It opens no deleted account again, whoever made the request: a session is also refused because the account
// was deleted while the request ran.
func (s *SignIn) Refresh(ctx context.Context, failed string) error {
	if err := s.lock(ctx); err != nil {
		return err
	}
	defer s.unlock()
	public, err := s.readIdentity(ctx, s.deps.Identity.GetPublicIdentity)
	if err != nil {
		return err
	}
	if s.current.Token != failed && s.isUsable(public.AccountFingerprint) {
		return nil
	}
	return s.signIn(ctx, public, false)
}

func (s *SignIn) readIdentity(ctx context.Context, read func(context.Context) (session.Identity, error)) (session.Identity, error) {
	public, err := read(ctx)
	if err != nil {
		s.current = session.Session{Token: "", ExpiresAt: time.Time{}}
		return session.Identity{}, err
	}
	return public, nil
}

func (s *SignIn) isUsable(account string) bool {
	return s.current.IsLive(s.deps.Clock.Now(), renewBeforeExpiry) && s.servers == s.deps.Servers.GetAddresses() && s.account == account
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

func (s *SignIn) signIn(ctx context.Context, public session.Identity, isReopening bool) error {
	s.current = session.Session{Token: "", ExpiresAt: time.Time{}}
	addresses := s.deps.Servers.GetAddresses()
	started := s.deps.Clock.Now()
	challenge, err := s.deps.Server.GetChallenge(ctx, public.DeviceSignKey)
	if err != nil {
		return err
	}
	signature, err := s.deps.Identity.SignAsDevice(ctx, challenge.Message)
	if err != nil {
		return err
	}
	opened, err := s.deps.Server.SignIn(ctx, session.Proof{
		ChallengeID: challenge.ID, DeviceSignKey: public.DeviceSignKey, Signature: signature, Chain: public.Chain,
		IsReopening: isReopening,
	})
	if err != nil {
		return err
	}
	issuedBy := challenge.ExpiresAt.Add(time.Second - challengeLifetime)
	s.current = session.Session{Token: opened.Token, ExpiresAt: started.Add(opened.ExpiresAt.Sub(issuedBy))}
	s.servers = addresses
	s.account = public.AccountFingerprint
	return nil
}
