package loops

import (
	"context"
	"maps"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// stepClock is a clock whose waits end when the test moves it past them.
type stepClock struct {
	mu      sync.Mutex
	now     time.Time
	waiters map[chan struct{}]time.Time
	started chan time.Duration
}

func newStepClock() *stepClock {
	return &stepClock{now: time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC), waiters: map[chan struct{}]time.Time{}, started: make(chan time.Duration, 8)}
}

func (c *stepClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *stepClock) Wait(ctx context.Context, d time.Duration) error {
	done := make(chan struct{})
	c.mu.Lock()
	c.waiters[done] = c.now.Add(d)
	c.mu.Unlock()
	c.started <- d
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *stepClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	for done, end := range c.waiters {
		if !end.After(c.now) {
			close(done)
			delete(c.waiters, done)
		}
	}
}

func TestWakes_KeepsAVaultNamedTwiceOnceWithTheHighestSeq(t *testing.T) {
	t.Parallel()
	wakes := NewWakes(newStepClock())

	wakes.Wake("Notes")
	wakes.Wake("Notes")
	wakes.WakeForSeq("Journal", 7)
	wakes.WakeForSeq("Journal", 3)

	<-wakes.WatchWakes()
	taken := wakes.TakeWakes(true)
	if !slices.Equal(taken.Changed, []domain.VaultID{"Notes"}) || !maps.Equal(taken.Hinted, map[domain.VaultID]uint64{"Journal": 7}) || taken.IsAll {
		t.Errorf("taken = %+v, want Notes changed and Journal hinted at 7", taken)
	}
	if again := wakes.TakeWakes(true); len(again.Changed)+len(again.Hinted) != 0 {
		t.Errorf("second take = %+v, want nothing", again)
	}
}

func TestWakes_ReturnsTheHintsAtALaterTakeWhileTheLoopBacksOff(t *testing.T) {
	t.Parallel()
	wakes := NewWakes(newStepClock())
	wakes.WakeForSeq("Journal", 4)
	wakes.Wake("Notes")

	first := wakes.TakeWakes(false)
	second := wakes.TakeWakes(true)

	if !slices.Equal(first.Changed, []domain.VaultID{"Notes"}) || len(first.Hinted) != 0 {
		t.Errorf("take while backing off = %+v, want only the changed vault", first)
	}
	if !maps.Equal(second.Hinted, map[domain.VaultID]uint64{"Journal": 4}) {
		t.Errorf("later take = %+v, want the hint kept", second)
	}
}

func TestWakes_NamesAVaultAtTheEarliestTimeItsFilesSettle(t *testing.T) {
	t.Parallel()
	clock := newStepClock()
	wakes := NewWakes(clock)
	start := clock.Now()

	wakes.WakeAt("Notes", start.Add(10*time.Second))
	<-clock.started
	wakes.WakeAt("Notes", start.Add(4*time.Second))
	<-clock.started
	wakes.WakeAt("Notes", start.Add(8*time.Second))
	clock.Advance(4 * time.Second)

	<-wakes.WatchWakes()
	if taken := wakes.TakeWakes(true); !slices.Equal(taken.Changed, []domain.VaultID{"Notes"}) {
		t.Errorf("taken = %+v, want Notes changed", taken)
	}
	select {
	case d := <-clock.started:
		t.Errorf("a wait of %v started, want none for a later time of the same vault", d)
	default:
	}
}

func TestWakes_PassVaultNamesAVaultWhateverItsSeq(t *testing.T) {
	t.Parallel()
	wakes := NewWakes(newStepClock())

	wakes.PassVault("Notes")
	wakes.WakeAll()

	taken := wakes.TakeWakes(true)
	if taken.Hinted["Notes"] == 0 || !taken.IsAll {
		t.Errorf("taken = %+v, want Notes with the highest seq and every vault", taken)
	}
}

func TestWakes_PassesOverAVaultAtTheTimeAHeldFileIsTriedAgain(t *testing.T) {
	t.Parallel()
	clock := newStepClock()
	wakes := NewWakes(clock)
	start := clock.Now()

	wakes.PassVaultAt("Notes", start.Add(time.Minute))
	<-clock.started
	wakes.WakeAt("Notes", start.Add(2*time.Minute))
	<-clock.started
	clock.Advance(time.Minute)

	<-wakes.WatchWakes()
	if taken := wakes.TakeWakes(true); taken.Hinted["Notes"] == 0 || len(taken.Changed) != 0 {
		t.Errorf("taken = %+v, want a pass over Notes whatever its seq and no change of its files yet", taken)
	}
}

func TestWakes_QueuesAPassOverEveryVaultForALaterTakeWhileTheLoopBacksOff(t *testing.T) {
	t.Parallel()
	wakes := NewWakes(newStepClock())

	wakes.WakeAll()
	backingOff := wakes.TakeWakes(false)
	later := wakes.TakeWakes(true)

	if backingOff.IsAll || !later.IsAll {
		t.Errorf("every vault while backing off = %v, at the later take = %v; want false, then true", backingOff.IsAll, later.IsAll)
	}
}

func TestWakes_ReturnsAPassOverEveryVaultAskedForNowWhileTheLoopBacksOff(t *testing.T) {
	t.Parallel()
	wakes := NewWakes(newStepClock())

	wakes.WakeAllNow()
	backingOff := wakes.TakeWakes(false)
	wakes.WakeAll()
	next := wakes.TakeWakes(false)

	if !backingOff.IsAll || next.IsAll {
		t.Errorf("every vault asked now = %v, asked later = %v while backing off; want true, then false", backingOff.IsAll, next.IsAll)
	}
}

func TestChainWake_KeepsHintsSentBeforeTheTakeAsOne(t *testing.T) {
	t.Parallel()
	wake := NewChainWake()

	wake.WakeChain()
	wake.WakeChain()

	<-wake.WatchChain()
	select {
	case <-wake.WatchChain():
		t.Error("a second hint was kept")
	default:
	}
}
