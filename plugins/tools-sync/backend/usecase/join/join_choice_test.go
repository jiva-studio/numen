package join_test

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/join"
)

// pendingRestore is the host with the restore of recovery words that waits for the chain of its account.
type pendingRestore struct{ completed [][]byte }

func (*pendingRestore) GetPendingRestore(context.Context) (session.PendingRestore, error) {
	return session.PendingRestore{IsPending: true, RootSignKey: []byte("root"), DeviceSignKey: []byte("device")}, nil
}

func (*pendingRestore) SignAsRecovery(_ context.Context, message []byte) ([]byte, error) {
	return append([]byte("sig:"), message...), nil
}

func (p *pendingRestore) CompleteRestore(_ context.Context, chain []byte) error {
	p.completed = append(p.completed, chain)
	return nil
}

// knownRoots is the sync server, which has the chain of an account or none.
type knownRoots struct{ chain []byte }

func (knownRoots) GetChainReadChallenge(context.Context, []byte) (session.Challenge, error) {
	return session.Challenge{ID: []byte("id"), Message: []byte("message")}, nil
}

func (s knownRoots) GetAccountChainByRoot(context.Context, []byte, []byte, []byte) ([]byte, bool, error) {
	return s.chain, s.chain != nil, nil
}

// chooser records the choice of Numen Sync, and whether the restore was complete when it did.
type chooser struct {
	restore         *pendingRestore
	calls           int
	completedBefore int
}

func (c *chooser) Execute(context.Context) error {
	c.calls++
	c.completedBefore = len(c.restore.completed)
	return nil
}

func TestJoin_ChoosesNumenSyncAfterTheRestoreWhenTheServerKnowsTheIdentity(t *testing.T) {
	t.Parallel()
	restore := &pendingRestore{}
	choice := &chooser{restore: restore}

	isJoined, err := join.NewJoin(join.Deps{Identity: restore, Server: knownRoots{chain: []byte("chain")}, Choose: choice}).Execute(t.Context())

	if err != nil || !isJoined {
		t.Fatalf("Execute = (%v, %v), want the restore completed", isJoined, err)
	}
	if choice.calls != 1 {
		t.Fatalf("Numen Sync was chosen %d times, want once", choice.calls)
	}
	if choice.completedBefore != 1 {
		t.Error("Numen Sync was chosen before the restore completed, want after: the choice belongs to the restored identity")
	}
}

func TestJoin_ChoosesNothingWhenTheServerDoesNotKnowTheIdentity(t *testing.T) {
	t.Parallel()
	restore := &pendingRestore{}
	choice := &chooser{restore: restore}

	isJoined, err := join.NewJoin(join.Deps{Identity: restore, Server: knownRoots{chain: nil}, Choose: choice}).Execute(t.Context())

	if err != nil || !isJoined {
		t.Fatalf("Execute = (%v, %v), want the restore completed with no chain", isJoined, err)
	}
	if choice.calls != 0 {
		t.Errorf("Numen Sync was chosen %d times, want never for an identity the server does not know", choice.calls)
	}
}

func TestJoin_WakesTheSignInOnceTheRestoreIsComplete(t *testing.T) {
	t.Parallel()
	restore := &pendingRestore{}
	var completedBefore []int
	wake := func() { completedBefore = append(completedBefore, len(restore.completed)) }

	if _, err := join.NewJoin(join.Deps{Identity: restore, Server: knownRoots{chain: []byte("chain")}, Choose: nil, Wake: wake}).Execute(t.Context()); err != nil {
		t.Fatalf("Execute = %v, want the restore completed", err)
	}

	if len(completedBefore) != 1 || completedBefore[0] != 1 {
		t.Errorf("wakes with the restores completed before each = %v, want one wake after the restore", completedBefore)
	}
}
