package prepare

import (
	"context"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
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

// restoredServer is a server that says it was restored: its signed announcement names announced, and the recovery of the
// account ends with err.
type restoredServer struct {
	*keyServer
	announced []byte
	err       error
	warnings  map[string]string
}

func newRestoredServer(announced []byte, err error) *restoredServer {
	return &restoredServer{
		keyServer: &keyServer{results: []restore.PullResult{{Verdict: restore.Changed, EpochID: []byte(restoreID)}, {Verdict: restore.Same}}},
		announced: announced, err: err, warnings: map[string]string{},
	}
}

func (s *restoredServer) GetRestoreID(ctx context.Context) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return s.announced, nil
}

func (s *restoredServer) Report(ctx context.Context, item health.Item) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.warnings[item.Key] = item.Text
	return nil
}

func (s *restoredServer) Clear(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	delete(s.warnings, key)
	return nil
}

func (s *restoredServer) ForgetVault(ctx context.Context, _ domain.VaultID) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.steps = append(s.steps, "forget")
	return nil
}

type restoredAccount struct{ server *restoredServer }

func (r restoredAccount) Execute(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.server.steps = append(r.server.steps, "account")
	return r.server.err
}

type restoredRegistrar struct{ server *restoredServer }

func (r restoredRegistrar) Execute(ctx context.Context, _ domain.VaultID) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.server.steps = append(r.server.steps, "register")
	return nil
}

func newRestoredPrepare(server *restoredServer) *Prepare {
	return NewPrepare(Deps{
		Sweep: server, Pauses: server, Pull: server, Epochs: server, RecoverAccount: restoredAccount{server: server},
		Keys: keyServerKeys{server: server.keyServer}, RecoverVault: keyServerVault{server: server.keyServer}, Forget: server,
		Register: restoredRegistrar{server: server}, Settle: server, Health: server, Unrestored: noUnrestored{},
	})
}

func TestPrepare_ClearsTheWarningsOfARestoreOnceTheServerIsBack(t *testing.T) {
	t.Parallel()
	for name, results := range map[string][]restore.PullResult{
		"the server is where it was": {{Verdict: restore.Same}},
		"the restore is announced":   {{Verdict: restore.Changed, EpochID: []byte(restoreID)}, {Verdict: restore.Same}},
	} {
		server := newRestoredServer([]byte(restoreID), nil)
		server.results = results
		for _, key := range []string{keyWentBack, keyEpochUntrusted, keyDiverged} {
			server.warnings[healthkey.Create(key, "vault")] = "a warning of an earlier pass"
		}

		_, isReady, err := newRestoredPrepare(server).Execute(t.Context(), ports.PullInput{VaultID: "vault"})

		if err != nil || !isReady || len(server.warnings) != 0 {
			t.Errorf("%s: prepare = ready %v, %v, warnings %v; want the pass to go on with no warning", name, isReady, err, server.warnings)
		}
	}
}

func TestPrepare_StopsWithAWarningAtARestoreTheAnnouncementDoesNotConfirm(t *testing.T) {
	t.Parallel()
	for name, announced := range map[string][]byte{"no announcement": nil, "another restore": []byte("restore-2")} {
		server := newRestoredServer(announced, nil)

		_, isReady, err := newRestoredPrepare(server).Execute(t.Context(), ports.PullInput{VaultID: "vault"})

		if err != nil || isReady || !slices.Equal(server.steps, []string{"pull"}) {
			t.Errorf("%s: prepare = ready %v, %v, steps %v; want no recovery and nothing sent", name, isReady, err, server.steps)
		}
		if got := server.warnings[healthkey.Create(keyEpochUntrusted, "vault")]; got != textEpochMismatch {
			t.Errorf("%s: warning = %q, want %q", name, got, textEpochMismatch)
		}
	}
}

func TestPrepare_StopsWithAWarningWhenTheRecoveryOfTheAccountStops(t *testing.T) {
	t.Parallel()
	for _, one := range []struct {
		err       error
		key, text string
	}{
		{err: restore.ErrEpochUntrusted, key: keyEpochUntrusted, text: textEpochUntrusted},
		{err: restore.ErrDiverged, key: keyDiverged, text: textDiverged},
	} {
		server := newRestoredServer([]byte(restoreID), one.err)

		_, isReady, err := newRestoredPrepare(server).Execute(t.Context(), ports.PullInput{VaultID: "vault"})

		if err != nil || isReady || !slices.Equal(server.steps, []string{"pull", "account"}) {
			t.Errorf("%v: prepare = ready %v, %v, steps %v; want nothing after the recovery of the account", one.err, isReady, err, server.steps)
		}
		if got := server.warnings[healthkey.Create(one.key, "vault")]; got != one.text {
			t.Errorf("%v: warning = %q, want %q", one.err, got, one.text)
		}
	}
}

func TestPrepare_RegistersTheVaultAgainWhenTheCachedCatalogIsOfAnotherIdentity(t *testing.T) {
	t.Parallel()
	server := newRestoredServer([]byte(restoreID), restore.ErrForeignJournal)

	_, isReady, err := newRestoredPrepare(server).Execute(t.Context(), ports.PullInput{VaultID: "vault"})

	if err != nil || !isReady {
		t.Fatalf("prepare = ready %v, %v; want the vault ready", isReady, err)
	}
	if want := []string{"pull", "account", "forget", "register", "pull"}; !slices.Equal(server.steps, want) {
		t.Errorf("steps = %v, want %v", server.steps, want)
	}
}
