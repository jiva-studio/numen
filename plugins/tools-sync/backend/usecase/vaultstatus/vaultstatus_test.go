package vaultstatus

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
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

type fakeErrors struct{ text string }

func (e fakeErrors) GetError() string { return e.text }

type fakeHost struct {
	ports.Host
	vaults []domain.Vault
	err    error
}

func (h *fakeHost) GetVaults(context.Context) ([]domain.Vault, error) { return h.vaults, h.err }

type fakeStatuses struct {
	statuses map[domain.VaultID]ports.Status
	errs     map[domain.VaultID]error
}

func (s *fakeStatuses) ReadStatus(_ context.Context, id domain.VaultID) (ports.Status, error) {
	if err, ok := s.errs[id]; ok {
		return ports.Status{}, err
	}
	return s.statuses[id], nil
}

func (s *fakeStatuses) WriteStatus(_ context.Context, id domain.VaultID, status ports.Status) error {
	s.statuses[id] = status
	return nil
}

func TestGetStatus_Execute(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	identity, choice, contact := &fakeIdentity{}, &fakeChoice{isChosen: true}, &fakeContact{}
	host := &fakeHost{}
	statuses := &fakeStatuses{statuses: map[domain.VaultID]ports.Status{}, errs: map[domain.VaultID]error{}}
	use := NewGetStatus(Deps{Identity: identity, Choice: choice, Contact: contact, Host: host, Statuses: statuses})

	identity.err = session.ErrNoIdentity
	got, err := use.Execute(t.Context())
	if err != nil || got.HasIdentity || got.IsReachable || got.ConflictCount != 0 {
		t.Errorf("no identity = (%+v, %v), want no identity, not reachable, no conflicts", got, err)
	}

	identity.err = boom
	if _, err := use.Execute(t.Context()); !errors.Is(err, boom) {
		t.Errorf("identity error = %v, want boom", err)
	}
	identity.err = nil

	host.vaults = []domain.Vault{{ID: "v1"}, {ID: "v2"}}
	got, err = use.Execute(t.Context())
	if err != nil || !got.HasIdentity || !got.IsReachable || got.ConflictCount != 0 {
		t.Errorf("reachable with no conflicts = (%+v, %v)", got, err)
	}

	contact.failure = session.ErrUnreachable
	statuses.statuses["v1"] = ports.Status{ConflictCount: 1}
	statuses.statuses["v2"] = ports.Status{ConflictCount: 2}
	got, err = use.Execute(t.Context())
	if err != nil || !got.HasIdentity || got.IsReachable || got.ConflictCount != 3 {
		t.Errorf("unreachable with conflicts = (%+v, %v), want unreachable with 3 conflicts", got, err)
	}

	host.err = boom
	if _, err := use.Execute(t.Context()); !errors.Is(err, boom) {
		t.Errorf("GetVaults error = %v, want boom", err)
	}
	host.err = nil

	statuses.errs["v2"] = boom
	got, err = use.Execute(t.Context())
	if err != nil || !got.HasIdentity || got.ConflictCount != 1 {
		t.Errorf("a vault whose status cannot be read = (%+v, %v), want the status with the 1 conflict of the other vault", got, err)
	}
}

func TestGetStatus_AnswersFromTheChoiceAndTheLastCall(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	choice, contact := &fakeChoice{isChosen: false}, &fakeContact{}
	statuses := &fakeStatuses{statuses: map[domain.VaultID]ports.Status{}, errs: map[domain.VaultID]error{}}
	use := NewGetStatus(Deps{Identity: &fakeIdentity{}, Choice: choice, Contact: contact, Host: &fakeHost{}, Statuses: statuses})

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
	statuses := &fakeStatuses{statuses: map[domain.VaultID]ports.Status{}, errs: map[domain.VaultID]error{}}
	use := NewGetStatus(Deps{Identity: &fakeIdentity{}, Choice: nil, Contact: nil, Host: &fakeHost{}, Statuses: statuses})

	got, err := use.Execute(t.Context())

	if err != nil || !got.IsChosen || !got.IsReachable {
		t.Errorf("Execute without Choice and Contact = (%+v, %v), want chosen and reachable", got, err)
	}
}

