package session

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	domain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/choicefile"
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

const deletedAccount = "acct-1"

// chosenAccount reads and forgets the choice of one account in a real choice file.
type chosenAccount struct {
	choices *choicefile.Choices
	device  *string
	forgets int
}

func (c *chosenAccount) isChosen(ctx context.Context) (bool, error) {
	return c.choices.IsChosen(ctx, deletedAccount)
}

func (c *chosenAccount) Execute(ctx context.Context) error {
	c.forgets++
	return c.choices.ForgetDeleted(ctx, deletedAccount, []byte(*c.device))
}

func (*chosenAccount) ClearItem(context.Context) {}

type choiceFunc func(ctx context.Context) (bool, error)

func (f choiceFunc) Execute(ctx context.Context) (bool, error) { return f(ctx) }

func newKeepOfChosenAccount(t *testing.T, device *string) (*keepHarness, *chosenAccount) {
	t.Helper()
	dir := t.TempDir()
	account := &chosenAccount{choices: choicefile.New(func() (string, error) { return dir, nil }).GetChoices("https://sync.example.org"), device: device}
	h := newKeepHarness()
	h.identity.getFn = func(context.Context) (domain.Identity, error) {
		return domain.Identity{AccountFingerprint: deletedAccount, DeviceSignKey: []byte(*device), Chain: []byte("dev-chain")}, nil
	}
	h.signIn = signin.NewSignIn(signin.Deps{
		Identity: h.identity, Server: h.server, Clock: h.clock, Chains: h.chains, Choice: choiceFunc(account.isChosen), Record: account.choices,
	})
	failures := failure.NewFailures(failure.Deps{Health: h.health, Jitter: h.jitter, Report: func(context.Context, error) {}})
	h.keep = NewKeep(Deps{SignIn: h.signIn, Failures: failures, Backoff: backoff.New(h.clock), Clock: h.clock, Chains: h.chains, Contact: h.contact, Deleted: account})
	if err := account.choices.Choose(t.Context(), deletedAccount); err != nil {
		t.Fatal(err)
	}
	h.keep.signIn(t.Context())
	// Another device deletes the account after the first sign-in.
	isDeleted := true
	h.server.signInFn = func(_ context.Context, proof domain.Proof) (domain.Session, error) {
		if isDeleted && !proof.IsReopening {
			return domain.Session{}, domain.ErrAccountDeleted
		}
		isDeleted = false
		return domain.Session{Token: "tok-2", ExpiresAt: getFixedNow().Add(10 * time.Minute)}, nil
	}
	return h, account
}

func listReopenings(h *keepHarness) []bool {
	var asked []bool
	for _, proof := range h.server.proofs {
		asked = append(asked, proof.IsReopening)
	}
	return asked
}

func TestKeep_OpensADeletedAccountAgainOnlyAfterThePersonChoosesNumenSyncAgain(t *testing.T) {
	device := "device-1"
	h, account := newKeepOfChosenAccount(t, &device)

	h.keep.signIn(t.Context())
	h.keep.signIn(t.Context())
	if asked := listReopenings(h); !slices.Equal(asked, []bool{true, false}) || account.forgets != 1 {
		t.Fatalf("the sign-ins asked to open the account %v and it was forgotten %d times, want the first after the choice only and once", asked, account.forgets)
	}
	if err := account.choices.Choose(t.Context(), deletedAccount); err != nil {
		t.Fatal(err)
	}
	h.keep.signIn(t.Context())
	h.keep.signIn(t.Context())

	if asked := listReopenings(h); !slices.Equal(asked, []bool{true, false, true, false}) || h.signIn.GetToken() != "tok-2" {
		t.Errorf("the sign-ins asked to open the account %v with the token %q, want one more after the new choice", asked, h.signIn.GetToken())
	}
}

func TestKeep_OpensADeletedAccountAgainAfterARestoreOnceItForgotTheOldOne(t *testing.T) {
	device := "device-1"
	h, account := newKeepOfChosenAccount(t, &device)
	device = "device-2"

	h.keep.signIn(t.Context())
	h.keep.signIn(t.Context())

	if asked := listReopenings(h); !slices.Equal(asked, []bool{true, false, true}) || account.forgets != 1 || h.signIn.GetToken() != "tok-2" {
		t.Errorf("the sign-ins asked to open the account %v, forgotten %d times, token %q; want the old account forgotten and then the new one opened", asked, account.forgets, h.signIn.GetToken())
	}
}
