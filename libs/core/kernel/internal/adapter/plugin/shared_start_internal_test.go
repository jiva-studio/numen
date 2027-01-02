package plugin

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func TestSharedStartReleasesTheCanceledStarterAfterTheOtherCallerAcquires(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		starts := newSharedStarts()
		sup := lifecycle.New(nil)
		key := sup.SetActivating(plugindomain.Holder{Who: "starter"})
		closed := make(chan struct{})
		resume := make(chan struct{})
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var released, unlocked int
		var starterErr error
		go func() {
			_, starterErr = starts.run(ctx, key, closed, func(startCtx context.Context) (transport.Endpoint, func(), error) {
				<-resume
				if err := startCtx.Err(); err != nil {
					sup.SetDormant(err)
					return transport.Endpoint{}, nil, err
				}
				sup.FinishActivating()
				return transport.Endpoint{Token: "current"}, func() { released++ }, nil
			}, func() { unlocked++ })
		}()
		synctest.Wait()
		var endpoint transport.Endpoint
		var ready bool
		var waitErr error
		go func() {
			endpoint, ready, waitErr = starts.await(t.Context(), sup, func() (transport.Endpoint, bool) {
				return transport.Endpoint{Token: "current"}, true
			})
		}()
		synctest.Wait()
		cancel()
		synctest.Wait()
		if !errors.Is(starterErr, context.Canceled) || released != 0 || unlocked != 0 {
			t.Errorf("starter: %v, releases: %d, unlocks: %d", starterErr, released, unlocked)
		}
		close(resume)
		synctest.Wait()
		if waitErr != nil || !ready || endpoint.Token != "current" || released != 1 || unlocked != 1 {
			t.Fatalf("waiter: %+v, ready: %v, error: %v, releases: %d, unlocks: %d", endpoint, ready, waitErr, released, unlocked)
		}
	})
}

func TestSharedStartReportsFailureToWaitingCallers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		starts := newSharedStarts()
		sup := lifecycle.New(nil)
		sup.SetActivating(plugindomain.Holder{Who: "starter"})
		failure := errors.New("launch failed")
		go func() {
			synctest.Wait()
			sup.SetDormant(failure)
		}()
		_, ready, err := starts.await(t.Context(), sup, func() (transport.Endpoint, bool) {
			return transport.Endpoint{}, false
		})
		if ready || !errors.Is(err, failure) {
			t.Fatalf("ready: %v, error: %v", ready, err)
		}
	})
}

func TestActivationRejectsAProcessCallingItselfDuringStartup(t *testing.T) {
	sup := lifecycle.New(nil)
	sup.SetActivating(plugindomain.Holder{Who: "starter"})
	ctx, cancel := context.WithCancel(plugindomain.WithCallingProcess(t.Context(), "reader"))
	cancel()
	a := &Activation{starts: newSharedStarts()}
	_, done, err := a.settlePluginInState(ctx, "reader", sup, lifecycle.StateActivating, lifecycle.Lease{})
	if !done || !errors.Is(err, errCallsItselfWhileStarting) {
		t.Fatalf("done: %v, error: %v", done, err)
	}
}

func TestQuestionChecksRequirementsBeforeDormantProcessState(t *testing.T) {
	p := manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "reader", Backend: manifest.Backend{
		Entrypoint: "reader", Requires: []manifest.BackendRequirement{{Name: manifest.RequirementIdentity}},
	}}}
	set := newTestPluginSet(p)
	mode := NewMode()
	requirements := NewRequirements("desktop.notes")
	a := &Activation{
		set: set, mode: mode, sups: set.sups, requires: requirements,
		enablement: NewRegistry(RegistryDeps{Set: set, Mode: mode, Supervisors: set.sups}),
	}
	_, question, err := a.EnsureRunning(t.Context(), "reader", plugindomain.Holder{Who: "window"})
	var unavailable *plugindomain.UnavailableError
	if question || !errors.As(err, &unavailable) || unavailable.Reason != plugindomain.RequirementUnmet ||
		unavailable.Requirement != manifest.RequirementIdentity {
		t.Fatalf("question: %v, error: %v", question, err)
	}
	requirements.SetMet(manifest.RequirementIdentity, true)
	_, question, err = a.EnsureRunning(t.Context(), "reader", plugindomain.Holder{Who: "window"})
	if question || !errors.As(err, &unavailable) || unavailable.Reason != plugindomain.NotStarted {
		t.Fatalf("question: %v, error: %v", question, err)
	}
	mode.close()
	_, question, err = a.EnsureRunning(t.Context(), "reader", plugindomain.Holder{Who: "window"})
	if question || !errors.Is(err, errHostClosed) {
		t.Fatalf("question: %v, error: %v", question, err)
	}
}

func TestDetachedConfigurationEndsOnShutdownOrItsOwnDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		parent, cancelParent := context.WithCancel(t.Context())
		cancelParent()
		closed := make(chan struct{})
		limited, cancelLimited := detachConfigure(parent, time.Second, closed)
		defer cancelLimited()
		unlimited, cancelUnlimited := detachConfigure(parent, 0, closed)
		defer cancelUnlimited()
		<-limited.Done()
		if !errors.Is(limited.Err(), context.DeadlineExceeded) || unlimited.Err() != nil {
			t.Fatalf("limited: %v, unlimited: %v", limited.Err(), unlimited.Err())
		}
		close(closed)
		<-unlimited.Done()
		if !errors.Is(unlimited.Err(), context.Canceled) {
			t.Fatalf("shutdown: %v", unlimited.Err())
		}
	})
}

