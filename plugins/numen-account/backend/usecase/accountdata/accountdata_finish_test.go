package accountdata_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/accountdata"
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
	deleted := &deletion{}
	deps := accountdata.Deps{Identity: identity{}, Challenges: challenges{}, Account: &lostReply{}, Deletion: deleted}

	if err := accountdata.NewDeleteCloudData(deps).Execute(t.Context()); err != nil {
		t.Fatalf("Execute = %v, want the deletion the server made finished on this device", err)
	}

	if !deleted.IsDeleted() {
		t.Error("the deletion is not recorded")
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

func newMarkedDeps(answer *countingServer, waiting *marks, deleted *deletion) accountdata.Deps {
	return accountdata.Deps{Identity: identity{}, Challenges: challenges{}, Account: answer, Deletion: deleted, Marks: waiting}
}

func TestDeleteCloudData_KeepsTheDeletionWaitingWhileTheServerDoesNotAnswer(t *testing.T) {
	t.Parallel()
	for name, waiting := range map[string]*marks{
		"the first deletion":     {},
		"a deletion that waited": {pending: []string{account}},
	} {
		device := &deletion{}

		err := accountdata.NewDeleteCloudData(newMarkedDeps(&countingServer{err: session.ErrUnreachable}, waiting, device)).Execute(t.Context())

		if !errors.Is(err, session.ErrUnreachable) {
			t.Errorf("%s: Execute = %v, want ErrUnreachable", name, err)
		}
		if !slices.Equal(waiting.pending, []string{account}) {
			t.Errorf("%s: waiting deletions = %v, want the account kept for the next start", name, waiting.pending)
		}
		if device.isDeleted {
			t.Errorf("%s: the deletion is recorded, want nothing recorded while it is not known", name)
		}
	}
}

func TestDeleteCloudData_DropsTheWaitingDeletionWhenTheServerRefusesIt(t *testing.T) {
	t.Parallel()
	refused := errors.New("the subscription cannot be canceled")
	for name, hasMarks := range map[string]bool{"a device that keeps marks": true, "a device that keeps no marks": false} {
		waiting, device := &marks{}, &deletion{}
		deps := newMarkedDeps(&countingServer{err: refused}, waiting, device)
		if !hasMarks {
			deps.Marks = nil
		}

		err := accountdata.NewDeleteCloudData(deps).Execute(t.Context())

		if !errors.Is(err, refused) {
			t.Errorf("%s: Execute = %v, want the refusal", name, err)
		}
		if len(waiting.pending) != 0 || device.isDeleted {
			t.Errorf("%s: waiting deletions = %v, deleted = %v; want none: the server answered", name, waiting.pending, device.isDeleted)
		}
	}
}

func TestFinishCloudDeletion_FinishesTheDeletionThatWaitsAfterARestart(t *testing.T) {
	t.Parallel()
	waiting, device := &marks{pending: []string{account}}, &deletion{}
	deps := newMarkedDeps(&countingServer{err: session.ErrUnauthenticated}, waiting, device)

	if err := accountdata.NewFinishCloudDeletion(deps).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if !device.isDeleted {
		t.Errorf("deleted = %v, want the deletion recorded", device.isDeleted)
	}
	if len(waiting.pending) != 0 {
		t.Errorf("waiting deletions = %v, want none once finished", waiting.pending)
	}
}

func TestFinishCloudDeletion_AsksNothingWhereNoDeletionWaits(t *testing.T) {
	t.Parallel()
	answer, device := &countingServer{err: nil}, &deletion{}

	if err := accountdata.NewFinishCloudDeletion(newMarkedDeps(answer, &marks{}, device)).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if answer.calls != 0 || device.isDeleted {
		t.Errorf("the server was asked %d times and deleted = %v, want nothing", answer.calls, device.isDeleted)
	}
}

func TestDeleteCloudData_KeepsTheDeletionWaitingWhenTheCallIsCanceled(t *testing.T) {
	t.Parallel()
	waiting := &marks{}

	err := accountdata.NewDeleteCloudData(newMarkedDeps(&countingServer{err: context.Canceled}, waiting, &deletion{})).Execute(t.Context())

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
	waiting, device := &marks{}, &deletion{}
	deps := newMarkedDeps(&countingServer{err: session.ErrUnauthenticated}, waiting, device)

	err := accountdata.NewFinishLoop(accountdata.NewFinishCloudDeletion(deps), &laterDeletion{waiting: waiting, waits: 0}).Execute(t.Context())

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Execute = %v, want the end of the clock", err)
	}
	if !device.isDeleted || len(waiting.pending) != 0 {
		t.Errorf("deleted = %v, waiting = %v; want the deletion finished", device.isDeleted, waiting.pending)
	}
}

// limitedChallenges is a server that refuses the challenge of a deletion to keep its limits.
type limitedChallenges struct{}

func (limitedChallenges) GetAccountDeleteChallenge(context.Context, []byte) (session.Challenge, error) {
	return session.Challenge{}, session.ErrRateLimited
}

func TestFinishCloudDeletion_KeepsTheDeletionWaitingWhileTheServerLimitsTheCalls(t *testing.T) {
	t.Parallel()
	waiting, device := &marks{pending: []string{account}}, &deletion{}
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
	waiting, device := &marks{pending: []string{account}}, &deletion{}

	err := accountdata.NewDeleteCloudData(newMarkedDeps(&countingServer{err: session.ErrUnauthenticated}, waiting, device)).Execute(t.Context())

	if err != nil {
		t.Fatalf("Execute = %v, want the deletion finished: the server refuses the session of the deleted account", err)
	}
	if !device.isDeleted || len(waiting.pending) != 0 {
		t.Errorf("deleted = %v, waiting = %v; want the deletion finished", device.isDeleted, waiting.pending)
	}
}
