package choice_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/internal/adapter/datafile"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/choice"
)

type identity struct {
	ports.Identity
	err error
}

func (i identity) GetPublicIdentity(context.Context) (session.Identity, error) {
	return session.Identity{AccountFingerprint: "acct-1"}, i.err
}

func TestChoose_RecordsTheChoiceAndWakesTheLoopOnlyTheFirstTime(t *testing.T) {
	t.Parallel()
	choices, woken := datafile.New().GetChoices("https://account.example"), 0
	choose := choice.NewChoose(choice.Deps{Identity: identity{}, Choices: choices, Wake: func() { woken++ }})

	for range 2 {
		if err := choose.Execute(t.Context()); err != nil {
			t.Fatal(err)
		}
	}

	isChosen, err := choices.IsChosen(t.Context(), "acct-1")
	if err != nil || !isChosen || woken != 1 {
		t.Errorf("chosen %v, %v, woken %d times; want the choice and one wake", isChosen, err, woken)
	}
}

func TestChoose_RecordsNothingWithoutAnIdentity(t *testing.T) {
	t.Parallel()
	choices := datafile.New().GetChoices("https://account.example")

	err := choice.NewChoose(choice.Deps{Identity: identity{err: session.ErrNoIdentity}, Choices: choices}).Execute(t.Context())

	isChosen, readErr := choices.IsChosen(t.Context(), "acct-1")
	if !errors.Is(err, session.ErrNoIdentity) || readErr != nil || isChosen {
		t.Errorf("Execute = %v, chosen %v; want session.ErrNoIdentity and no choice", err, isChosen)
	}
}
