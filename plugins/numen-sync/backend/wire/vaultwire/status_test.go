package vaultwire_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/vaultwire"
)

var errStopped = errors.New("stopped")

// steppingClock moves one second at each wait and stops the stream after the given number of waits.
type steppingClock struct {
	now   time.Time
	waits int
	limit int
}

func (c *steppingClock) Now() time.Time { return c.now }

func (c *steppingClock) Wait(_ context.Context, d time.Duration) error {
	c.waits++
	if c.waits > c.limit {
		return errStopped
	}
	c.now = c.now.Add(d)
	return nil
}

func reachable(isReachable bool) api.StatusChange {
	return api.StatusChange{
		Status: api.GetStatusResponse{HasIdentity: true, IsSyncChosen: true, IsReachable: isReachable, StopReason: "", SubscriptionChanges: 0, CatalogChanges: 0},
		Phase:  api.SyncPhaseSynced, Vaults: nil,
	}
}

func TestWatchStatus_SendsTheStatusAtTheStartAndOnEachChangeOnly(t *testing.T) {
	answers := []api.StatusChange{reachable(true), reachable(true), reachable(false), reachable(false), reachable(true)}
	clock := &steppingClock{now: time.Unix(0, 0), waits: 0, limit: len(answers) - 1}
	read := 0
	var sent []api.StatusChange

	err := vaultwire.WatchStatus(t.Context(), clock, func() (api.StatusChange, error) {
		read++
		return answers[read-1], nil
	}, func(change api.StatusChange) error {
		sent = append(sent, change)
		return nil
	})

	if !errors.Is(err, errStopped) {
		t.Fatalf("WatchStatus = %v, want the error of the wait", err)
	}
	want := []bool{true, false, true}
	if len(sent) != len(want) {
		t.Fatalf("sent %d changes, want %d", len(sent), len(want))
	}
	for i, isReachable := range want {
		if sent[i].Status.IsReachable != isReachable {
			t.Errorf("change %d: reachable = %v, want %v", i, sent[i].Status.IsReachable, isReachable)
		}
	}
}

func TestWatchStatus_SendsTheSameStatusAgainAfterThirtySeconds(t *testing.T) {
	clock := &steppingClock{now: time.Unix(0, 0), waits: 0, limit: 30}
	sends := 0

	err := vaultwire.WatchStatus(t.Context(), clock, func() (api.StatusChange, error) {
		return reachable(true), nil
	}, func(api.StatusChange) error {
		sends++
		return nil
	})

	if !errors.Is(err, errStopped) || sends != 2 {
		t.Errorf("WatchStatus = %v after %d sends in 30 s, want the error of the wait after 2", err, sends)
	}
}

func TestWatchStatus_EndsWithTheFailedReadOrSend(t *testing.T) {
	boom := errors.New("boom")
	clock := &steppingClock{now: time.Unix(0, 0), waits: 0, limit: 10}
	failRead := func() (api.StatusChange, error) { return api.StatusChange{}, boom }
	if err := vaultwire.WatchStatus(t.Context(), clock, failRead, func(api.StatusChange) error { return nil }); !errors.Is(err, boom) {
		t.Errorf("WatchStatus with a failed read = %v, want boom", err)
	}
	okRead := func() (api.StatusChange, error) { return reachable(true), nil }
	if err := vaultwire.WatchStatus(t.Context(), clock, okRead, func(api.StatusChange) error { return boom }); !errors.Is(err, boom) {
		t.Errorf("WatchStatus with a failed send = %v, want boom", err)
	}
}
