package prepare

import (
	"context"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// sameKeys is a vault whose keys match the catalog of the server.
type sameKeys struct{}

func (sameKeys) Execute(context.Context, domain.VaultID) (bool, error) { return false, nil }

const restoreID = "restore-1"

// keyServer is a server whose pulls answer in turn from results, and notes the steps a preparation took.
type keyServer struct {
	results      []restore.PullResult
	pulls        int
	isKeyChanged bool
	isKeysFresh  bool
	steps        []string
}

func (s *keyServer) Sweep(context.Context, domain.VaultID) error              { return nil }
func (s *keyServer) HasPending(context.Context, domain.VaultID) (bool, error) { return false, nil }
func (s *keyServer) GetRestoreID(context.Context) ([]byte, error)             { return []byte(restoreID), nil }
func (s *keyServer) ForgetVault(context.Context, domain.VaultID) error        { return nil }
func (s *keyServer) Settle(_ context.Context, _ domain.VaultID, err error) error {
	return err
}
func (s *keyServer) Report(context.Context, health.Item) error { return nil }
func (s *keyServer) Clear(context.Context, string) error       { return nil }

func (s *keyServer) Execute(context.Context, ports.PullInput) (restore.PullResult, error) {
	s.steps = append(s.steps, "pull")
	result := s.results[min(s.pulls, len(s.results)-1)]
	s.pulls++
	return result, nil
}

type keyServerAccount struct{ server *keyServer }

func (r keyServerAccount) Execute(context.Context) error {
	r.server.steps = append(r.server.steps, "account")
	return nil
}

type keyServerKeys struct{ server *keyServer }

func (r keyServerKeys) Execute(ctx context.Context, _ domain.VaultID) (bool, error) {
	r.server.steps = append(r.server.steps, "keys")
	r.server.isKeysFresh = ports.IsFreshAsked(ctx)
	return r.server.isKeyChanged, nil
}

type keyServerVault struct{ server *keyServer }

func (r keyServerVault) Execute(context.Context, domain.VaultID) error {
	r.server.steps = append(r.server.steps, "vault")
	return nil
}

func newKeyPrepare(server *keyServer) *Prepare {
	return NewPrepare(Deps{
		Sweep: server, Pauses: server, Pull: server, Epochs: server, RecoverAccount: keyServerAccount{server: server},
		Keys: keyServerKeys{server: server}, RecoverVault: keyServerVault{server: server}, Forget: server, Register: noRegistrar{},
		Settle: server, Health: server, Unrestored: noUnrestored{},
	})
}

func TestPrepare_PullsAgainWhenTheKeysOfTheServerOpenAHeldRevision(t *testing.T) {
	t.Parallel()
	server := &keyServer{results: []restore.PullResult{{Verdict: restore.Same, Unverified: 1}, {Verdict: restore.Same}}, isKeyChanged: true}

	pulled, isReady, err := newKeyPrepare(server).Execute(t.Context(), ports.PullInput{VaultID: "vault"})

	if err != nil || !isReady || pulled.Unverified != 0 {
		t.Fatalf("prepare = %+v, ready %v, %v; want the revision opened by the second pull", pulled, isReady, err)
	}
	if !slices.Equal(server.steps, []string{"pull", "keys", "pull"}) || !server.isKeysFresh {
		t.Errorf("steps = %v, keys read fresh %v; want the keys read from the server between two pulls", server.steps, server.isKeysFresh)
	}
}

func TestPrepare_KeepsTheUnverifiedRevisionWhenTheKeysOfTheServerAreTheSame(t *testing.T) {
	t.Parallel()
	server := &keyServer{results: []restore.PullResult{{Verdict: restore.Same, Unverified: 1}}}

	pulled, isReady, err := newKeyPrepare(server).Execute(t.Context(), ports.PullInput{VaultID: "vault"})

	if err != nil || !isReady || pulled.Unverified != 1 || !slices.Equal(server.steps, []string{"pull", "keys"}) {
		t.Errorf("prepare = %+v, ready %v, %v, steps %v; want one pull that reports the revision", pulled, isReady, err, server.steps)
	}
}

func TestPrepare_ReadsNoKeysAfterAPullThatOpenedEveryRevision(t *testing.T) {
	t.Parallel()
	server := &keyServer{results: []restore.PullResult{{Verdict: restore.Same}}}

	if _, _, err := newKeyPrepare(server).Execute(t.Context(), ports.PullInput{VaultID: "vault"}); err != nil || !slices.Equal(server.steps, []string{"pull"}) {
		t.Errorf("steps = %v, %v; want one pull", server.steps, err)
	}
}

func TestPrepare_SettlesTheKeysOfTheVaultBeforeItSendsItsNotesAgain(t *testing.T) {
	t.Parallel()
	server := &keyServer{results: []restore.PullResult{{Verdict: restore.Changed, EpochID: []byte(restoreID)}, {Verdict: restore.Same}}}

	_, isReady, err := newKeyPrepare(server).Execute(t.Context(), ports.PullInput{VaultID: "vault"})

	if err != nil || !isReady {
		t.Fatalf("prepare = ready %v, %v; want the vault recovered", isReady, err)
	}
	if !slices.Equal(server.steps, []string{"pull", "account", "keys", "vault", "pull"}) || !server.isKeysFresh {
		t.Errorf("steps = %v, keys read fresh %v; want the keys settled between the account and the notes", server.steps, server.isKeysFresh)
	}
}
