package session

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	domain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/backoff"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/failure"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/signin"
)

// retryWithoutChoice is how long Keep waits before it reads the choice again on a device that did not choose Numen Sync.
const retryWithoutChoice = 5 * time.Second

type fakeChoice struct{ isChosen bool }

func (f *fakeChoice) Execute(context.Context) (bool, error) { return f.isChosen, nil }

func newKeepHarnessWithChoice(choice *fakeChoice) *keepHarness {
	h := newKeepHarness()
	h.signIn = signin.NewSignIn(signin.Deps{Identity: h.identity, Server: h.server, Clock: h.clock, Chains: h.chains, Choice: choice})
	failures := failure.NewFailures(failure.Deps{
		Health: h.health, Jitter: h.jitter, Report: func(_ context.Context, err error) { h.reported = append(h.reported, err) },
	})
	h.keep = NewKeep(Deps{SignIn: h.signIn, Failures: failures, Backoff: backoff.New(h.clock), Clock: h.clock, Chains: h.chains, Contact: nil})
	return h
}

func TestKeep_RaisesNothingAndWaitsWithoutBackoffWhileNumenSyncIsNotChosen(t *testing.T) {
	h := newKeepHarnessWithChoice(&fakeChoice{isChosen: false})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	h.clock.waitFn = func(ctx context.Context, _ time.Duration) error {
		if len(h.clock.waits) == 4 {
			cancel()
			return ctx.Err()
		}
		return nil
	}

	if err := h.keep.Execute(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Execute = %v, want context.Canceled", err)
	}

	if len(h.server.challengeKeys) != 0 {
		t.Errorf("the server was asked for %d challenges, want none", len(h.server.challengeKeys))
	}
	if len(h.health.reported) != 0 {
		t.Errorf("health items = %+v, want none", h.health.reported)
	}
	if len(h.reported) != 0 {
		t.Errorf("reported failures = %v, want none", h.reported)
	}
	want := []time.Duration{retryWithoutChoice, retryWithoutChoice, retryWithoutChoice, retryWithoutChoice}
	if !slices.Equal(h.clock.waits, want) {
		t.Errorf("waits = %v, want %v: a device without the choice reads it again and does not back off", h.clock.waits, want)
	}
}

func TestKeep_ClearsTheRaisedItemAfterTheChoiceIsRemoved(t *testing.T) {
	choice := &fakeChoice{isChosen: true}
	h := newKeepHarnessWithChoice(choice)
	h.server.challengeFn = func(context.Context, []byte) (domain.Challenge, error) {
		return domain.Challenge{}, domain.ErrUnreachable
	}
	h.keep.signIn(t.Context())
	if len(h.health.reported) != 1 || h.health.reported[0].Key != "server-unreachable" {
		t.Fatalf("health items = %+v, want the unreachable server", h.health.reported)
	}

	choice.isChosen = false
	h.keep.signIn(t.Context())

	if !slices.Contains(h.health.cleared, "server-unreachable") {
		t.Errorf("cleared = %v, want the item of the unreachable server cleared", h.health.cleared)
	}
	if len(h.health.reported) != 1 {
		t.Errorf("health items = %+v, want no new item for a device without the choice", h.health.reported)
	}
	if len(h.server.challengeKeys) != 1 {
		t.Errorf("the server was asked for %d challenges, want only the one before the choice was gone", len(h.server.challengeKeys))
	}
	if h.keep.deps.Failures.IsFailing() {
		t.Error("the sign-in is still failing, want the failures ended for a device without the choice")
	}
}
