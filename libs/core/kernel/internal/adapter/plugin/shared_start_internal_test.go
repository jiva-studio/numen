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
