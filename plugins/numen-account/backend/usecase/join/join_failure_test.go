package join_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/join"
)

// brokenRestore is a restore whose state cannot be read or whose recovery key cannot sign.
type brokenRestore struct {
	restore
	readErr error
	signErr error
}

func (r *brokenRestore) GetPendingRestore(ctx context.Context) (session.PendingRestore, error) {
	if r.readErr != nil {
		return session.PendingRestore{}, r.readErr
	}
	return r.restore.GetPendingRestore(ctx)
}

func (r *brokenRestore) SignAsRecovery(ctx context.Context, message []byte) ([]byte, error) {
	if r.signErr != nil {
		return nil, r.signErr
	}
	return r.restore.SignAsRecovery(ctx, message)
}

// failingServer gives a challenge and rejects to read the chain.
type failingServer struct {
	server
	readErr error
}

func (s *failingServer) GetAccountChainByRoot(context.Context, []byte, []byte, []byte) (session.AccountChain, error) {
	return session.AccountChain{Chain: []byte("chain"), IsFound: true}, s.readErr
}

func TestJoin_ReturnsWhatStopsTheRestoreAndKeepsItPending(t *testing.T) {
	t.Parallel()
	locked := errors.New("the keychain is locked")
	rejected := errors.New("the signature does not verify")
	full := errors.New("the disk is full")
	for name, one := range map[string]struct {
		restore *brokenRestore
		server  join.Server
		want    error
	}{
		"a restore that cannot be read":  {restore: &brokenRestore{restore: restore{isPending: true}, readErr: locked}, server: &server{}, want: locked},
		"a key that cannot sign":         {restore: &brokenRestore{restore: restore{isPending: true}, signErr: locked}, server: &server{isFound: true}, want: locked},
		"a chain the server rejects":     {restore: &brokenRestore{restore: restore{isPending: true}}, server: &failingServer{readErr: rejected}, want: rejected},
		"a restore that cannot complete": {restore: &brokenRestore{restore: restore{isPending: true, completeErr: full}}, server: &server{isFound: true}, want: full},
	} {
		woken := 0

		isJoined, err := join.NewJoin(join.Deps{Identity: one.restore, Server: one.server, Wake: func() { woken++ }}).Execute(t.Context())

		if !errors.Is(err, one.want) || isJoined || woken != 0 {
			t.Errorf("%s: Execute = %v, %v, woken %d times; want %v, no join and no wake", name, isJoined, err, woken, one.want)
		}
		if name != "a restore that cannot complete" && one.restore.isCompleted {
			t.Errorf("%s: the restore was completed, want it kept", name)
		}
	}
}

// watchClock records the waits of a watch and ends it at the second.
type watchClock struct{ waits []time.Duration }

func (*watchClock) Now() time.Time { return time.Time{} }

func (c *watchClock) Wait(_ context.Context, d time.Duration) error {
	c.waits = append(c.waits, d)
	if len(c.waits) == 2 {
		return context.Canceled
	}
	return nil
}

func TestWatch_LooksForARestoreEveryFifteenSeconds(t *testing.T) {
	t.Parallel()
	clock := &watchClock{}

	err := join.NewWatch(join.NewJoin(join.Deps{Identity: &restore{}, Server: &server{}}), clock).Execute(t.Context())

	if !errors.Is(err, context.Canceled) || len(clock.waits) != 2 || clock.waits[0] != 15*time.Second || clock.waits[1] != 15*time.Second {
		t.Errorf("Execute = %v after the waits %v, want two waits of 15s", err, clock.waits)
	}
}

var errClockStopped = errors.New("the clock of the test stopped")

// stoppingClock records the waits of a watch and ends it with errClockStopped at the second, even after its context ended.
type stoppingClock struct{ waits int }

func (*stoppingClock) Now() time.Time { return time.Time{} }

func (c *stoppingClock) Wait(context.Context, time.Duration) error {
	c.waits++
	if c.waits == 2 {
		return errClockStopped
	}
	return nil
}

// cancelingServer ends the context of the watch while it answers the challenge.
type cancelingServer struct {
	server
	cancel context.CancelFunc
	err    error
}

func (s *cancelingServer) GetChainReadChallenge(context.Context, []byte) (session.Challenge, error) {
	s.cancel()
	return session.Challenge{ID: []byte("challenge"), Message: []byte("read-chain")}, s.err
}

func TestWatch_LooksAgainAfterARestoreThatCannotBeCompletedNow(t *testing.T) {
	t.Parallel()
	clock := &stoppingClock{}
	watch := join.NewWatch(join.NewJoin(join.Deps{Identity: &restore{isPending: true}, Server: &server{err: session.ErrUnreachable}}), clock)

	if err := watch.Execute(t.Context()); !errors.Is(err, errClockStopped) || clock.waits != 2 {
		t.Errorf("Execute = %v after %d waits, want the watch to go on until the clock stops", err, clock.waits)
	}
}

func TestWatch_EndsWithTheContextWhenTheJoinFailsAfterTheContextEnded(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	clock := &stoppingClock{waits: 1}
	remote := &cancelingServer{cancel: cancel, err: session.ErrUnreachable}

	if err := join.NewWatch(join.NewJoin(join.Deps{Identity: &restore{isPending: true}, Server: remote}), clock).Execute(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("Execute = %v, want the end of the context", err)
	}
}

func TestWatch_WaitsAfterAJoinThatSucceededAsTheContextEnded(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	clock := &stoppingClock{waits: 1}
	remote := &cancelingServer{cancel: cancel}

	if err := join.NewWatch(join.NewJoin(join.Deps{Identity: &restore{isPending: true}, Server: remote}), clock).Execute(ctx); !errors.Is(err, errClockStopped) {
		t.Errorf("Execute = %v, want the error of the wait that follows the join", err)
	}
}

func TestWatch_AsksTheServerNoMoreOnceTheHostRefusedTheChain(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	clock := &stoppingClock{}
	remote := &server{chain: []byte("older chain"), isFound: true}
	watch := join.NewWatch(join.NewJoin(join.Deps{Identity: &restore{isPending: true, completeErr: session.ErrInvalidChain}, Server: remote}), clock)

	err := watch.Execute(ctx)

	if !errors.Is(err, context.DeadlineExceeded) || remote.challenges != 1 || clock.waits != 0 {
		t.Errorf("Execute = %v after %d challenges and %d waits, want one challenge and no wait until the context ended", err, remote.challenges, clock.waits)
	}
}
