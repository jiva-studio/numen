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

var errLocked = errors.New("the keychain is locked")

// lockedIdentity is a device whose identity cannot be read, or whose key cannot sign.
type lockedIdentity struct {
	identity
	isUnreadable bool
}

func (i lockedIdentity) GetPublicIdentity(ctx context.Context) (session.Identity, error) {
	if i.isUnreadable {
		return session.Identity{}, errLocked
	}
	return i.identity.GetPublicIdentity(ctx)
}

func (lockedIdentity) SignAsDevice(context.Context, []byte) ([]byte, error) { return nil, errLocked }

// brokenMarks are marks of deletions that cannot be read or written.
type brokenMarks struct {
	marks
	readErr error
	markErr error
}

func (m *brokenMarks) IsDeletionPending(ctx context.Context, of string) (bool, error) {
	if m.readErr != nil {
		return false, m.readErr
	}
	return m.marks.IsDeletionPending(ctx, of)
}

func (m *brokenMarks) MarkDeletion(ctx context.Context, of string) error {
	if m.markErr != nil {
		return m.markErr
	}
	return m.marks.MarkDeletion(ctx, of)
}

func TestDeleteCloudData_AsksNoServerWhenThisDeviceCannotPrepareTheDeletion(t *testing.T) {
	t.Parallel()
	unreadable := errors.New("the data file cannot be read")
	unwritable := errors.New("the data file cannot be written")
	for name, one := range map[string]struct {
		identity lockedIdentity
		marks    *brokenMarks
		want     error
	}{
		"an identity that cannot be read": {identity: lockedIdentity{isUnreadable: true}, marks: &brokenMarks{}, want: errLocked},
		"marks that cannot be read":       {identity: lockedIdentity{}, marks: &brokenMarks{readErr: unreadable}, want: unreadable},
		"marks that cannot be written":    {identity: lockedIdentity{}, marks: &brokenMarks{markErr: unwritable}, want: unwritable},
	} {
		answer, device := &countingServer{}, &deletion{}
		deps := accountdata.Deps{Identity: one.identity, Challenges: challenges{}, Account: answer, Deletion: device, Marks: one.marks}

		err := accountdata.NewDeleteCloudData(deps).Execute(t.Context())

		if !errors.Is(err, one.want) || answer.calls != 0 || device.isDeleted || len(one.marks.pending) != 0 {
			t.Errorf("%s: Execute = %v after %d calls, deleted %v, marked %q; want %v and nothing called, deleted or marked", name, err, answer.calls, device.isDeleted, one.marks.pending, one.want)
		}
	}
}

func TestDeleteCloudData_AsksTheServerOnceForAWaitingDeletion(t *testing.T) {
	t.Parallel()
	answer, waiting, device := &countingServer{}, &marks{pending: []string{account}}, &deletion{}

	if err := accountdata.NewDeleteCloudData(newMarkedDeps(answer, waiting, device)).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if answer.calls != 1 || !device.isDeleted {
		t.Errorf("the server was asked %d times and deleted = %v, want one call and the deletion recorded", answer.calls, device.isDeleted)
	}
}

func TestDeleteCloudData_AsksAgainAndKeepsTheDeletionWaitingWhenTheCallRunsOutOfTime(t *testing.T) {
	t.Parallel()
	answer, waiting := &countingServer{err: context.DeadlineExceeded}, &marks{}

	err := accountdata.NewDeleteCloudData(newMarkedDeps(answer, waiting, &deletion{})).Execute(t.Context())

	if !errors.Is(err, context.DeadlineExceeded) || answer.calls != 2 {
		t.Fatalf("Execute = %v after %d calls, want the deadline after a second call", err, answer.calls)
	}
	if !slices.Equal(waiting.pending, []string{account}) {
		t.Errorf("waiting deletions = %v, want the account kept: the server may have deleted it", waiting.pending)
	}
}

func TestDeleteCloudData_KeepsTheDeletionWaitingWhenTheServerLimitsTheDeletion(t *testing.T) {
	t.Parallel()
	waiting := &marks{}

	err := accountdata.NewDeleteCloudData(newMarkedDeps(&countingServer{err: session.RateLimitedError{RetryAfter: time.Minute}}, waiting, &deletion{})).Execute(t.Context())

	if !errors.Is(err, session.ErrRateLimited) {
		t.Fatalf("Execute = %v, want ErrRateLimited", err)
	}
	if !slices.Equal(waiting.pending, []string{account}) {
		t.Errorf("waiting deletions = %v, want the account kept: the limit says nothing of the deletion", waiting.pending)
	}
}

// failingChallenges is a server that rejects the challenge of a deletion.
type failingChallenges struct{}

func (failingChallenges) GetAccountDeleteChallenge(context.Context, []byte) (session.Challenge, error) {
	return session.Challenge{}, errors.New("the server rejected the challenge")
}

