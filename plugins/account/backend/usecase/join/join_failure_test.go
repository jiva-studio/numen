package join_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/account/backend/usecase/join"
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

// refusingServer gives a challenge and refuses to read the chain.
type refusingServer struct {
	server
	readErr error
}

func (s *refusingServer) GetAccountChainByRoot(context.Context, []byte, []byte, []byte) ([]byte, bool, error) {
	return []byte("chain"), true, s.readErr
}

func TestJoin_ReturnsWhatStopsTheRestoreAndKeepsItPending(t *testing.T) {
	t.Parallel()
	locked := errors.New("the keychain is locked")
	refused := errors.New("the signature does not verify")
	full := errors.New("the disk is full")
	for name, one := range map[string]struct {
		restore *brokenRestore
		server  join.Server
		want    error
	}{
		"a restore that cannot be read":  {restore: &brokenRestore{restore: restore{isPending: true}, readErr: locked}, server: &server{}, want: locked},
		"a key that cannot sign":         {restore: &brokenRestore{restore: restore{isPending: true}, signErr: locked}, server: &server{isFound: true}, want: locked},
		"a chain the server refuses":     {restore: &brokenRestore{restore: restore{isPending: true}}, server: &refusingServer{readErr: refused}, want: refused},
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
