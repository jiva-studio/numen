package accountdata_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/accountdata"
)

// lostReply is a server that deletes the account at the first call and whose answer is lost: the device hears nothing,
// and every later call is refused, as the server ended the sessions of the account.
type lostReply struct{ calls int }

func (s *lostReply) DeleteAccount(context.Context, []byte, []byte) error {
	s.calls++
	if s.calls == 1 {
		return session.ErrUnreachable
	}
	return session.ErrUnauthenticated
}

func (*lostReply) ExportAccount(context.Context) ([]byte, error) { return nil, nil }

func TestDeleteCloudData_FinishesOnThisDeviceWhenTheAnswerOfTheServerIsLost(t *testing.T) {
	t.Parallel()
	device := &vaults{links: map[domain.VaultID]error{"here": nil}}
	choice, deleted := &choices{chosen: []string{account}}, &deletion{}
	deps := accountdata.Deps{
		Identity: identity{}, Challenges: challenges{}, Account: &lostReply{}, Deletion: deleted, Choice: choice, Vaults: device, Links: device,
	}

	if err := accountdata.NewDeleteCloudData(deps).Execute(t.Context()); err != nil {
		t.Fatalf("Execute = %v, want the deletion the server made finished on this device", err)
	}

	if !slices.Equal(device.forgotten, []domain.VaultID{"here"}) {
		t.Errorf("forgotten = %v, want the vault linked to the server", device.forgotten)
	}
	if isChosen, _ := choice.IsChosen(t.Context(), account); isChosen {
		t.Error("Numen Sync is still chosen for the deleted account")
	}
	if !deleted.IsDeleted() {
		t.Error("the deletion is not recorded")
	}
}

// stuckVaults are vaults of this device of which one cannot be forgotten.
type stuckVaults struct {
	vaults
	stuck domain.VaultID
}

var errStuck = errors.New("the links file of the vault cannot be written")

func (v *stuckVaults) ForgetVault(ctx context.Context, id domain.VaultID) error {
	if id == v.stuck {
		return errStuck
	}
	return v.vaults.ForgetVault(ctx, id)
}

func TestDeleteCloudData_ForgetsTheOtherLinksPastAVaultThatCannotBeForgotten(t *testing.T) {
	t.Parallel()
	device := &stuckVaults{vaults: vaults{links: map[domain.VaultID]error{"here": nil, "plain": nil}}, stuck: "here"}
	deps := accountdata.Deps{
		Identity: identity{}, Challenges: challenges{}, Account: server{}, Deletion: &deletion{}, Choice: &choices{chosen: []string{account}},
		Vaults: device, Links: device,
	}

	err := accountdata.NewDeleteCloudData(deps).Execute(t.Context())

	if !errors.Is(err, errStuck) {
		t.Errorf("Execute = %v, want the failure of the vault that was not forgotten", err)
	}
	if !slices.Equal(device.forgotten, []domain.VaultID{"plain"}) {
		t.Errorf("forgotten = %v, want the other linked vault forgotten as well", device.forgotten)
	}
}
