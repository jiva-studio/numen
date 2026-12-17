package signin_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"

	domain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/session/signin"
)

// slowIdentity is the identity of a host that answers once the test lets it.
type slowIdentity struct {
	asked   chan struct{}
	release chan struct{}
}

func (i slowIdentity) GetPublicIdentity(ctx context.Context) (domain.Identity, error) {
	i.asked <- struct{}{}
	select {
	case <-i.release:
	case <-ctx.Done():
		return domain.Identity{}, ctx.Err()
	}
	return identity{}.GetPublicIdentity(ctx)
}

func (i slowIdentity) SignAsDevice(ctx context.Context, message []byte) ([]byte, error) {
	return identity{}.SignAsDevice(ctx, message)
}

type countingServer struct{ challenges atomic.Int32 }

func (s *countingServer) GetChallenge(context.Context, []byte) (domain.Challenge, error) {
	s.challenges.Add(1)
	return domain.Challenge{}, domain.ErrUnreachable
}

func (s *countingServer) SignIn(context.Context, domain.Proof) (domain.Session, error) {
	return domain.Session{}, domain.ErrUnreachable
}

func TestSignIn_AsksTheServerNothingOnceEveryCallerLeft(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		asked := &countingServer{}
		host := slowIdentity{asked: make(chan struct{}, 1), release: make(chan struct{})}
		use := signin.NewSignIn(signin.Deps{Identity: host, Server: asked, Clock: wallClock{}, Chains: nil, Choice: nil})
		ctx, leave := context.WithCancel(t.Context())
		ended := make(chan error, 1)
		go func() { _, err := use.Execute(ctx); ended <- err }()
		<-host.asked

		leave()
		if err := <-ended; !errors.Is(err, context.Canceled) {
			t.Fatalf("Execute = %v, want context.Canceled", err)
		}
		close(host.release)
		synctest.Wait()

		if got := asked.challenges.Load(); got != 0 {
			t.Errorf("the server was asked for %d challenges after every caller left, want none", got)
		}
	})
}

func TestSignIn_GoesOnForTheCallerThatStillWaits(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		asked := &server{}
		host := slowIdentity{asked: make(chan struct{}, 1), release: make(chan struct{})}
		use := signin.NewSignIn(signin.Deps{Identity: host, Server: asked, Clock: wallClock{}, Chains: nil, Choice: nil})
		ctx, leave := context.WithCancel(t.Context())
		left := make(chan error, 1)
		go func() { _, err := use.Execute(ctx); left <- err }()
		<-host.asked
		stays := make(chan error, 1)
		go func() { _, err := use.Execute(t.Context()); stays <- err }()
		synctest.Wait()

		leave()
		if err := <-left; !errors.Is(err, context.Canceled) {
			t.Errorf("the caller that left got %v, want context.Canceled", err)
		}
		close(host.release)

		if err := <-stays; err != nil {
			t.Errorf("the caller that stayed got %v, want the session", err)
		}
	})
}

// stoppingIdentity is the identity of a host that answers a cancelled call only when the test releases it.
type stoppingIdentity struct {
	asked   chan struct{}
	release chan struct{}
}

func (i stoppingIdentity) GetPublicIdentity(ctx context.Context) (domain.Identity, error) {
	i.asked <- struct{}{}
	<-ctx.Done()
	<-i.release
	return domain.Identity{}, ctx.Err()
}

func (i stoppingIdentity) SignAsDevice(ctx context.Context, message []byte) ([]byte, error) {
	return identity{}.SignAsDevice(ctx, message)
}

func TestSignIn_ReturnsToTheLastCallerOnceTheSignInStopped(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		host := stoppingIdentity{asked: make(chan struct{}, 1), release: make(chan struct{})}
		use := signin.NewSignIn(signin.Deps{Identity: host, Server: &countingServer{}, Clock: wallClock{}, Chains: nil, Choice: nil})
		ctx, leave := context.WithCancel(t.Context())
		ended := make(chan error, 1)
		go func() { _, err := use.Execute(ctx); ended <- err }()
		<-host.asked

		leave()
		synctest.Wait()
		select {
		case err := <-ended:
			t.Fatalf("Execute = %v while the sign-in still ran, want it to wait for the sign-in to stop", err)
		default:
		}
		close(host.release)

		if err := <-ended; !errors.Is(err, context.Canceled) {
			t.Errorf("Execute = %v, want context.Canceled", err)
		}
	})
}
