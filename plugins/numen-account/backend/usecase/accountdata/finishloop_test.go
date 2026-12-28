package accountdata_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/accountdata"
)

// laterDeletion is a clock whose first wait passes while the person deletes the cloud data and the server does not
// answer; its second wait ends the loop.
type laterDeletion struct {
	waiting *marks
	waits   int
}

func (*laterDeletion) Now() time.Time { return time.Time{} }

func (c *laterDeletion) Wait(context.Context, time.Duration) error {
	c.waits++
	if c.waits == 1 {
		c.waiting.pending = append(c.waiting.pending, account)
		return nil
	}
	return context.Canceled
}

func TestFinishLoop_FinishesADeletionMarkedAfterTheStart(t *testing.T) {
	t.Parallel()
	waiting, device := &marks{}, &deletion{}
	deps := newMarkedDeps(&countingServer{err: session.ErrUnauthenticated}, waiting, device)

	err := accountdata.NewFinishLoop(accountdata.NewFinishCloudDeletion(deps), &laterDeletion{waiting: waiting, waits: 0}).Execute(t.Context())

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Execute = %v, want the end of the clock", err)
	}
	if !device.isDeleted || len(waiting.pending) != 0 {
		t.Errorf("deleted = %v, waiting = %v; want the deletion finished", device.isDeleted, waiting.pending)
	}
}

// cancelingServer ends the context of the loop while it fails to answer the deletion.
type cancelingServer struct{ cancel context.CancelFunc }

func (s cancelingServer) DeleteAccount(context.Context, []byte, []byte) error {
	s.cancel()
	return session.ErrUnreachable
}

func (cancelingServer) ExportAccount(context.Context) ([]byte, error) { return nil, nil }

// contextClock waits for nothing and fails once its context ended.
type contextClock struct{}

func (contextClock) Now() time.Time { return time.Time{} }

func (contextClock) Wait(ctx context.Context, _ time.Duration) error { return ctx.Err() }

func TestFinishLoop_ReturnsTheFailureOfTheLastLookWithTheEndOfItsContext(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	deps := accountdata.Deps{Identity: identity{}, Challenges: challenges{}, Account: cancelingServer{cancel: cancel}, Deletion: &deletion{}, Marks: &marks{pending: []string{account}}}

	err := accountdata.NewFinishLoop(accountdata.NewFinishCloudDeletion(deps), contextClock{}).Execute(ctx)

	if !errors.Is(err, context.Canceled) || !errors.Is(err, session.ErrUnreachable) {
		t.Errorf("Execute = %v, want the end of the context with ErrUnreachable", err)
	}
}
