package signin_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/usecase/signin"
)

func getStart() time.Time { return time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC) }

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type identity struct{ err error }

func getDeviceKey() []byte { return bytes.Repeat([]byte{7}, 32) }

func (i identity) GetPublicIdentity(context.Context) (session.Identity, error) {
	return session.Identity{DeviceSignKey: getDeviceKey(), Chain: []byte("chain")}, i.err
}

func (identity) SignAsDevice(_ context.Context, message []byte) ([]byte, error) {
	return append([]byte("signed:"), message...), nil
}

// server opens sessions of an hour on its own clock, which runs skew ahead of the clock of the device.
type server struct {
	clock *clock
	skew  time.Duration

	mu      sync.Mutex
	signIns int
	proofs  []session.Proof
}

func (s *server) GetChallenge(context.Context, []byte) (session.Challenge, error) {
	return session.Challenge{ID: []byte("challenge"), Message: []byte("sign me"), ExpiresAt: s.clock.Now().Add(s.skew + time.Minute)}, nil
}

func (s *server) SignIn(_ context.Context, proof session.Proof) (session.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.signIns++
	s.proofs = append(s.proofs, proof)
	return session.Session{Token: fmt.Sprintf("session-%d", s.signIns), ExpiresAt: s.clock.Now().Add(s.skew + time.Hour)}, nil
}

func (s *server) countSignIns() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.signIns
}

// settings hold the server addresses until a test changes them.
type settings struct{ addresses session.Addresses }

func (s *settings) GetAddresses() session.Addresses { return s.addresses }

func newSettings() *settings {
	return &settings{addresses: session.Addresses{Server: "https://compute.example.org", SignInServer: "https://account.example.org"}}
}

func newSignIn(skew time.Duration) (*signin.SignIn, *clock, *server) {
	return newSignInWithSettings(skew, newSettings())
}

func newSignInWithSettings(skew time.Duration, servers *settings) (*signin.SignIn, *clock, *server) {
	machine := &clock{now: getStart()}
	remote := &server{clock: machine, skew: skew}
	return signin.New(signin.Deps{Identity: identity{}, Server: remote, Clock: machine, Servers: servers}), machine, remote
}

