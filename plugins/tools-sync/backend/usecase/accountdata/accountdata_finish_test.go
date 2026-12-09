package accountdata_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/accountdata"
)

// lostReply is a server that deletes the account at the first call and whose answer is lost: the device receives nothing,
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
	if isChosen, err := choice.IsChosen(t.Context(), account); err != nil || isChosen {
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

// marks are the deletions that wait, per account.
type marks struct{ pending []string }

func (m *marks) MarkDeletion(_ context.Context, of string) error {
	if !slices.Contains(m.pending, of) {
		m.pending = append(m.pending, of)
	}
	return nil
}

func (m *marks) IsDeletionPending(_ context.Context, of string) (bool, error) {
	return slices.Contains(m.pending, of), nil
}

func (m *marks) ClearDeletion(_ context.Context, of string) error {
	m.pending = slices.DeleteFunc(m.pending, func(one string) bool { return one == of })
	return nil
}

// countingServer answers every deletion with err and counts the calls.
type countingServer struct {
	err   error
	calls int
}

func (s *countingServer) DeleteAccount(context.Context, []byte, []byte) error {
	s.calls++
	return s.err
}

func (*countingServer) ExportAccount(context.Context) ([]byte, error) { return nil, nil }

func newMarkedDeps(answer *countingServer, waiting *marks, device *vaults) accountdata.Deps {
	return accountdata.Deps{
		Identity: identity{}, Challenges: challenges{}, Account: answer, Deletion: &deletion{}, Choice: &choices{chosen: []string{account}},
		Vaults: device, Links: device, Marks: waiting,
	}
}

func TestDeleteCloudData_KeepsTheDeletionWaitingWhileTheServerDoesNotAnswer(t *testing.T) {
	t.Parallel()
	waiting, device := &marks{}, &vaults{links: map[domain.VaultID]error{"here": nil}}

	err := accountdata.NewDeleteCloudData(newMarkedDeps(&countingServer{err: session.ErrUnreachable}, waiting, device)).Execute(t.Context())

	if !errors.Is(err, session.ErrUnreachable) {
		t.Fatalf("Execute = %v, want ErrUnreachable", err)
	}
	if !slices.Equal(waiting.pending, []string{account}) {
		t.Errorf("waiting deletions = %v, want the account kept for the next start", waiting.pending)
	}
	if len(device.forgotten) != 0 {
		t.Errorf("forgotten = %v, want the links kept while the deletion is not known", device.forgotten)
	}
}

func TestDeleteCloudData_DropsTheWaitingDeletionWhenTheServerRefusesIt(t *testing.T) {
	t.Parallel()
	refused := errors.New("the subscription cannot be canceled")
	waiting := &marks{}

	err := accountdata.NewDeleteCloudData(newMarkedDeps(&countingServer{err: refused}, waiting, &vaults{})).Execute(t.Context())

	if !errors.Is(err, refused) {
		t.Fatalf("Execute = %v, want the refusal", err)
	}
	if len(waiting.pending) != 0 {
		t.Errorf("waiting deletions = %v, want none: the server answered", waiting.pending)
	}
}

func TestFinishCloudDeletion_FinishesTheDeletionThatWaitsAfterARestart(t *testing.T) {
	t.Parallel()
	waiting, device := &marks{pending: []string{account}}, &vaults{links: map[domain.VaultID]error{"here": nil}}
	deps := newMarkedDeps(&countingServer{err: session.ErrUnauthenticated}, waiting, device)

	if err := accountdata.NewFinishCloudDeletion(deps).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(device.forgotten, []domain.VaultID{"here"}) {
		t.Errorf("forgotten = %v, want the vault linked to the deleted account", device.forgotten)
	}
	if len(waiting.pending) != 0 {
		t.Errorf("waiting deletions = %v, want none once finished", waiting.pending)
	}
}

func TestFinishCloudDeletion_AsksNothingWhereNoDeletionWaits(t *testing.T) {
	t.Parallel()
	answer, device := &countingServer{err: nil}, &vaults{links: map[domain.VaultID]error{"here": nil}}

	if err := accountdata.NewFinishCloudDeletion(newMarkedDeps(answer, &marks{}, device)).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if answer.calls != 0 || len(device.forgotten) != 0 {
		t.Errorf("the server was asked %d times and %v forgotten, want nothing", answer.calls, device.forgotten)
	}
}

func TestDeleteCloudData_KeepsTheDeletionWaitingWhenTheCallIsCanceled(t *testing.T) {
	t.Parallel()
	waiting := &marks{}

	err := accountdata.NewDeleteCloudData(newMarkedDeps(&countingServer{err: context.Canceled}, waiting, &vaults{})).Execute(t.Context())

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Execute = %v, want the cancellation", err)
	}
	if !slices.Equal(waiting.pending, []string{account}) {
		t.Errorf("waiting deletions = %v, want the account kept: the server may have deleted it", waiting.pending)
	}
}

