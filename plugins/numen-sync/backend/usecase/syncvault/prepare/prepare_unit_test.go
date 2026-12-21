package prepare

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// deletedVault is a server that deleted the vault until the account is recovered, and notes whether each recovery read
// the server.
type deletedVault struct {
	isRecovered    bool
	isAccountFresh bool
	isVaultFresh   bool
}

func (s *deletedVault) Sweep(context.Context, domain.VaultID) error              { return nil }
func (s *deletedVault) HasPending(context.Context, domain.VaultID) (bool, error) { return false, nil }
func (s *deletedVault) GetRestoreID(context.Context) ([]byte, error)             { return nil, nil }
func (s *deletedVault) ForgetVault(context.Context, domain.VaultID) error        { return nil }
func (s *deletedVault) Settle(_ context.Context, _ domain.VaultID, err error) error {
	return err
}
func (s *deletedVault) Report(context.Context, health.Item) error { return nil }
func (s *deletedVault) Clear(context.Context, string) error       { return nil }

func (s *deletedVault) Execute(context.Context, ports.PullInput) (restore.PullResult, error) {
	if !s.isRecovered {
		return restore.PullResult{}, vaultlink.ErrNoVault
	}
	return restore.PullResult{Verdict: restore.Same}, nil
}

type accountRecovery struct{ server *deletedVault }

func (r accountRecovery) Execute(ctx context.Context) error {
	r.server.isAccountFresh = ports.IsFreshAsked(ctx)
	return nil
}

type vaultRecovery struct{ server *deletedVault }

func (r vaultRecovery) Execute(ctx context.Context, _ domain.VaultID) error {
	r.server.isVaultFresh, r.server.isRecovered = ports.IsFreshAsked(ctx), true
	return nil
}

type noRegistrar struct{}

func (noRegistrar) Execute(context.Context, domain.VaultID) error { return nil }

type noUnrestored struct{}

func (noUnrestored) Execute(context.Context, domain.VaultID) error { return nil }

func TestPrepare_RecoversAVaultTheServerDeletedWithTheAccountReadFromTheServer(t *testing.T) {
	t.Parallel()
	server := &deletedVault{}
	u := NewPrepare(Deps{
		Sweep: server, Pauses: server, Pull: server, Epochs: server, RecoverAccount: accountRecovery{server: server},
		Keys: sameKeys{}, RecoverVault: vaultRecovery{server: server}, Forget: server, Register: noRegistrar{}, Settle: server, Health: server,
		Unrestored: noUnrestored{},
	})

	_, isReady, err := u.Execute(t.Context(), ports.PullInput{VaultID: "vault"})

	if err != nil || !isReady {
		t.Fatalf("prepare = ready %v, %v; want the vault recovered and ready", isReady, err)
	}
	if !server.isAccountFresh || !server.isVaultFresh {
		t.Errorf("recovery read the server: account %v, vault %v; want both, not the answers kept for the passes", server.isAccountFresh, server.isVaultFresh)
	}
}