func getToken(t *testing.T, sessions *signin.SignIn) string {
	t.Helper()
	token, err := sessions.GetToken(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestGetTokenSignsInOnceWithTheSignedChallengeAndKeepsTheSession(t *testing.T) {
	sessions, _, remote := newSignIn(0)

	first, err := sessions.GetToken(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	second, err := sessions.GetToken(t.Context())

	if err != nil || first != "session-1" || second != "session-1" || remote.countSignIns() != 1 {
		t.Errorf("tokens %q and %q, %v, after %d sign-ins, want session-1 twice after one", first, second, err, remote.countSignIns())
	}
	proof := remote.proofs[0]
	if string(proof.Signature) != "signed:sign me" || !bytes.Equal(proof.DeviceSignKey, getDeviceKey()) || string(proof.Chain) != "chain" {
		t.Errorf("proof = %+v, want the signed message, the key and the chain", proof)
	}
}

func TestGetTokenRenewsTheSessionAMinuteBeforeItEnds(t *testing.T) {
	for name, skew := range map[string]time.Duration{"same clocks": 0, "server an hour ahead": time.Hour, "server ten minutes behind": -10 * time.Minute} {
		t.Run(name, func(t *testing.T) {
			sessions, machine, _ := newSignIn(skew)
			if _, err := sessions.GetToken(t.Context()); err != nil {
				t.Fatal(err)
			}

			// The session counts from the latest moment the server could have issued the challenge, a second after
			// the device asked: it ends 59:59 after the sign-in on the clock of the device.
			machine.advance(time.Hour - time.Minute - 2*time.Second)
			kept := getToken(t, sessions)
			machine.advance(time.Second)
			renewed, err := sessions.GetToken(t.Context())

			if kept != "session-1" || renewed != "session-2" || err != nil {
				t.Errorf("tokens %q then %q, %v, want session-1 until a minute before the end, then session-2", kept, renewed, err)
			}
		})
	}
}

func TestRefreshSignsInAgainAfterTheFailedTokenOnly(t *testing.T) {
	sessions, _, remote := newSignIn(0)
	failed := getToken(t, sessions)

	if err := sessions.Refresh(t.Context(), failed); err != nil {
		t.Fatal(err)
	}
	if err := sessions.Refresh(t.Context(), failed); err != nil {
		t.Fatal(err)
	}
	token := getToken(t, sessions)

	if token != "session-2" || remote.countSignIns() != 2 {
		t.Errorf("token %q after %d sign-ins, want session-2 after two: a second refresh of the same token signs in no more", token, remote.countSignIns())
	}
}

func TestASignInWithoutIdentityReturnsErrNoIdentityAndKeepsNoSession(t *testing.T) {
	machine := &clock{now: getStart()}
	remote := &server{clock: machine}
	sessions := signin.New(signin.Deps{Identity: identity{err: session.ErrNoIdentity}, Server: remote, Clock: machine, Servers: newSettings()})

	token, err := sessions.GetToken(t.Context())

	if !errors.Is(err, session.ErrNoIdentity) || token != "" || remote.countSignIns() != 0 {
		t.Errorf("token %q, %v, %d sign-ins; want ErrNoIdentity and no call of the server", token, err, remote.countSignIns())
	}
}

func TestCallersOfTheSameMomentShareOneSignIn(t *testing.T) {
	sessions, _, remote := newSignIn(0)
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			if _, err := sessions.GetToken(t.Context()); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()

	if remote.countSignIns() != 1 {
		t.Errorf("%d sign-ins, want one", remote.countSignIns())
	}
}

func TestASessionIsNotUsedForServerAddressesItWasNotOpenedFor(t *testing.T) {
	for name, changed := range map[string]session.Addresses{
		"another Compute server": {Server: "https://elsewhere.example.org", SignInServer: "https://account.example.org"},
		"another sign-in server": {Server: "https://compute.example.org", SignInServer: "https://elsewhere.example.org"},
	} {
		t.Run(name, func(t *testing.T) {
			servers := newSettings()
			sessions, _, remote := newSignInWithSettings(0, servers)
			first := getToken(t, sessions)

			servers.addresses = changed
			second := getToken(t, sessions)

			if first != "session-1" || second != "session-2" || remote.countSignIns() != 2 {
				t.Errorf("tokens %q then %q after %d sign-ins, want a new sign-in for the new addresses", first, second, remote.countSignIns())
			}
		})
	}
}

func TestGetLiveTokenReturnsNoTokenAndSignsNotInWithoutASession(t *testing.T) {
	sessions, _, remote := newSignIn(0)

	token, err := sessions.GetLiveToken(t.Context())

	if err != nil || token != "" || remote.countSignIns() != 0 {
		t.Errorf("token %q, %v after %d sign-ins, want no token and no sign-in", token, err, remote.countSignIns())
	}
}

func TestGetLiveTokenReturnsTheTokenOfTheLiveSessionUntilItEnds(t *testing.T) {
	sessions, machine, remote := newSignIn(0)
	opened := getToken(t, sessions)

	live, err := sessions.GetLiveToken(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	machine.advance(time.Hour)
	ended, err := sessions.GetLiveToken(t.Context())

	if live != opened || ended != "" || err != nil || remote.countSignIns() != 1 {
		t.Errorf("tokens %q then %q, %v after %d sign-ins, want %q while it lives, then none and no new sign-in", live, ended, err, remote.countSignIns(), opened)
	}
}

func TestGetLiveTokenReturnsNoTokenForServerAddressesTheSessionWasNotOpenedFor(t *testing.T) {
	servers := newSettings()
	sessions, _, _ := newSignInWithSettings(0, servers)
	getToken(t, sessions)

	servers.addresses = session.Addresses{Server: "https://elsewhere.example.org", SignInServer: "https://account.example.org"}
	token, err := sessions.GetLiveToken(t.Context())

	if err != nil || token != "" {
		t.Errorf("token %q, %v, want none for other addresses", token, err)
	}
}
