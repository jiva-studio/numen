package accountdata_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/accountdata"
)

const account = "acct-1"

type identity struct{}

func (identity) GetPublicIdentity(context.Context) (session.Identity, error) {
	return session.Identity{AccountFingerprint: account, DeviceSignKey: []byte("device")}, nil
}

func (identity) SignAsDevice(_ context.Context, message []byte) ([]byte, error) {
	return append([]byte("sig:"), message...), nil
}

type challenges struct{}

func (challenges) GetAccountDeleteChallenge(context.Context, []byte) (session.Challenge, error) {
	return session.Challenge{ID: []byte("id"), Message: []byte("delete")}, nil
}

func (challenges) GetVaultDeleteChallenge(context.Context, []byte, []byte) (session.Challenge, error) {
	return session.Challenge{}, nil
}

type server struct{ err error }

func (s server) DeleteAccount(context.Context, []byte, []byte) error { return s.err }

func (server) ExportAccount(context.Context) ([]byte, error) { return nil, nil }

type deletion struct{ isDeleted bool }

func (d *deletion) IsDeleted() bool { return d.isDeleted }

func (d *deletion) SetDeleted() { d.isDeleted = true }

// choices is the choice of Numen Sync of this device, per account.
type choices struct{ chosen []string }

func (c *choices) IsChosen(_ context.Context, of string) (bool, error) {
	return slices.Contains(c.chosen, of), nil
}

func (c *choices) Choose(_ context.Context, of string) error {
	if !slices.Contains(c.chosen, of) {
		c.chosen = append(c.chosen, of)
	}
	return nil
}

func (c *choices) Clear(_ context.Context, of string) error {
	c.chosen = slices.DeleteFunc(c.chosen, func(one string) bool { return one == of })
	return nil
}

func TestDeleteCloudData_ClearsTheChoiceOfNumenSyncAfterTheServerDeletedTheAccount(t *testing.T) {
	t.Parallel()
	choice := &choices{chosen: []string{account, "acct-2"}}
	deps := accountdata.Deps{Identity: identity{}, Challenges: challenges{}, Account: server{}, Deletion: &deletion{}, Choice: choice}

	if err := accountdata.NewDeleteCloudData(deps).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if isChosen, err := choice.IsChosen(t.Context(), account); err != nil || isChosen {
		t.Error("Numen Sync is still chosen for the deleted account, want the choice cleared")
	}
	if isChosen, err := choice.IsChosen(t.Context(), "acct-2"); err != nil || !isChosen {
		t.Error("the choice of another account was cleared, want it kept")
	}
}

func TestDeleteCloudData_KeepsTheChoiceWhenTheServerRefusesTheDeletion(t *testing.T) {
	t.Parallel()
	refused := errors.New("the server is away")
	choice := &choices{chosen: []string{account}}
	deps := accountdata.Deps{Identity: identity{}, Challenges: challenges{}, Account: server{err: refused}, Deletion: &deletion{}, Choice: choice}

	if err := accountdata.NewDeleteCloudData(deps).Execute(t.Context()); !errors.Is(err, refused) {
		t.Fatalf("Execute = %v, want the refusal", err)
	}

	if isChosen, err := choice.IsChosen(t.Context(), account); err != nil || !isChosen {
		t.Error("the choice was cleared although the account was not deleted, want it kept")
	}
}

// vaults are the vaults of this device and their links: a vault with no entry in links is not connected.
type vaults struct {
	ports.Host
	links     map[domain.VaultID]error
	forgotten []domain.VaultID
}

func (v *vaults) GetVaults(context.Context) ([]domain.Vault, error) {
	return []domain.Vault{{ID: "here"}, {ID: "elsewhere"}, {ID: "plain"}}, nil
}

func (v *vaults) ReadLink(_ context.Context, id domain.VaultID) (vaultlink.Link, error) {
	err, isLinked := v.links[id]
	if !isLinked {
		return vaultlink.Link{}, vaultlink.ErrNotConnected
	}
	return vaultlink.Link{RemoteVaultID: string(id)}, err
}

func (v *vaults) ForgetVault(_ context.Context, id domain.VaultID) error {
	v.forgotten = append(v.forgotten, id)
	return nil
}

func (v *vaults) LockVault(context.Context, domain.VaultID) (func(), error) { return func() {}, nil }

func TestDeleteCloudData_ForgetsOnlyTheVaultsLinkedToTheServer(t *testing.T) {
	t.Parallel()
	device := &vaults{links: map[domain.VaultID]error{"here": nil, "elsewhere": vaultlink.ErrOtherServer}}
	deps := accountdata.Deps{
		Identity: identity{}, Challenges: challenges{}, Account: server{}, Deletion: &deletion{}, Choice: &choices{},
		Vaults: device, Links: device,
	}

	if err := accountdata.NewDeleteCloudData(deps).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(device.forgotten, []domain.VaultID{"here"}) {
		t.Errorf("forgotten = %v, want only the vault linked to the server", device.forgotten)
	}
}
