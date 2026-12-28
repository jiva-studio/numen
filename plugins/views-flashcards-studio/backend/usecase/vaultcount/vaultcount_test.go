package vaultcount_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/vaultcount"
)

type indexer struct {
	state host.IndexState
	err   error
}

func (i indexer) EnsureIndexed(context.Context) (host.IndexState, error) { return i.state, i.err }

type counter struct {
	counts review.CardsDue
	err    error
}

func (c counter) Execute(context.Context, domain.Vault) (review.CardsDue, error) {
	return c.counts, c.err
}

func TestCountReportsAVaultStillBeingIndexedWithoutCountingIt(t *testing.T) {
	got := vaultcount.Count(t.Context(), indexer{state: host.IndexState{Status: host.Indexing}}, counter{err: errors.New("unreached")}, domain.Vault{ID: "a"})
	if !got.IsIndexing || got.Failure != nil || got.Counts.ReviewCards != 0 || got.Counts.Due != 0 || got.Counts.New != 0 {
		t.Errorf("a vault being indexed came back as %+v", got)
	}
}

func TestCountReturnsTheFailure(t *testing.T) {
	failed := indexer{state: host.IndexState{Status: host.IndexFailed, Reason: "walk failed"}}
	if got := vaultcount.Count(t.Context(), failed, counter{}, domain.Vault{}); !errors.Is(got.Failure, vaultcount.ErrIndexFailed) || !strings.Contains(got.Failure.Error(), "walk failed") {
		t.Errorf("a vault that failed to index came back as %+v", got)
	}
	ensureErr := errors.New("ensure boom")
	if got := vaultcount.Count(t.Context(), indexer{err: ensureErr}, counter{}, domain.Vault{}); !errors.Is(got.Failure, ensureErr) {
		t.Errorf("a vault that could not be ensured came back as %+v", got)
	}
	ready := indexer{state: host.IndexState{Status: host.Indexed}}
	dueErr := errors.New("due boom")
	if got := vaultcount.Count(t.Context(), ready, counter{err: dueErr}, domain.Vault{}); !errors.Is(got.Failure, dueErr) {
		t.Errorf("a vault that could not be counted came back as %+v", got)
	}
}

func TestCountCarriesTheCountOfAnIndexedVault(t *testing.T) {
	ready := indexer{state: host.IndexState{Status: host.Indexed}}
	got := vaultcount.Count(t.Context(), ready, counter{counts: review.CardsDue{Due: 3}}, domain.Vault{ID: "a"})
	if got.Counts.Due != 3 || got.Failure != nil || got.IsIndexing || got.Vault.ID != "a" {
		t.Errorf("an indexed vault came back as %+v", got)
	}
}

func TestStartCountsEveryVaultAndThenCloses(t *testing.T) {
	var vaults []domain.Vault
	for _, id := range []domain.VaultID{"a", "b", "c", "d", "e", "f", "g"} {
		vaults = append(vaults, domain.Vault{ID: id})
	}
	var seen []string
	for id := range vaultcount.Start(t.Context(), vaults, func(_ context.Context, v domain.Vault) string { return string(v.ID) }) {
		seen = append(seen, id)
	}
	slices.Sort(seen)
	if !slices.Equal(seen, []string{"a", "b", "c", "d", "e", "f", "g"}) {
		t.Errorf("counted %v", seen)
	}
}

func TestStartBoundsConcurrencyToFour(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		vaults := []domain.Vault{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}, {ID: "e"}, {ID: "f"}}
		var running atomic.Int32
		release := make(chan struct{})

		counted := vaultcount.Start(t.Context(), vaults, func(context.Context, domain.Vault) int {
			running.Add(1)
			<-release
			return 1
		})
		synctest.Wait()
		if got := running.Load(); got != 4 {
			t.Errorf("%d vaults are counted at once, want 4", got)
		}

		close(release)
		for range counted {
		}
		if got := running.Load(); got != 6 {
			t.Errorf("%d vaults were counted, want 6", got)
		}
	})
}

func TestStartEndsAfterTheRunningCountsWhenTheContextEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		vaults := []domain.Vault{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}, {ID: "e"}}
		ctx, cancel := context.WithCancel(t.Context())
		release := make(chan struct{})
		counted := vaultcount.Start(ctx, vaults, func(context.Context, domain.Vault) int { <-release; return 1 })
		ended := drain(counted)
		synctest.Wait()

		cancel()
		synctest.Wait()
		select {
		case <-ended:
			t.Error("the counting ended before the vaults that are being counted")
		default:
		}

		close(release)
		<-ended
	})
}

func TestStartStopsWhenTheContextEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	counted := vaultcount.Start(ctx, []domain.Vault{{ID: "a"}, {ID: "b"}}, func(context.Context, domain.Vault) int { return 1 })
	select {
	case <-time.After(5 * time.Second):
		t.Fatal("the counters did not stop")
	case <-drain(counted):
	}
}

