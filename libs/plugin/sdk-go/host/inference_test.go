package host_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
)

// oneTurnQueue gives one turn at a time. A turn ends when it is released or its context ends.
type oneTurnQueue struct {
	busy    chan struct{}
	waiting chan struct{}
}

func newOneTurnQueue() oneTurnQueue {
	return oneTurnQueue{busy: make(chan struct{}, 1), waiting: make(chan struct{}, 1)}
}

func (q oneTurnQueue) EnqueueWork(ctx context.Context, _ host.Work) (host.Turn, error) {
	if len(q.busy) > 0 {
		q.waiting <- struct{}{}
	}
	select {
	case q.busy <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	end := sync.OnceFunc(func() { <-q.busy })
	context.AfterFunc(ctx, end)
	return oneTurn{end: end, waiting: q.waiting}, nil
}

type oneTurn struct {
	end     func()
	waiting <-chan struct{}
}

func (o oneTurn) Release() error {
	o.end()
	return nil
}

func (o oneTurn) WatchWaiting() <-chan struct{} { return o.waiting }

func TestInferenceRetainsItsTurnWhileCanceledNativeWorkUnwinds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		backing := newOneTurnQueue()
		var leaseContext context.Context
		queue := host.InferenceQueue(func(ctx context.Context, work host.Work) (host.Turn, error) {
			leaseContext = ctx
			return backing.EnqueueWork(ctx, work)
		})
		ctx, cancel := context.WithCancel(t.Context())
		turn, err := queue.Acquire(ctx, host.Work{IsUserStarted: true})
		if err != nil {
			t.Fatal(err)
		}
		cancel()
		synctest.Wait()
		if leaseContext.Err() != nil {
			t.Fatal("canceling inference ended its turn before the native call returned")
		}
		next := make(chan error, 1)
		go func() {
			nextTurn, err := host.InferenceQueue(backing.EnqueueWork).Acquire(t.Context(), host.Work{})
			if err == nil {
				err = nextTurn.Release()
			}
			next <- err
		}()
		synctest.Wait()
		select {
		case err := <-next:
			t.Fatalf("overlapping native inference: the second turn ended with %v", err)
		default:
		}
		select {
		case <-turn.WatchWaiting():
		default:
			t.Fatal("the running transcription did not see a waiting engine")
		}
		if err := turn.Release(); err != nil {
			t.Fatal(err)
		}
		if leaseContext.Err() == nil {
			t.Fatal("released turn retained its stream context")
		}
		if err := <-next; err != nil {
			t.Fatal(err)
		}
	})
}

func TestCanceledInferenceWaitingForAnotherEngineNeverRuns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		queue := host.InferenceQueue(newOneTurnQueue().EnqueueWork)
		turn, err := queue.Acquire(t.Context(), host.Work{})
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		waited := make(chan error, 1)
		go func() { _, err := queue.Acquire(ctx, host.Work{IsUserStarted: true}); waited <- err }()
		synctest.Wait()
		cancel()
		if err := <-waited; !errors.Is(err, context.Canceled) {
			t.Fatalf("wait returned %v", err)
		}
		if err := turn.Release(); err != nil {
			t.Fatal(err)
		}
	})
}

// countedTurn counts its releases and, unlike oneTurn, does not end with its context.
type countedTurn struct {
	releases int
	err      error
}

func (c *countedTurn) Release() error {
	c.releases++
	return c.err
}

func (c *countedTurn) WatchWaiting() <-chan struct{} { return nil }

func TestReleaseOfAnAcquiredTurnReleasesTheTurnOfTheQueueAndEndsItsContext(t *testing.T) {
	errLost := errors.New("the host lost the turn")
	backing := &countedTurn{err: errLost}
	var queueContext context.Context
	queue := host.InferenceQueue(func(ctx context.Context, _ host.Work) (host.Turn, error) {
		queueContext = ctx
		return backing, nil
	})
	turn, err := queue.Acquire(t.Context(), host.Work{})
	if err != nil {
		t.Fatal(err)
	}
	if backing.releases != 0 || queueContext.Err() != nil {
		t.Fatalf("before the release: %d releases, context error %v", backing.releases, queueContext.Err())
	}

	if err := turn.Release(); !errors.Is(err, errLost) {
		t.Errorf("the release returned %v, want %v", err, errLost)
	}

	if backing.releases != 1 {
		t.Errorf("the turn of the queue was released %d times, want 1", backing.releases)
	}
	if !errors.Is(queueContext.Err(), context.Canceled) {
		t.Errorf("the context of the queue has the error %v after the release, want %v", queueContext.Err(), context.Canceled)
	}
}
