package revokeanswer_test

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/revokeanswer"
)

func getPhone() []byte { return []byte("phone-sign-key") }

type core struct {
	pending  account.ChainPublish
	put      [][]ports.LogPosition
	declined [][]byte
}

func (c *core) GetChainPublish(context.Context) (account.ChainPublish, error) { return c.pending, nil }

func (c *core) PutRevokeBoundaries(_ context.Context, _ []byte, boundaries []ports.LogPosition) ([]byte, error) {
	c.put = append(c.put, boundaries)
	return nil, nil
}

func (c *core) DeclineRevoke(_ context.Context, device []byte) ([]byte, error) {
	c.declined = append(c.declined, device)
	c.pending.Chain = append(slices.Clone(c.pending.Chain), "+declined"...)
	return c.pending.Chain, nil
}

type choice bool

func (c choice) Execute(context.Context) (bool, error) { return bool(c), nil }

type endorser struct {
	revoked [][]byte
	err     error
}

func (e *endorser) Execute(_ context.Context, revoked [][]byte) error {
	e.revoked = append(e.revoked, revoked...)
	return e.err
}

type boundaries struct{ calls int }

func (b *boundaries) Execute(context.Context, []byte) ([]identity.LogPosition, error) {
	b.calls++
	return []identity.LogPosition{{Log: []byte("catalog"), Version: 3, Hash: [32]byte{7}}}, nil
}

func getDueRevoke() account.ChainPublish {
	return account.ChainPublish{IsPending: true, Chain: []byte("chain-1"), RevokedDevice: getPhone(), IsAnswerDue: true}
}

func TestAnswer_EndorsesTheDeviceAndSendsTheBoundariesWhereSyncIsChosen(t *testing.T) {
	t.Parallel()
	pending, endorse := &core{pending: getDueRevoke()}, &endorser{}

	isAnswered, err := revokeanswer.NewAnswer(revokeanswer.Deps{Core: pending, Choice: choice(true), Endorse: endorse, Boundaries: &boundaries{}}).Execute(t.Context())

	if err != nil || !isAnswered || len(endorse.revoked) != 1 || !bytes.Equal(endorse.revoked[0], getPhone()) {
		t.Fatalf("Execute = %v, %v, endorsed %q; want the phone endorsed", isAnswered, err, endorse.revoked)
	}
	if len(pending.put) != 1 || len(pending.put[0]) != 1 || pending.put[0][0].Version != 3 {
		t.Errorf("put = %+v, want the boundary of the catalog", pending.put)
	}
}

func TestAnswer_DeclinesWithoutAskingTheSyncServerWhereSyncIsNotChosen(t *testing.T) {
	t.Parallel()
	pending, endorse, logs := &core{pending: getDueRevoke()}, &endorser{}, &boundaries{}

	isAnswered, err := revokeanswer.NewAnswer(revokeanswer.Deps{Core: pending, Choice: choice(false), Endorse: endorse, Boundaries: logs}).Execute(t.Context())

	if err != nil || !isAnswered || len(pending.declined) != 1 || len(endorse.revoked) != 0 || logs.calls != 0 {
		t.Errorf("Execute = %v, %v, declined %d, endorsed %d, read %d; want a decline alone", isAnswered, err, len(pending.declined), len(endorse.revoked), logs.calls)
	}
}

func TestAnswer_AnswersNothingTheCoreDoesNotWaitFor(t *testing.T) {
	t.Parallel()
	answered := getDueRevoke()
	answered.IsAnswerDue = false
	pending := &core{pending: answered}

	isAnswered, err := revokeanswer.NewAnswer(revokeanswer.Deps{Core: pending, Choice: choice(true), Endorse: &endorser{}, Boundaries: &boundaries{}}).Execute(t.Context())

	if err != nil || isAnswered || len(pending.put) != 0 {
		t.Errorf("Execute = %v, %v with %d answers, want none", isAnswered, err, len(pending.put))
	}
}

func TestAnswer_SendsNoBoundariesWhenTheEndorsementFails(t *testing.T) {
	t.Parallel()
	failed := errors.New("the sync server is away")
	pending := &core{pending: getDueRevoke()}

	_, err := revokeanswer.NewAnswer(revokeanswer.Deps{Core: pending, Choice: choice(true), Endorse: &endorser{err: failed}, Boundaries: &boundaries{}}).Execute(t.Context())

	if !errors.Is(err, failed) || len(pending.put) != 0 {
		t.Errorf("Execute = %v with %d answers, want the failure and no answer", err, len(pending.put))
	}
}

type changingChoice struct{ isChosen bool }

func (c *changingChoice) Execute(context.Context) (bool, error) { return c.isChosen, nil }

func TestAnswer_DeclinesOnceAndSendsTheBoundariesOnceSyncIsChosen(t *testing.T) {
	t.Parallel()
	pending, chosen := &core{pending: getDueRevoke()}, &changingChoice{isChosen: false}
	answer := revokeanswer.NewAnswer(revokeanswer.Deps{Core: pending, Choice: chosen, Endorse: &endorser{}, Boundaries: &boundaries{}})

	for range 3 {
		if _, err := answer.Execute(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	chosen.isChosen = true
	isAnswered, err := answer.Execute(t.Context())

	if len(pending.declined) != 1 {
		t.Errorf("declined %d times, want once while the choice stays", len(pending.declined))
	}
	if err != nil || !isAnswered || len(pending.put) != 1 {
		t.Errorf("Execute = %v, %v with %d boundary answers, want the boundaries once Sync is chosen", isAnswered, err, len(pending.put))
	}
}

func TestAnswer_DeclinesAgainARevokeTheCoreBuiltOverANewerChain(t *testing.T) {
	t.Parallel()
	pending := &core{pending: getDueRevoke()}
	answer := revokeanswer.NewAnswer(revokeanswer.Deps{Core: pending, Choice: choice(false), Endorse: &endorser{}, Boundaries: &boundaries{}})
	if _, err := answer.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	pending.pending.Chain = []byte("chain-2 over a newer chain")
	isAnswered, err := answer.Execute(t.Context())

	if err != nil || !isAnswered || len(pending.declined) != 2 {
		t.Errorf("Execute = %v, %v with %d declines, want the rebuilt revoke declined again", isAnswered, err, len(pending.declined))
	}
}
