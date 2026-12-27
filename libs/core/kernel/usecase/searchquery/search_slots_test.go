package searchquery_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/modelcall"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/searchquery"
)

// grantOrder is the order in which waiting searches got a slot.
type grantOrder struct {
	mu    sync.Mutex
	names []string
}

func (a *grantOrder) add(name string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.names = append(a.names, name)
}

func (a *grantOrder) get() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.names...)
}

func acquireLater(ctx context.Context, slots *searchquery.SearchSlots, priority modelcall.Priority, name string, got *grantOrder, errs chan<- error) {
	go func() {
		err := slots.Acquire(ctx, priority)
		if err == nil {
			got.add(name)
		}
		if errs != nil {
			errs <- err
		}
	}()
	synctest.Wait()
}

func TestAcquireWaitsWhileEverySlotIsTaken(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		slots := searchquery.NewSearchSlots(1)
		if err := slots.Acquire(t.Context(), modelcall.PriorityInteractive); err != nil {
			t.Fatal(err)
		}
		got := &grantOrder{}

		acquireLater(t.Context(), slots, modelcall.PriorityInteractive, "second", got, nil)
		if names := got.get(); len(names) != 0 {
			t.Fatalf("grantOrder %v while the only slot was taken", names)
		}

		slots.Release()
		synctest.Wait()
		if names := got.get(); len(names) != 1 {
			t.Fatalf("grantOrder %v after the release, want second", names)
		}
	})
}

func TestAReleasedSlotGoesToTheInteractiveSearchBeforeTheBackgroundOne(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		slots := searchquery.NewSearchSlots(1)
		if err := slots.Acquire(t.Context(), modelcall.PriorityBackground); err != nil {
			t.Fatal(err)
		}
		got := &grantOrder{}
		acquireLater(t.Context(), slots, modelcall.PriorityBackground, "indexing", got, nil)
		acquireLater(t.Context(), slots, modelcall.PriorityInteractive, "search", got, nil)

		slots.Release()
		synctest.Wait()
		slots.Release()
		synctest.Wait()

		if names := got.get(); len(names) != 2 || names[0] != "search" || names[1] != "indexing" {
			t.Fatalf("grantOrder in the order %v, want search then indexing", names)
		}
	})
}

func TestACanceledWaitReturnsItsErrorAndKeepsTheSlotsCount(t *testing.T) {
	for name, priority := range map[string]modelcall.Priority{
		"interactive": modelcall.PriorityInteractive,
		"background":  modelcall.PriorityBackground,
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				slots := searchquery.NewSearchSlots(1)
				if err := slots.Acquire(t.Context(), modelcall.PriorityInteractive); err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithCancel(t.Context())
				errs := make(chan error, 1)
				acquireLater(ctx, slots, priority, "canceled", &grantOrder{}, errs)

				cancel()
				synctest.Wait()
				if err := <-errs; !errors.Is(err, context.Canceled) {
					t.Fatalf("Acquire() = %v, want %v", err, context.Canceled)
				}

				got := &grantOrder{}
				acquireLater(t.Context(), slots, modelcall.PriorityInteractive, "next", got, nil)
				if names := got.get(); len(names) != 0 {
					t.Fatalf("grantOrder %v while the only slot was taken", names)
				}
				slots.Release()
				synctest.Wait()
				if names := got.get(); len(names) != 1 {
					t.Fatalf("grantOrder %v after the release, want next", names)
				}
			})
		})
	}
}

func TestACanceledWaitAfterAnotherGrantsNoSlot(t *testing.T) {
	for name, priority := range map[string]modelcall.Priority{
		"interactive": modelcall.PriorityInteractive,
		"background":  modelcall.PriorityBackground,
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				slots := searchquery.NewSearchSlots(1)
				if err := slots.Acquire(t.Context(), modelcall.PriorityInteractive); err != nil {
					t.Fatal(err)
				}
				got := &grantOrder{}
				acquireLater(t.Context(), slots, priority, "first", got, nil)
				ctx, cancel := context.WithCancel(t.Context())
				errs := make(chan error, 1)
				acquireLater(ctx, slots, priority, "canceled", got, errs)

				cancel()
				synctest.Wait()
				if err := <-errs; !errors.Is(err, context.Canceled) {
					t.Fatalf("Acquire() = %v, want %v", err, context.Canceled)
				}
				if names := got.get(); len(names) != 0 {
					t.Fatalf("acquired %v while the only slot was taken", names)
				}

				slots.Release()
				synctest.Wait()
				if names := got.get(); len(names) != 1 || names[0] != "first" {
					t.Fatalf("acquired %v after the release, want first", names)
				}
			})
		})
	}
}
