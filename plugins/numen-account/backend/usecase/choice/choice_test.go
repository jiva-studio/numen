package choice_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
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
	choices, woken := datafile.New(cache.GetDataDir).GetChoices("https://account.example"), 0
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
	choices := datafile.New(cache.GetDataDir).GetChoices("https://account.example")

	err := choice.NewChoose(choice.Deps{Identity: identity{err: session.ErrNoIdentity}, Choices: choices}).Execute(t.Context())

	isChosen, readErr := choices.IsChosen(t.Context(), "acct-1")
	if !errors.Is(err, session.ErrNoIdentity) || readErr != nil || isChosen {
		t.Errorf("Execute = %v, chosen %v; want session.ErrNoIdentity and no choice", err, isChosen)
	}
}

// choices are the choices of the person whose reads or writes can fail.
type choices struct {
	readErr  error
	writeErr error
	chosen   []string
}

func (c *choices) IsChosen(context.Context, string) (bool, error) { return false, c.readErr }

func (c *choices) Choose(_ context.Context, account string) error {
	if c.writeErr != nil {
		return c.writeErr
	}
	c.chosen = append(c.chosen, account)
	return nil
}

func TestChoose_RecordsNothingAndWakesNothingWhenTheChoicesFail(t *testing.T) {
	t.Parallel()
	broken := errors.New("the data file cannot be read")
	for name, stored := range map[string]*choices{
		"choices that cannot be read":     {readErr: broken},
		"a choice that cannot be written": {writeErr: broken},
	} {
		woken := 0

		err := choice.NewChoose(choice.Deps{Identity: identity{}, Choices: stored, Wake: func() { woken++ }}).Execute(t.Context())

		if !errors.Is(err, broken) || len(stored.chosen) != 0 || woken != 0 {
			t.Errorf("%s: Execute = %v, chosen %v, woken %d times; want the failure, no choice and no wake", name, err, stored.chosen, woken)
		}
	}
}