// laterDeletion is a clock whose first wait passes while the person deletes the cloud data and the server does not
// answer; its second wait ends the loop.
type laterDeletion struct {
	waiting *marks
	waits   int
}

func (*laterDeletion) Now() time.Time { return time.Time{} }

func (c *laterDeletion) Wait(context.Context, time.Duration) error {
	c.waits++
	if c.waits == 1 {
		c.waiting.pending = append(c.waiting.pending, account)
		return nil
	}
	return context.Canceled
}

func TestFinishLoop_FinishesADeletionMarkedAfterTheStart(t *testing.T) {
	t.Parallel()
	waiting, device := &marks{}, &vaults{links: map[domain.VaultID]error{"here": nil}}
	deps := newMarkedDeps(&countingServer{err: session.ErrUnauthenticated}, waiting, device)

	err := accountdata.NewFinishLoop(accountdata.NewFinishCloudDeletion(deps), &laterDeletion{waiting: waiting, waits: 0}).Execute(t.Context())

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Execute = %v, want the end of the clock", err)
	}
	if !slices.Equal(device.forgotten, []domain.VaultID{"here"}) || len(waiting.pending) != 0 {
		t.Errorf("forgotten = %v, waiting = %v; want the deletion finished", device.forgotten, waiting.pending)
	}
}

// limitedChallenges is a server that refuses the challenge of a deletion to keep its limits.
type limitedChallenges struct{ challenges }

func (limitedChallenges) GetAccountDeleteChallenge(context.Context, []byte) (session.Challenge, error) {
	return session.Challenge{}, session.ErrRateLimited
}

func TestFinishCloudDeletion_KeepsTheDeletionWaitingWhileTheServerLimitsTheCalls(t *testing.T) {
	t.Parallel()
	waiting, device := &marks{pending: []string{account}}, &vaults{links: map[domain.VaultID]error{"here": nil}}
	deps := newMarkedDeps(&countingServer{err: nil}, waiting, device)
	deps.Challenges = limitedChallenges{}

	err := accountdata.NewFinishCloudDeletion(deps).Execute(t.Context())

	if !errors.Is(err, session.ErrRateLimited) {
		t.Fatalf("Execute = %v, want ErrRateLimited", err)
	}
	if !slices.Equal(waiting.pending, []string{account}) {
		t.Errorf("waiting deletions = %v, want the account kept: the limit says nothing of the deletion", waiting.pending)
	}
}

func TestDeleteCloudData_FinishesAWaitingDeletionWhenThePersonDeletesAgain(t *testing.T) {
	t.Parallel()
	waiting, device := &marks{pending: []string{account}}, &vaults{links: map[domain.VaultID]error{"here": nil}}

	err := accountdata.NewDeleteCloudData(newMarkedDeps(&countingServer{err: session.ErrUnauthenticated}, waiting, device)).Execute(t.Context())

	if err != nil {
		t.Fatalf("Execute = %v, want the deletion finished: the server refuses the session of the deleted account", err)
	}
	if !slices.Equal(device.forgotten, []domain.VaultID{"here"}) || len(waiting.pending) != 0 {
		t.Errorf("forgotten = %v, waiting = %v; want the deletion finished", device.forgotten, waiting.pending)
	}
}
