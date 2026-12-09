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

type fakeChain struct{ err error }

func (c *fakeChain) GetAccountChain(context.Context) ([]byte, error) { return nil, c.err }
func (c *fakeChain) SendAccountChain(context.Context) error          { return c.err }
func (c *fakeChain) AppendChain(_ context.Context, chain []byte) ([]byte, error) {
	return chain, c.err
}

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
	identity, chain := &fakeIdentity{}, &fakeChain{}
	host := &fakeHost{}
	statuses := &fakeStatuses{statuses: map[domain.VaultID]ports.Status{}, errs: map[domain.VaultID]error{}}
	use := NewGetStatus(Deps{Identity: identity, Chain: chain, Host: host, Statuses: statuses})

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

	chain.err = session.ErrUnreachable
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
