package vaultstatus

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
)

type fakeIdentity struct{ err error }

func (i *fakeIdentity) GetPublicIdentity(context.Context) (session.Identity, error) {
	return session.Identity{}, i.err
}

func (i *fakeIdentity) SignAsDevice(context.Context, []byte) ([]byte, error) { return nil, i.err }

type fakeChoice struct {
	isChosen bool
	err      error
}

func (c *fakeChoice) Execute(context.Context) (bool, error) { return c.isChosen, c.err }

type fakeContact struct{ failure error }

func (c *fakeContact) GetFailure() error { return c.failure }

type fakeErrors struct {
	text   string
	params map[string]string
}

func (e fakeErrors) GetError() (text string, params map[string]string) { return e.text, e.params }

func TestGetStatus_Execute(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	identity, choice, contact := &fakeIdentity{}, &fakeChoice{isChosen: true}, &fakeContact{}
	use := NewGetStatus(Deps{Identity: identity, Choice: choice, Contact: contact})

	identity.err = session.ErrNoIdentity
	got, err := use.Execute(t.Context())
	if err != nil || got.HasIdentity || got.IsReachable {
		t.Errorf("no identity = (%+v, %v), want no identity, not reachable", got, err)
	}

	identity.err = boom
	if _, err := use.Execute(t.Context()); !errors.Is(err, boom) {
		t.Errorf("identity error = %v, want boom", err)
	}
	identity.err = nil

	got, err = use.Execute(t.Context())
	if err != nil || !got.HasIdentity || !got.IsReachable {
		t.Errorf("reachable = (%+v, %v)", got, err)
	}

	contact.failure = session.ErrUnreachable
	got, err = use.Execute(t.Context())
	if err != nil || !got.HasIdentity || got.IsReachable {
		t.Errorf("unreachable = (%+v, %v), want unreachable", got, err)
	}
}

func TestGetStatus_AnswersFromTheChoiceAndTheLastCall(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	choice, contact := &fakeChoice{isChosen: false}, &fakeContact{}
	use := NewGetStatus(Deps{Identity: &fakeIdentity{}, Choice: choice, Contact: contact})

	got, err := use.Execute(t.Context())
	if err != nil || !got.HasIdentity || got.IsChosen || got.IsReachable {
		t.Errorf("not chosen = (%+v, %v), want an identity, not chosen, not reachable", got, err)
	}

	choice.isChosen = true
	contact.failure = boom
	got, err = use.Execute(t.Context())
	if err != nil || !got.IsChosen || !got.IsReachable {
		t.Errorf("chosen after a call the server answered with an error = (%+v, %v), want chosen and reachable", got, err)
	}

	choice.err = boom
	if _, err := use.Execute(t.Context()); !errors.Is(err, boom) {
		t.Errorf("choice error = %v, want boom", err)
	}
}

func TestGetStatus_CountsADeviceWithoutChoiceOrContactAsChosenAndReachable(t *testing.T) {
	t.Parallel()
	use := NewGetStatus(Deps{Identity: &fakeIdentity{}, Choice: nil, Contact: nil})

	got, err := use.Execute(t.Context())

	if err != nil || !got.IsChosen || !got.IsReachable {
		t.Errorf("Execute without Choice and Contact = (%+v, %v), want chosen and reachable", got, err)
	}
}

func TestGetStatus_TellsTheErrorThatStopsTheSyncOnlyOnceItIsChosen(t *testing.T) {
	t.Parallel()
	choice := &fakeChoice{isChosen: false}
	use := NewGetStatus(Deps{Identity: &fakeIdentity{}, Choice: choice, Contact: nil, Errors: fakeErrors{text: "health.rejected", params: map[string]string{"count": "2"}}})

	if got, err := use.Execute(t.Context()); err != nil || got.StopReason != "" {
		t.Errorf("not chosen = (%+v, %v), want no error text", got, err)
	}

	choice.isChosen = true
	if got, err := use.Execute(t.Context()); err != nil || got.StopReason != "health.rejected" || got.StopReasonParams["count"] != "2" {
		t.Errorf("chosen = (%+v, %v), want the error text and its params", got, err)
	}
}

type fakeSubscriptionChanges struct{ account, catalog uint64 }

func (c *fakeSubscriptionChanges) CountSubscriptionChanges() uint64 { return c.account }

func (c *fakeSubscriptionChanges) CountCatalogChanges() uint64 { return c.catalog }

func TestGetStatus_TellsHowManyTimesTheAccountAndTheCatalogChanged(t *testing.T) {
	t.Parallel()
	identity, changes := &fakeIdentity{}, &fakeSubscriptionChanges{account: 3, catalog: 2}
	use := NewGetStatus(Deps{Identity: identity, Subscription: changes})

	if got, err := use.Execute(t.Context()); err != nil || got.SubscriptionChanges != 3 || got.CatalogChanges != 2 {
		t.Errorf("Execute = (%+v, %v), want 3 changes of the account and 2 of the catalog", got, err)
	}

	identity.err = session.ErrNoIdentity
	if got, err := use.Execute(t.Context()); err != nil || got.SubscriptionChanges != 0 || got.CatalogChanges != 0 {
		t.Errorf("Execute without identity = (%+v, %v), want no changes", got, err)
	}
}

func TestGetStatus_CountsNoChangeWithoutTheirSource(t *testing.T) {
	use := NewGetStatus(Deps{Identity: &fakeIdentity{}})

	got, err := use.Execute(t.Context())
	if err != nil || got.SubscriptionChanges != 0 || got.CatalogChanges != 0 {
		t.Errorf("Execute() = (%+v, %v), want no change counted", got, err)
	}
}
