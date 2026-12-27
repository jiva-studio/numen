package session

import (
	"context"
	"errors"
	"fmt"
	"testing"

	domain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/backoff"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/failure"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/signin"
)

type fakeDeleted struct {
	choice    *fakeChoice
	err       error
	forgets   int
	clearings int
}

func (f *fakeDeleted) Execute(context.Context) error {
	f.forgets++
	if f.err != nil {
		return f.err
	}
	f.choice.isChosen = false
	return nil
}

func (f *fakeDeleted) ClearItem(context.Context) { f.clearings++ }

func newKeepHarnessWithDeletion(choice *fakeChoice, deleted *fakeDeleted) *keepHarness {
	h := newKeepHarness()
	h.signIn = signin.NewSignIn(signin.Deps{Identity: h.identity, Server: h.server, Clock: h.clock, Chains: h.chains, Choice: choice})
	failures := failure.NewFailures(failure.Deps{
		Health: h.health, Jitter: h.jitter, Report: func(_ context.Context, err error) { h.reported = append(h.reported, err) },
	})
	h.keep = NewKeep(Deps{SignIn: h.signIn, Failures: failures, Backoff: backoff.New(h.clock), Clock: h.clock, Chains: h.chains, Contact: nil, Deleted: deleted})
	return h
}

func refuseAsDeleted(h *keepHarness) {
	h.server.signInFn = func(context.Context, domain.Proof) (domain.Session, error) {
		return domain.Session{}, fmt.Errorf("sign in: %w", domain.ErrAccountDeleted)
	}
}

func TestKeep_ForgetsADeletedAccountAndStopsSigningIn(t *testing.T) {
	choice := &fakeChoice{isChosen: true}
	deleted := &fakeDeleted{choice: choice}
	h := newKeepHarnessWithDeletion(choice, deleted)
	refuseAsDeleted(h)

	wait := h.keep.signIn(t.Context())
	h.keep.signIn(t.Context())
	h.keep.signIn(t.Context())

	if deleted.forgets != 1 {
		t.Errorf("forgets = %d, want 1", deleted.forgets)
	}
	if wait != retryWithoutChoice {
		t.Errorf("wait = %v, want %v: no backoff once the account is forgotten", wait, retryWithoutChoice)
	}
	if len(h.server.challengeKeys) != 1 {
		t.Errorf("the server was asked for %d challenges, want 1: a forgotten account signs in no more", len(h.server.challengeKeys))
	}
	if len(h.health.reported) != 0 {
		t.Errorf("health items = %+v, want none of the sign-in: the item of the deletion is its own", h.health.reported)
	}
	if h.keep.deps.Failures.IsFailing() {
		t.Error("the sign-in is failing, want no failure once the account is forgotten")
	}
}

func TestKeep_SignsInAgainAfterABackoffWhenTheAccountCannotBeForgotten(t *testing.T) {
	choice := &fakeChoice{isChosen: true}
	deleted := &fakeDeleted{choice: choice, err: errors.New("disk full")}
	h := newKeepHarnessWithDeletion(choice, deleted)
	refuseAsDeleted(h)

	wait := h.keep.signIn(t.Context())

	if !h.keep.deps.Failures.IsFailing() {
		t.Error("the sign-in is not failing, want a failure that is tried again")
	}
	if wait < retryAfterFailure/2 {
		t.Errorf("wait = %v, want the backoff after a failure", wait)
	}
	deleted.err = nil
	h.keep.signIn(t.Context())
	if deleted.forgets != 2 || choice.isChosen {
		t.Errorf("forgets = %d, chosen = %v: want the account forgotten at the next refusal", deleted.forgets, choice.isChosen)
	}
}

func TestKeep_ClearsTheItemOfTheDeletionAtASignInThatSucceeds(t *testing.T) {
	choice := &fakeChoice{isChosen: true}
	deleted := &fakeDeleted{choice: choice}
	h := newKeepHarnessWithDeletion(choice, deleted)

	h.keep.signIn(t.Context())

	if deleted.clearings != 1 {
		t.Errorf("clearings = %d, want 1", deleted.clearings)
	}
}

func TestKeep_FinishesForgettingADeletedAccountBeforeAnotherSignInOnceTheServerErasedIt(t *testing.T) {
	choice := &fakeChoice{isChosen: true}
	deleted := &fakeDeleted{choice: choice, err: errors.New("disk full")}
	h := newKeepHarnessWithDeletion(choice, deleted)
	refuseAsDeleted(h)
	h.keep.signIn(t.Context())
	h.server.signInFn = nil

	h.keep.signIn(t.Context())

	if len(h.server.challengeKeys) != 1 {
		t.Errorf("the server was asked for %d challenges, want 1: no sign-in while the deleted account is not forgotten", len(h.server.challengeKeys))
	}
	if deleted.forgets != 2 || !h.keep.deps.Failures.IsFailing() {
		t.Errorf("forgets = %d, failing = %v: want the forget tried again and still failing", deleted.forgets, h.keep.deps.Failures.IsFailing())
	}
	deleted.err = nil
	h.keep.signIn(t.Context())
	h.keep.signIn(t.Context())
	if deleted.forgets != 3 || choice.isChosen {
		t.Errorf("forgets = %d, chosen = %v: want the account forgotten", deleted.forgets, choice.isChosen)
	}
	if len(h.server.challengeKeys) != 1 || h.keep.deps.SignIn.GetToken() != "" {
		t.Errorf("challenges = %d, token = %q: want no session of the new account", len(h.server.challengeKeys), h.keep.deps.SignIn.GetToken())
	}
}

func TestKeep_ForgetsADeletedAccountRefusedAtARefreshBeforeAnotherSignIn(t *testing.T) {
	choice := &fakeChoice{isChosen: true}
	deleted := &fakeDeleted{choice: choice}
	h := newKeepHarnessWithDeletion(choice, deleted)
	refuseAsDeleted(h)
	if err := h.keep.Refresh(t.Context(), h.signIn.GetToken()); !errors.Is(err, domain.ErrAccountDeleted) {
		t.Fatalf("Refresh = %v, want ErrAccountDeleted", err)
	}
	h.server.signInFn = nil

	h.keep.signIn(t.Context())

	if deleted.forgets != 1 || choice.isChosen {
		t.Errorf("forgets = %d, chosen = %v: want the account forgotten", deleted.forgets, choice.isChosen)
	}
	if len(h.server.challengeKeys) != 1 || h.signIn.GetToken() != "" {
		t.Errorf("challenges = %d, token = %q: want no sign-in to the new account", len(h.server.challengeKeys), h.signIn.GetToken())
	}
}