func TestDeleteCloudData_KeepsTheDeletionWaitingWhenTheDeletionWasNotSent(t *testing.T) {
	t.Parallel()
	for name, deps := range map[string]func(accountdata.Deps) accountdata.Deps{
		"a rejected challenge":      func(d accountdata.Deps) accountdata.Deps { d.Challenges = failingChallenges{}; return d },
		"a device that cannot sign": func(d accountdata.Deps) accountdata.Deps { d.Identity = lockedIdentity{}; return d },
	} {
		answer, waiting := &countingServer{}, &marks{}

		err := accountdata.NewDeleteCloudData(deps(newMarkedDeps(answer, waiting, &deletion{}))).Execute(t.Context())

		if err == nil || answer.calls != 0 {
			t.Errorf("%s: Execute = %v after %d calls, want an error and no deletion sent", name, err, answer.calls)
		}
		if !slices.Equal(waiting.pending, []string{account}) {
			t.Errorf("%s: waiting deletions = %v, want the account kept", name, waiting.pending)
		}
	}
}

func TestFinishCloudDeletion_DoesNothingOnADeviceThatKeepsNoMarks(t *testing.T) {
	t.Parallel()
	answer := &countingServer{}
	deps := accountdata.Deps{Identity: lockedIdentity{isUnreadable: true}, Challenges: challenges{}, Account: answer, Deletion: &deletion{}}

	if err := accountdata.NewFinishCloudDeletion(deps).Execute(t.Context()); err != nil || answer.calls != 0 {
		t.Errorf("Execute = %v after %d calls, want nothing done", err, answer.calls)
	}
}

func TestFinishCloudDeletion_ReturnsWhatStopsItFromLookingForADeletion(t *testing.T) {
	t.Parallel()
	unreadable := errors.New("the data file cannot be read")
	for name, one := range map[string]struct {
		identity lockedIdentity
		marks    *brokenMarks
		want     error
	}{
		"an identity that cannot be read": {identity: lockedIdentity{isUnreadable: true}, marks: &brokenMarks{marks: marks{pending: []string{account}}}, want: errLocked},
		"marks that cannot be read":       {identity: lockedIdentity{}, marks: &brokenMarks{readErr: unreadable}, want: unreadable},
	} {
		answer := &countingServer{}
		deps := accountdata.Deps{Identity: one.identity, Challenges: challenges{}, Account: answer, Deletion: &deletion{}, Marks: one.marks}

		err := accountdata.NewFinishCloudDeletion(deps).Execute(t.Context())

		if !errors.Is(err, one.want) || answer.calls != 0 {
			t.Errorf("%s: Execute = %v after %d calls, want %v and no call", name, err, answer.calls, one.want)
		}
	}
}

func TestExportAccount_AsksNoServerWhenTheIdentityCannotBeRead(t *testing.T) {
	t.Parallel()
	deps := accountdata.Deps{Identity: lockedIdentity{isUnreadable: true}, Challenges: challenges{}, Account: server{}, Deletion: &deletion{}}

	data, err := accountdata.NewExportAccount(deps).Execute(t.Context())

	if !errors.Is(err, errLocked) || data != nil {
		t.Errorf("ExportAccount = %q, %v; want %v and no document", data, err, errLocked)
	}
}

// cancelingServer ends the context of the loop while it fails to answer the deletion.
type cancelingServer struct{ cancel context.CancelFunc }

func (s cancelingServer) DeleteAccount(context.Context, []byte, []byte) error {
	s.cancel()
	return session.ErrUnreachable
}

func (cancelingServer) ExportAccount(context.Context) ([]byte, error) { return nil, nil }

// contextClock waits for nothing and fails once its context ended.
type contextClock struct{}

func (contextClock) Now() time.Time { return time.Time{} }

func (contextClock) Wait(ctx context.Context, _ time.Duration) error { return ctx.Err() }

func TestFinishLoop_ReturnsTheFailureOfTheLastLookWithTheEndOfItsContext(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	deps := accountdata.Deps{Identity: identity{}, Challenges: challenges{}, Account: cancelingServer{cancel: cancel}, Deletion: &deletion{}, Marks: &marks{pending: []string{account}}}

	err := accountdata.NewFinishLoop(accountdata.NewFinishCloudDeletion(deps), contextClock{}).Execute(ctx)

	if !errors.Is(err, context.Canceled) || !errors.Is(err, session.ErrUnreachable) {
		t.Errorf("Execute = %v, want the end of the context with ErrUnreachable", err)
	}
}

func TestDeleteCloudData_KeepsAWaitingDeletionWhenTheServerStillDoesNotAnswer(t *testing.T) {
	t.Parallel()
	answer, waiting, device := &countingServer{err: session.ErrUnreachable}, &marks{pending: []string{account}}, &deletion{}

	err := accountdata.NewDeleteCloudData(newMarkedDeps(answer, waiting, device)).Execute(t.Context())

	if !errors.Is(err, session.ErrUnreachable) || device.isDeleted || !slices.Equal(waiting.pending, []string{account}) {
		t.Errorf("Execute = %v, deleted %v, waiting %v; want ErrUnreachable, nothing deleted and the deletion kept", err, device.isDeleted, waiting.pending)
	}
}
