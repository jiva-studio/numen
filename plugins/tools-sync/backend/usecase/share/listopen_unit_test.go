package share

import (
	"context"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
)

type fakeVaultLister struct {
	vaults []domain.Vault
	err    error
}

func (f fakeVaultLister) GetVaults(context.Context) ([]domain.Vault, error) { return f.vaults, f.err }

func TestListOpenShares_Execute(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("boom")
	var key [32]byte
	key[0] = 7
	keys := domainshare.Keys{}.Add(0, key)
	open := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	closed := []byte{2, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}

	t.Run("lists the open shares and leaves the closed ones", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		addActiveShareFixture(t, env, open, "Docs", 0, keys, nil, domainshare.PhaseActive)
		created := env.makeSignedLogEntry(t, closed, 1, 0, domainshare.LogCreate, "Notes", keys, nil)
		ended := env.makeSignedLogEntry(t, closed, 2, 0, domainshare.LogClose, "Notes", keys, nil)
		env.shares.summaries = append(env.shares.summaries, domainshare.Summary{ShareRootID: closed, VaultID: env.remote, HeadVersion: 2})
		env.shares.logs[hex.EncodeToString(closed)] = []*domainshare.LogEntry{created, ended}

		listed, err := NewListOpenShares(env.deps, fakeVaultLister{vaults: []domain.Vault{{ID: unitShareVault}}}).Execute(t.Context())
		if err != nil {
			t.Fatalf("Execute err = %v", err)
		}
		if len(listed) != 1 || listed[0].VaultID != unitShareVault || listed[0].Root.Folder != "Docs" {
			t.Fatalf("listed = %+v, want the open share Docs of the vault", listed)
		}
	})

	t.Run("lists nothing for a vault with no shares", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		listed, err := NewListOpenShares(env.deps, fakeVaultLister{vaults: []domain.Vault{{ID: unitShareVault}}}).Execute(t.Context())
		if err != nil || listed == nil || len(listed) != 0 {
			t.Fatalf("got (%+v, %v), want an empty list", listed, err)
		}
	})

	t.Run("propagates the errors of the vaults and of the shares", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		if _, err := NewListOpenShares(env.deps, fakeVaultLister{err: sentinel}).Execute(t.Context()); !errors.Is(err, sentinel) {
			t.Fatalf("vaults err = %v, want %v", err, sentinel)
		}
		env.shares.listErr = sentinel
		if _, err := NewListOpenShares(env.deps, fakeVaultLister{vaults: []domain.Vault{{ID: unitShareVault}}}).Execute(t.Context()); !errors.Is(err, sentinel) {
			t.Fatalf("shares err = %v, want %v", err, sentinel)
		}
	})
}
