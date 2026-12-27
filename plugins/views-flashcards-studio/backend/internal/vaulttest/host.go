package vaulttest

import (
	"cmp"
	"context"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
)

// Host is the vaults of the stub host. A call that names no vault goes to the shown one.
type Host struct {
	shown  *Stub
	vaults map[domain.VaultID]*Stub
}

func newHost(shown *Stub) *Host {
	return &Host{shown: shown, vaults: map[domain.VaultID]*Stub{}}
}

// Hide makes the host show no vault.
func (h *Host) Hide() {
	h.shown = newStub(domain.Vault{ID: "", Name: "", Path: "", ManagedBy: ""}, host.ErrNoVault)
}

// FailVaults makes the list of the vaults return the error.
func (h *Host) FailVaults(err error) { h.shown.calls.fail("GetVaults", err) }

// SetMoves sets the channel that WatchIndexChanges returns for a call that names no vault.
func (h *Host) SetMoves(moves <-chan host.Move) {
	h.shown.index.mu.Lock()
	defer h.shown.index.mu.Unlock()
	h.shown.index.moves = moves
}

func (h *Host) getStub(id domain.VaultID) *Stub {
	if id == "" {
		return h.shown
	}
	if one, isKnown := h.vaults[id]; isKnown {
		return one
	}
	return newStub(domain.Vault{ID: id, Name: "", Path: "", ManagedBy: ""}, host.ErrUnknownVault)
}

// NewVaults returns the function that gives the plugin the vault of an identity.
func NewVaults(on *Host) func(domain.VaultID) ports.HostVault {
	return func(id domain.VaultID) ports.HostVault {
		one := on.getStub(id)
		return ports.HostVault{
			Files: one.files, Writer: one.files, Index: one.index, Notes: one.index, Links: one.index, Cache: one.Store,
			Selector: selector{host: on, stub: one},
		}
	}
}

// NewFolders returns the function that gives the plugin its folder in the store of the vault of an identity.
func NewFolders(on *Host) func(domain.VaultID) ports.HostFolder {
	return func(id domain.VaultID) ports.HostFolder { return on.getStub(id).Store }
}

type selector struct {
	host *Host
	stub *Stub
}

func (s selector) GetVault(ctx context.Context) (domain.Vault, error) {
	if err := s.stub.calls.check(ctx, "GetVault"); err != nil {
		return domain.Vault{}, err
	}
	return s.stub.vault, nil
}

func (s selector) GetVaults(ctx context.Context) ([]domain.Vault, error) {
	if err := s.stub.calls.checkCall(ctx, "GetVaults"); err != nil {
		return nil, err
	}
	out := make([]domain.Vault, 0, len(s.host.vaults))
	for _, one := range s.host.vaults {
		out = append(out, one.vault)
	}
	slices.SortFunc(out, func(a, b domain.Vault) int { return cmp.Compare(a.ID, b.ID) })
	return out, nil
}