func TestSharedStartCancelsOnlyAfterTheLastCallerWithdraws(t *testing.T) {
	starts := newSharedStarts()
	key := make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	starts.begin(key, cancel)
	start := starts.join(key)
	if starts.abandon(key) || ctx.Err() != nil {
		t.Fatal("the first cancellation interrupted another caller")
	}
	starts.leave(key, false)
	if !starts.isCanceled(start) || !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatal("the last cancellation did not stop the launch")
	}
	releases := 0
	starts.finish(key, func() { releases++ })
	if releases != 1 || len(starts.starts) != 0 {
		t.Errorf("releases = %d, pending starts = %d", releases, len(starts.starts))
	}
}

func TestSharedStartPreservesAnAcquiredLeaseDuringCancellation(t *testing.T) {
	starts := newSharedStarts()
	key := make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	starts.begin(key, cancel)
	starts.join(key)
	starts.join(key)
	starts.leave(key, true)
	starts.leave(key, false)
	if starts.abandon(key) || ctx.Err() != nil {
		t.Fatal("a caller had already acquired the plugin")
	}
	releases := 0
	starts.finish(key, func() { releases++ })
	if releases != 1 || len(starts.starts) != 0 {
		t.Errorf("releases = %d, pending starts = %d", releases, len(starts.starts))
	}
}

func TestSharedStartRemovesCompletedAndUnclaimedStarts(t *testing.T) {
	starts := newSharedStarts()
	key := make(chan struct{})
	starts.join(key)
	starts.leave(key, false)
	if len(starts.starts) != 0 {
		t.Error("an unclaimed start still has a waiter")
	}
	starts.begin(key, func() { t.Error("a completed start was canceled") })
	starts.finish(key, nil)
	starts.leave(key, false)
	if len(starts.starts) != 0 {
		t.Error("a completed start still has a waiter")
	}
}

func TestAWaitingCallerCanCancelBeforeActivation(t *testing.T) {
	starts := newSharedStarts()
	sup := lifecycle.New(nil)
	sup.SetActivating(plugindomain.Holder{})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	endpoint, ready, err := starts.await(ctx, sup, func() (transport.Endpoint, bool) {
		t.Error("the canceled caller acquired the plugin")
		return transport.Endpoint{}, false
	})
	if ready || endpoint != (transport.Endpoint{}) || !errors.Is(err, context.Canceled) || len(starts.starts) != 0 {
		t.Errorf("endpoint = %+v, ready = %t, error = %v, waiters = %d", endpoint, ready, err, len(starts.starts))
	}
}

func TestAWaitingCallerRetriesAfterACanceledStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		starts := newSharedStarts()
		sup := lifecycle.New(nil)
		key := sup.SetActivating(plugindomain.Holder{})
		starts.begin(key, func() {})
		starts.abandon(key)
		go func() {
			synctest.Wait()
			sup.SetDormant(context.Canceled)
			starts.finish(key, nil)
		}()
		_, ready, err := starts.await(t.Context(), sup, func() (transport.Endpoint, bool) {
			return transport.Endpoint{}, false
		})
		if ready || err != nil || len(starts.starts) != 0 {
			t.Errorf("ready = %t, error = %v, pending = %d", ready, err, len(starts.starts))
		}
	})
}

func TestSharedStartEndsOnHostShutdown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		starts := newSharedStarts()
		closed := make(chan struct{})
		go func() {
			synctest.Wait()
			close(closed)
		}()
		_, err := starts.run(t.Context(), make(chan struct{}), closed, func(ctx context.Context) (transport.Endpoint, func(), error) {
			<-ctx.Done()
			return transport.Endpoint{}, nil, ctx.Err()
		}, func() {})
		if !errors.Is(err, context.Canceled) {
			t.Errorf("start = %v, want cancellation", err)
		}
	})
}

func TestActivationChecksTheStateBeforeRetiringAProcess(t *testing.T) {
	sup := lifecycle.New(nil)
	activation := &Activation{}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, finished, err := activation.settlePluginInState(ctx, "reader", sup, lifecycle.StateDeactivating, lifecycle.Lease{})
	if finished || err != nil {
		t.Errorf("completed deactivation = %t, %v, want a retry", finished, err)
	}
	_, finished, err = activation.settlePluginInState(t.Context(), "reader", sup, lifecycle.StateDormant, lifecycle.Lease{})
	if finished || err != nil {
		t.Errorf("dormant process = %t, %v, want a retry", finished, err)
	}
}

func TestActivationDistinguishesCallsFromBackgroundStarts(t *testing.T) {
	if getActivationKind(t.Context()) != activationCall || getActivationKind(withBackgroundActivation(t.Context())) != activationBackground {
		t.Error("incorrect activation kind")
	}
	set := newTestPluginSet(manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "reader"}})
	for _, id := range []string{"missing", "reader"} {
		if err := ensureProvisioned(t.Context(), set, nil, id); err != nil {
			t.Errorf("provision %s = %v", id, err)
		}
	}
}
