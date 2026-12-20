package signin_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/usecase/signin"
)

// turnWait is how long a caller in these tests waits for the turn another caller holds.
const turnWait = 50 * time.Millisecond

var errServerDown = errors.New("the sign-in server is down")

// failingServer is the server of an hour sessions that fails the step a test names, and holds a challenge until
// released where a test asks it to.
type failingServer struct {
	*server
	mu           sync.Mutex
	challengeErr error
	signInErr    error
	challenges   int
	held         chan struct{}
	release      chan struct{}
}

func (s *failingServer) GetChallenge(ctx context.Context, key []byte) (session.Challenge, error) {
	s.mu.Lock()
	s.challenges++
	err, held, release := s.challengeErr, s.held, s.release
	s.mu.Unlock()
	if held != nil {
		held <- struct{}{}
		select {
		case <-release:
		case <-ctx.Done():
			return session.Challenge{}, ctx.Err()
		}
	}
	if err != nil {
		return session.Challenge{}, err
	}
	return s.server.GetChallenge(ctx, key)
}

func (s *failingServer) SignIn(ctx context.Context, proof session.Proof) (session.Session, error) {
	s.mu.Lock()
	err := s.signInErr
	s.mu.Unlock()
	if err != nil {
		return session.Session{}, err
	}
	return s.server.SignIn(ctx, proof)
}

func (s *failingServer) set(challengeErr, signInErr error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.challengeErr, s.signInErr = challengeErr, signInErr
}

func (s *failingServer) countChallenges() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.challenges
}

// signingIdentity is the identity of the host whose signature or reading fails where a test sets it.
type signingIdentity struct {
	*identity
	signErr error
}

func (i *signingIdentity) SignAsDevice(ctx context.Context, message []byte) ([]byte, error) {
	if i.signErr != nil {
		return nil, i.signErr
	}
	return i.identity.SignAsDevice(ctx, message)
}

func (i *signingIdentity) fail(err error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.err = err
}

type failureWorld struct {
	sessions *signin.SignIn
	clock    *clock
	server   *failingServer
	identity *signingIdentity
}

func newFailureWorld() failureWorld {
	machine := &clock{now: getStart()}
	remote := &failingServer{server: &server{clock: machine}}
	host := &signingIdentity{identity: newIdentity()}
	sessions := signin.New(signin.Deps{Identity: host, Server: remote, Clock: machine, Servers: newSettings()})
	return failureWorld{sessions: sessions, clock: machine, server: remote, identity: host}
}

func TestEveryCallReturnsTheDeadlineWhileAnotherHoldsTheTurnAndCallsNoServer(t *testing.T) {
	calls := map[string]func(context.Context, *signin.SignIn) error{
		"GetAccess": func(ctx context.Context, sessions *signin.SignIn) error {
			_, err := sessions.GetAccess(ctx)
			return err
		},
		"GetLiveAccess": func(ctx context.Context, sessions *signin.SignIn) error {
			_, err := sessions.GetLiveAccess(ctx)
			return err
		},
		"Refresh": func(ctx context.Context, sessions *signin.SignIn) error { return sessions.Refresh(ctx, "session-0") },
	}
	for name, call := range calls {
		w := newFailureWorld()
		w.server.held, w.server.release = make(chan struct{}, 2), make(chan struct{})
		first := make(chan error, 1)
		go func() {
			_, err := w.sessions.GetAccess(t.Context())
			first <- err
		}()
		<-w.server.held

		waiting, cancel := context.WithTimeout(t.Context(), turnWait)
		err := call(waiting, w.sessions)
		cancel()
		close(w.server.release)

		if !errors.Is(err, context.DeadlineExceeded) || w.server.countChallenges() != 1 {
			t.Errorf("%s: err = %v after %d challenges, want the deadline and the one challenge of the first caller", name, err, w.server.countChallenges())
		}
		if err := <-first; err != nil {
			t.Errorf("%s: the first caller got %v", name, err)
		}
	}
}

func TestASignInThatFailsAtAnyStepReturnsTheFailureAndNoToken(t *testing.T) {
	steps := map[string]func(w failureWorld){
		"the challenge": func(w failureWorld) { w.server.set(errServerDown, nil) },
		"the signature": func(w failureWorld) { w.identity.signErr = errServerDown },
		"the sign-in":   func(w failureWorld) { w.server.set(nil, errServerDown) },
	}
	for name, fail := range steps {
		w := newFailureWorld()
		fail(w)

		access, err := w.sessions.GetAccess(t.Context())

		if !errors.Is(err, errServerDown) || access.Token != "" {
			t.Errorf("%s: token %q, err = %v, want the failure and no token", name, access.Token, err)
		}
		if err := w.sessions.Refresh(t.Context(), ""); !errors.Is(err, errServerDown) {
			t.Errorf("%s: Refresh gave %v, want the failure", name, err)
		}
	}
}

func TestAFailedSignInDropsTheSessionItReplaces(t *testing.T) {
	w := newFailureWorld()
	failed := getToken(t, w.sessions)
	w.server.set(errServerDown, nil)

	if err := w.sessions.Refresh(t.Context(), failed); !errors.Is(err, errServerDown) {
		t.Fatalf("Refresh gave %v, want the failure", err)
	}
	live, err := getLiveAccessToken(t.Context(), w.sessions)

	if err != nil || live != "" {
		t.Errorf("live token %q, %v, want none after the failed sign-in", live, err)
	}
}

func TestAFailedReadOfTheIdentityDropsTheSessionAndIsReturned(t *testing.T) {
	w := newFailureWorld()
	getToken(t, w.sessions)
	w.identity.fail(errServerDown)

	_, liveErr := w.sessions.GetLiveAccess(t.Context())
	refreshErr := w.sessions.Refresh(t.Context(), "session-1")
	w.identity.fail(nil)
	live, err := getLiveAccessToken(t.Context(), w.sessions)

	if !errors.Is(liveErr, errServerDown) || !errors.Is(refreshErr, errServerDown) {
		t.Errorf("GetLiveAccess gave %v and Refresh %v, want the failure of the identity", liveErr, refreshErr)
	}
	if err != nil || live != "" {
		t.Errorf("live token %q, %v, want none once the identity failed", live, err)
	}
}

func TestRefreshOfAnotherTokenSignsInAgainOnceTheSessionEnded(t *testing.T) {
	w := newFailureWorld()
	getToken(t, w.sessions)
	w.clock.advance(time.Hour)

	if err := w.sessions.Refresh(t.Context(), "session-0"); err != nil {
		t.Fatal(err)
	}

	if live, err := getLiveAccessToken(t.Context(), w.sessions); err != nil || live != "session-2" || w.server.countSignIns() != 2 {
		t.Errorf("live token %q, %v after %d sign-ins, want session-2 after two", live, err, w.server.countSignIns())
	}
}
