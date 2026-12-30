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

type server struct{}

func (server) DeleteAccount(context.Context, []byte, []byte) error { return nil }

func (server) ExportAccount(context.Context) ([]byte, error) {
	return []byte(`{"account":"acct-1"}`), nil
}

type deletion struct{ isDeleted bool }

func (d *deletion) IsDeleted() bool { return d.isDeleted }

func (d *deletion) SetDeleted() { d.isDeleted = true }

// core records the accounts that were put as deleted.
type core struct {
	deleted []string
	err     error
}

func (c *core) PutAccountDeleted(_ context.Context, of string) error {
	if c.err != nil {
		return c.err
	}
	c.deleted = append(c.deleted, of)
	return nil
}

func TestDeleteCloudData_RecordsTheDeletionAfterTheServerDeletedTheAccount(t *testing.T) {
	t.Parallel()
	deleted := &deletion{}
	deps := accountdata.Deps{Core: &core{}, Identity: identity{}, Challenges: challenges{}, Account: server{}, Deletion: deleted, Marks: &marks{}}

	if err := accountdata.NewDeleteCloudData(deps).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	state, err := accountdata.NewReadState(deps).Execute(t.Context())
	if err != nil || !state.IsDeleted || state.Account != account {
		t.Errorf("state = %+v, %v; want the account deleted", state, err)
	}
}

func TestExportAccount_ReturnsTheDocumentOfTheServer(t *testing.T) {
	t.Parallel()
	deps := accountdata.Deps{Core: &core{}, Identity: identity{}, Challenges: challenges{}, Account: server{}, Deletion: &deletion{}}

	data, err := accountdata.NewExportAccount(deps).Execute(t.Context())

	if err != nil || string(data) != `{"account":"acct-1"}` {
		t.Errorf("ExportAccount = %q, %v; want the document of the server", data, err)
	}
}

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
	deps := accountdata.Deps{Core: &core{}, Identity: identity{}, Challenges: challenges{}, Account: &lostReply{}, Deletion: deleted, Marks: &marks{}}

	if err := accountdata.NewDeleteCloudData(deps).Execute(t.Context()); err != nil {
		t.Fatalf("Execute = %v, want the deletion the server made finished on this device", err)
	}

	if !deleted.IsDeleted() {
		t.Error("the deletion is not recorded")
	}
}

// marks are the deletions that wait for the server and for the core, per account. forgotten are the accounts whose choice of the
// server was forgotten with the confirmation.
type marks struct {
	pending    []string
	confirmed  []string
	forgotten  []string
	confirmErr error
}

func (m *marks) ConfirmDeletion(_ context.Context, of string) error {
	if m.confirmErr != nil {
		return m.confirmErr
	}
	m.pending = slices.DeleteFunc(m.pending, func(one string) bool { return one == of })
	m.confirmed, m.forgotten = append(m.confirmed, of), append(m.forgotten, of)
	return nil
}