func drain(counted <-chan int) <-chan struct{} {
	stop := make(chan struct{})
	go func() {
		defer close(stop)
		for range counted {
		}
	}()
	return stop
}

func TestForwardStopsOnTheFirstCallbackError(t *testing.T) {
	counted := make(chan int, 3)
	counted <- 1
	counted <- 2
	counted <- 3
	close(counted)
	var got []int
	err := vaultcount.Forward(counted, nil, func(n int) error {
		got = append(got, n)
		if n == 2 {
			return errors.New("page closed")
		}
		return nil
	}, func() error { return nil })
	if err == nil || !slices.Equal(got, []int{1, 2}) {
		t.Errorf("forwarded %v with %v", got, err)
	}
}

func TestForwardCallsIdleWhileNothingArrives(t *testing.T) {
	idle := make(chan time.Time, 1)
	idle <- time.Time{}
	counted := make(chan int)
	idles := 0
	err := vaultcount.Forward(counted, idle, func(int) error { return nil }, func() error {
		idles++
		close(counted)
		return nil
	})
	if err != nil || idles != 1 {
		t.Errorf("idle ran %d times, ended with %v", idles, err)
	}
}

func TestForwardStopsOnTheErrorOfIdle(t *testing.T) {
	idle := make(chan time.Time, 1)
	idle <- time.Time{}
	errClosed := errors.New("the page is closed")

	err := vaultcount.Forward(make(chan int), idle, func(int) error { return nil }, func() error { return errClosed })

	if !errors.Is(err, errClosed) {
		t.Errorf("the error is %v, want %v", err, errClosed)
	}
}

// recordedTicker fires when a test sends to its channel, and records the intervals it was reset to.
type recordedTicker struct {
	channel chan time.Time
	created time.Duration
	resets  []time.Duration
	stopped bool
}

func (r *recordedTicker) CreateTicker(d time.Duration) ports.Ticker {
	r.created = d
	return r
}

func (r *recordedTicker) GetChannel() <-chan time.Time { return r.channel }

func (r *recordedTicker) Reset(d time.Duration) { r.resets = append(r.resets, d) }

func (r *recordedTicker) Stop() { r.stopped = true }

func TestWatchRestartsTheIdleIntervalAfterEachCount(t *testing.T) {
	ticker := &recordedTicker{channel: make(chan time.Time)}
	var events []string

	err := vaultcount.Watch(t.Context(), []domain.Vault{{ID: "a"}, {ID: "b"}}, ticker,
		func(_ context.Context, v domain.Vault) string { return string(v.ID) },
		func(string) error {
			events = append(events, fmt.Sprintf("count after %d resets", len(ticker.resets)))
			return nil
		},
		func() error {
			events = append(events, "idle")
			return nil
		})

	if err != nil || !slices.Equal(events, []string{"idle", "count after 0 resets", "count after 1 resets"}) {
		t.Errorf("the watch sent %q and ended with %v", events, err)
	}
	if ticker.created != vaultcount.Interval || !slices.Equal(ticker.resets, []time.Duration{vaultcount.Interval, vaultcount.Interval}) || !ticker.stopped {
		t.Errorf("the ticker of %v was reset to %v and stopped %v", ticker.created, ticker.resets, ticker.stopped)
	}
}

func TestWatchSendsAgainWhileAVaultIsBeingCounted(t *testing.T) {
	ticker := &recordedTicker{channel: make(chan time.Time, 1)}
	ticker.channel <- time.Time{}
	release := make(chan struct{})
	idles := 0

	err := vaultcount.Watch(t.Context(), []domain.Vault{{ID: "a"}}, ticker,
		func(context.Context, domain.Vault) int { <-release; return 1 },
		func(int) error { return nil },
		func() error {
			idles++
			if idles == 2 {
				close(release)
			}
			return nil
		})

	if err != nil || idles != 2 {
		t.Errorf("the watch was idle %d times and ended with %v, want 2 times", idles, err)
	}
}

func TestWatchEndsWithTheErrorOfItsCallbacks(t *testing.T) {
	errClosed := errors.New("the page is closed")
	count := func(context.Context, domain.Vault) int { return 1 }
	succeed := func() error { return nil }

	for name, one := range map[string]struct {
		handleCount func(int) error
		handleIdle  func() error
	}{
		"idle":  {func(int) error { return nil }, func() error { return errClosed }},
		"count": {func(int) error { return errClosed }, succeed},
	} {
		t.Run(name, func(t *testing.T) {
			ticker := &recordedTicker{channel: make(chan time.Time)}
			err := vaultcount.Watch(t.Context(), []domain.Vault{{ID: "a"}}, ticker, count, one.handleCount, one.handleIdle)
			if !errors.Is(err, errClosed) || len(ticker.resets) != 0 {
				t.Errorf("the watch ended with %v after the resets %v, want the error of the callback", err, ticker.resets)
			}
		})
	}
}