func TestGetStatus_TellsTheErrorThatStopsTheSyncOnlyOnceItIsChosen(t *testing.T) {
	t.Parallel()
	choice := &fakeChoice{isChosen: false}
	statuses := &fakeStatuses{statuses: map[domain.VaultID]ports.Status{}, errs: map[domain.VaultID]error{}}
	use := NewGetStatus(Deps{Identity: &fakeIdentity{}, Choice: choice, Contact: nil, Errors: fakeErrors{text: "This device was revoked"}, Host: &fakeHost{}, Statuses: statuses})

	if got, err := use.Execute(t.Context()); err != nil || got.Error != "" {
		t.Errorf("not chosen = (%+v, %v), want no error text", got, err)
	}

	choice.isChosen = true
	if got, err := use.Execute(t.Context()); err != nil || got.Error != "This device was revoked" {
		t.Errorf("chosen = (%+v, %v), want the error text", got, err)
	}
}

type fakeSubscriptionChanges struct{ account, catalog uint64 }

func (c *fakeSubscriptionChanges) CountSubscriptionChanges() uint64 { return c.account }

func (c *fakeSubscriptionChanges) CountCatalogChanges() uint64 { return c.catalog }

func TestGetStatus_TellsHowManyTimesTheAccountAndTheCatalogChanged(t *testing.T) {
	t.Parallel()
	identity, changes := &fakeIdentity{}, &fakeSubscriptionChanges{account: 3, catalog: 2}
	statuses := &fakeStatuses{statuses: map[domain.VaultID]ports.Status{}, errs: map[domain.VaultID]error{}}
	use := NewGetStatus(Deps{Identity: identity, Subscription: changes, Host: &fakeHost{}, Statuses: statuses})

	if got, err := use.Execute(t.Context()); err != nil || got.SubscriptionChanges != 3 || got.CatalogChanges != 2 {
		t.Errorf("Execute = (%+v, %v), want 3 changes of the account and 2 of the catalog", got, err)
	}

	identity.err = session.ErrNoIdentity
	if got, err := use.Execute(t.Context()); err != nil || got.SubscriptionChanges != 0 || got.CatalogChanges != 0 {
		t.Errorf("Execute without identity = (%+v, %v), want no changes", got, err)
	}
}

func TestGetStatus_CountsNoChangeWithoutTheirSource(t *testing.T) {
	statuses := &fakeStatuses{statuses: map[domain.VaultID]ports.Status{}, errs: map[domain.VaultID]error{}}
	use := NewGetStatus(Deps{Identity: &fakeIdentity{}, Host: &fakeHost{}, Statuses: statuses})

	got, err := use.Execute(t.Context())
	if err != nil || got.SubscriptionChanges != 0 || got.CatalogChanges != 0 {
		t.Errorf("Execute() = (%+v, %v), want no change counted", got, err)
	}
}

func TestGetStatus_CountsTheConflictsOfTheVaultsAfterOneWhoseStatusCannotBeRead(t *testing.T) {
	statuses := &fakeStatuses{
		statuses: map[domain.VaultID]ports.Status{"lectures": {ConflictCount: 3}},
		errs:     map[domain.VaultID]error{"journal": errors.New("the status cannot be read")},
	}
	host := &fakeHost{vaults: []domain.Vault{{ID: "journal"}, {ID: "lectures"}}}
	use := NewGetStatus(Deps{Identity: &fakeIdentity{}, Host: host, Statuses: statuses})

	if got, err := use.Execute(t.Context()); err != nil || got.ConflictCount != 3 {
		t.Errorf("Execute() = (%+v, %v), want the 3 conflicts of lectures", got, err)
	}
}

func TestGetStatus_ReturnsTheCancelOfItsContextWhileItCountsTheConflicts(t *testing.T) {
	statuses := &fakeStatuses{statuses: map[domain.VaultID]ports.Status{"journal": {ConflictCount: 3}}, errs: map[domain.VaultID]error{}}
	host := &fakeHost{vaults: []domain.Vault{{ID: "journal"}}}
	use := NewGetStatus(Deps{Identity: &fakeIdentity{}, Host: host, Statuses: statuses})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if got, err := use.Execute(ctx); !errors.Is(err, context.Canceled) || got != (Status{}) {
		t.Errorf("Execute() = (%+v, %v), want context.Canceled", got, err)
	}
}