func (m *marks) IsDeletionConfirmed(_ context.Context, of string) (bool, error) {
	return slices.Contains(m.confirmed, of), nil
}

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
	m.confirmed = slices.DeleteFunc(m.confirmed, func(one string) bool { return one == of })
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
	return accountdata.Deps{Core: &core{}, Identity: identity{}, Challenges: challenges{}, Account: answer, Deletion: deleted, Marks: waiting}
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
	waiting, device := &marks{}, &deletion{}

	err := accountdata.NewDeleteCloudData(newMarkedDeps(&countingServer{err: refused}, waiting, device)).Execute(t.Context())

	if !errors.Is(err, refused) {
		t.Errorf("Execute = %v, want the refusal", err)
	}
	if len(waiting.pending) != 0 || device.isDeleted {
		t.Errorf("waiting deletions = %v, deleted = %v; want none: the server answered", waiting.pending, device.isDeleted)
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

func TestDeleteCloudData_KeepsTheDeletionWaitingUntilItsConfirmationIsRecorded(t *testing.T) {
	t.Parallel()
	unwritable := errors.New("the data file cannot be written")
	waiting := &marks{confirmErr: unwritable}
	deps := newMarkedDeps(&countingServer{}, waiting, &deletion{})

	if err := accountdata.NewDeleteCloudData(deps).Execute(t.Context()); !errors.Is(err, unwritable) || !slices.Equal(waiting.pending, []string{account}) {
		t.Fatalf("Execute = %v, waiting = %v; want the failure of the data file and the deletion kept for the next look", err, waiting.pending)
	}
	waiting.confirmErr = nil
	if err := accountdata.NewFinishCloudDeletion(deps).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(waiting.forgotten, []string{account}) || len(waiting.pending) != 0 {
		t.Errorf("forgotten = %v, waiting = %v; want the choice of the account forgotten and nothing waiting", waiting.forgotten, waiting.pending)
	}
}

func TestDeleteCloudData_KeepsTheChoiceOfADeletionTheServerRefuses(t *testing.T) {
	t.Parallel()
	refused, waiting := errors.New("the subscription cannot be canceled"), &marks{}

	err := accountdata.NewDeleteCloudData(newMarkedDeps(&countingServer{err: refused}, waiting, &deletion{})).Execute(t.Context())

	if !errors.Is(err, refused) || len(waiting.forgotten) != 0 {
		t.Errorf("Execute = %v, forgotten = %v; want the refusal and the choice kept", err, waiting.forgotten)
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

func TestDeleteCloudData_TellsTheCoreOnceTheServerConfirmedTheDeletion(t *testing.T) {
	t.Parallel()
	for name, one := range map[string]struct {
		answer error
		want   []string
	}{
		"the server deleted the account":           {answer: nil, want: []string{account}},
		"another device deleted it before":         {answer: session.ErrAccountDeleted, want: []string{account}},
		"the server did not answer":                {answer: session.ErrUnreachable, want: nil},
		"the server refused to delete the account": {answer: errors.New("the subscription cannot be canceled"), want: nil},
	} {
		told := &core{}
		deps := newMarkedDeps(&countingServer{err: one.answer}, &marks{}, &deletion{})
		deps.Core = told

		err := accountdata.NewDeleteCloudData(deps).Execute(t.Context())

		if (err == nil) != (one.want != nil) || !slices.Equal(told.deleted, one.want) {
			t.Errorf("%s: Execute = %v, the core heard of %v; want %v", name, err, told.deleted, one.want)
		}
	}
}

func TestDeleteCloudData_RepeatsACallOfTheCoreThatFailed(t *testing.T) {
	t.Parallel()
	locked := errors.New("the keychain is locked")
	told, waiting, answer := &core{err: locked}, &marks{}, &countingServer{}
	deps := newMarkedDeps(answer, waiting, &deletion{})
	deps.Core = told

	if err := accountdata.NewDeleteCloudData(deps).Execute(t.Context()); !errors.Is(err, locked) || !slices.Equal(waiting.confirmed, []string{account}) {
		t.Fatalf("Execute = %v, confirmed = %v; want the failure of the core and the deletion kept for the next look", err, waiting.confirmed)
	}
	told.err = nil
	if err := accountdata.NewFinishCloudDeletion(deps).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(told.deleted, []string{account}) || len(waiting.confirmed) != 0 {
		t.Errorf("the core heard of %v, confirmed = %v; want the account once and nothing left", told.deleted, waiting.confirmed)
	}
	if answer.calls != 1 {
		t.Errorf("%d deletions were sent, want one: the person may have opened the account again", answer.calls)
	}
}

func TestDeleteCloudData_FinishesAConfirmedDeletionBeforeItDeletesAgain(t *testing.T) {
	t.Parallel()
	refused := errors.New("the subscription cannot be canceled")
	for name, one := range map[string]struct{ answer, want error }{
		"the person opened no account since":           {answer: session.ErrNotChosen, want: nil},
		"the account opened since is deleted":          {answer: nil, want: nil},
		"the server refuses to delete the new account": {answer: refused, want: refused},
	} {
		told, waiting, answer := &core{}, &marks{confirmed: []string{account}}, &countingServer{err: one.answer}
		deps := newMarkedDeps(answer, waiting, &deletion{})
		deps.Core = told

		err := accountdata.NewDeleteCloudData(deps).Execute(t.Context())

		if !errors.Is(err, one.want) || answer.calls != 1 || len(told.deleted) == 0 || len(waiting.confirmed)+len(waiting.pending) != 0 {
			t.Errorf("%s: Execute = %v after %d deletions, the core heard of %v, left %+v; want %v", name, err, answer.calls, told.deleted, waiting, one.want)
		}
	}
}

func TestFinishCloudDeletion_TellsTheCoreNothingWithoutAConfirmation(t *testing.T) {
	t.Parallel()
	told, waiting := &core{}, &marks{pending: []string{account}}
	deps := newMarkedDeps(&countingServer{err: session.ErrNotChosen}, waiting, &deletion{})
	deps.Core = told

	err := accountdata.NewFinishCloudDeletion(deps).Execute(t.Context())

	if !errors.Is(err, session.ErrNotChosen) || len(told.deleted) != 0 || len(waiting.pending) != 0 {
		t.Errorf("Execute = %v, the core heard of %v, waiting = %v; want the deletion dropped: nothing was sent", err, told.deleted, waiting.pending)
	}
}

func TestDeleteCloudData_EndsOnADeviceWhoseIdentityWasRemovedSince(t *testing.T) {
	t.Parallel()
	waiting := &marks{}
	deps := newMarkedDeps(&countingServer{}, waiting, &deletion{})
	deps.Core = &core{err: session.ErrNoIdentity}

	if err := accountdata.NewDeleteCloudData(deps).Execute(t.Context()); err != nil || len(waiting.pending) != 0 {
		t.Errorf("Execute = %v, waiting = %v; want the deletion ended", err, waiting.pending)
	}
}
