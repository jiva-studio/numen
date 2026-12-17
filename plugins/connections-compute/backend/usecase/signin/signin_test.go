package signin_test

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/usecase/signin"
)

var start = time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)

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

var deviceKey = bytes.Repeat([]byte{7}, 32)

func (i identity) GetPublicIdentity(context.Context) (session.Identity, error) {
	return session.Identity{DeviceSignKey: deviceKey, Chain: []byte("chain")}, i.err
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
	return session.Session{Token: "session-" + string(rune('0'+s.signIns)), ExpiresAt: s.clock.Now().Add(s.skew + time.Hour)}, nil
}

func (s *server) countSignIns() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.signIns
}

func newSignIn(skew time.Duration) (*signin.SignIn, *clock, *server) {
	machine := &clock{now: start}
	remote := &server{clock: machine, skew: skew}
	return signin.New(signin.Deps{Identity: identity{}, Server: remote, Clock: machine}), machine, remote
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
	if string(proof.Signature) != "signed:sign me" || !bytes.Equal(proof.DeviceSignKey, deviceKey) || string(proof.Chain) != "chain" {
		t.Errorf("proof = %+v, want the signed message, the key and the chain", proof)
	}
}

func TestGetTokenRenewsTheSessionAMinuteBeforeItEnds(t *testing.T) {
	for name, skew := range map[string]time.Duration{"same clocks": 0, "server an hour ahead": time.Hour, "server ten minutes behind": -10 * time.Minute} {
		t.Run(name, func(t *testing.T) {
			sessions, machine, remote := newSignIn(skew)
			if _, err := sessions.GetToken(t.Context()); err != nil {
				t.Fatal(err)
			}

			// The session counts from the latest moment the server could have issued the challenge, a second after
			// the device asked: it ends 59:59 after the sign-in on the clock of the device.
			machine.advance(time.Hour - time.Minute - 2*time.Second)
			kept, _ := sessions.GetToken(t.Context())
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
	failed, _ := sessions.GetToken(t.Context())

	if err := sessions.Refresh(t.Context(), failed); err != nil {
		t.Fatal(err)
	}
	if err := sessions.Refresh(t.Context(), failed); err != nil {
		t.Fatal(err)
	}
	token, _ := sessions.GetToken(t.Context())

	if token != "session-2" || remote.countSignIns() != 2 {
		t.Errorf("token %q after %d sign-ins, want session-2 after two: a second refresh of the same token signs in no more", token, remote.countSignIns())
	}
}

func TestASignInWithoutIdentityReturnsErrNoIdentityAndKeepsNoSession(t *testing.T) {
	machine := &clock{now: start}
	remote := &server{clock: machine}
	sessions := signin.New(signin.Deps{Identity: identity{err: session.ErrNoIdentity}, Server: remote, Clock: machine})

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
