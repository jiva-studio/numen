package join_test

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/join"
)

func getRoot() []byte { return []byte("root-sign-key") }

type restore struct {
	isPending   bool
	completed   [][]byte
	isCompleted bool
	completeErr error
	deleted     []string
	deletedErr  error
	replacedBy  []byte
}

func (r *restore) GetPendingRestore(context.Context) (session.PendingRestore, error) {
	return session.PendingRestore{IsPending: r.isPending, RootSignKey: getRoot(), DeviceSignKey: []byte("restored")}, nil
}

func (r *restore) SignAsRecovery(_ context.Context, message []byte) ([]byte, error) {
	return append([]byte("signed:"), message...), nil
}

func (r *restore) GetPublicIdentity(context.Context) (session.Identity, error) {
	if r.replacedBy != nil {
		return session.Identity{AccountFingerprint: "acct-2", DeviceSignKey: r.replacedBy}, nil
	}
	return session.Identity{AccountFingerprint: "acct-1", DeviceSignKey: []byte("restored")}, nil
}

func (r *restore) PutAccountDeleted(_ context.Context, account string) error {
	if r.isCompleted {
		return errors.New("the account was put as deleted after the restore was completed")
	}
	r.deleted = append(r.deleted, account)
	return r.deletedErr
}

func (r *restore) CompleteRestore(_ context.Context, chain []byte) error {
	r.completed, r.isCompleted = append(r.completed, chain), true
	return r.completeErr
}

type server struct {
	chain      []byte
	isFound    bool
	isDeleted  bool
	err        error
	challenges int
	signatures [][]byte
}

func (s *server) GetChainReadChallenge(context.Context, []byte) (session.Challenge, error) {
	s.challenges++
	return session.Challenge{ID: []byte("challenge"), Message: []byte("read-chain")}, s.err
}

func (s *server) GetAccountChainByRoot(_ context.Context, _, _, signature []byte) (session.AccountChain, error) {
	s.signatures = append(s.signatures, signature)
	return session.AccountChain{Chain: s.chain, IsFound: s.isFound, IsDeleted: s.isDeleted}, nil
}

func TestJoin_TellsTheHostOfADeletedAccountBeforeItCompletesTheRestore(t *testing.T) {
	t.Parallel()
	pending, chosen := &restore{isPending: true}, &chooser{}

	isJoined, err := join.NewJoin(join.Deps{Identity: pending, Server: &server{isDeleted: true}, Choose: chosen}).Execute(t.Context())

	if err != nil || !isJoined || !slices.Equal(pending.deleted, []string{"acct-1"}) || len(pending.completed) != 1 || pending.completed[0] != nil {
		t.Errorf("Execute = %v, %v, deleted %v, completed %q; want the account put as deleted and the restore completed with no chain", isJoined, err, pending.deleted, pending.completed)
	}
	if chosen.count != 0 {
		t.Errorf("the server was chosen %d times, want no choice for an account that is gone", chosen.count)
	}
}

func TestJoin_TheRestoreIsPendingWhileTheHostRefusesTheDeletion(t *testing.T) {
	t.Parallel()
	locked := errors.New("the keychain is locked")
	pending := &restore{isPending: true, deletedErr: locked}

	isJoined, err := join.NewJoin(join.Deps{Identity: pending, Server: &server{isDeleted: true}}).Execute(t.Context())

	if !errors.Is(err, locked) || isJoined || pending.isCompleted {
		t.Errorf("Execute = %v, %v, completed %v; want the failure of the host and the restore kept", isJoined, err, pending.isCompleted)
	}
}

func TestJoin_ADeletionIsNotReportedForAnIdentityThatReplacedTheRestoredOne(t *testing.T) {
	t.Parallel()
	pending := &restore{isPending: true, replacedBy: []byte("another")}

	if _, err := join.NewJoin(join.Deps{Identity: pending, Server: &server{isDeleted: true}}).Execute(t.Context()); err != nil || len(pending.deleted) != 0 {
		t.Errorf("Execute = %v, deleted %v; want no deletion put for the other account", err, pending.deleted)
	}
}

func TestJoin_AnAccountTheServerDoesNotKnowIsNoDeletion(t *testing.T) {
	t.Parallel()
	pending := &restore{isPending: true}

	if _, err := join.NewJoin(join.Deps{Identity: pending, Server: &server{}}).Execute(t.Context()); err != nil || len(pending.deleted) != 0 {
		t.Errorf("Execute = %v, deleted %v; want no deletion put: the server says only that it holds no account", err, pending.deleted)
	}
}

func TestJoin_CompletesTheRestoreWithTheChainOfTheAccount(t *testing.T) {
	t.Parallel()
	pending, remote, woken := &restore{isPending: true}, &server{chain: []byte("chain"), isFound: true}, 0

	isJoined, err := join.NewJoin(join.Deps{Identity: pending, Server: remote, Wake: func() { woken++ }}).Execute(t.Context())

	if err != nil || !isJoined || len(pending.completed) != 1 || !bytes.Equal(pending.completed[0], []byte("chain")) {
		t.Fatalf("Execute = %v, %v, completed %q; want the restore completed with the chain of the server", isJoined, err, pending.completed)
	}
	if len(remote.signatures) != 1 || !bytes.Equal(remote.signatures[0], []byte("signed:read-chain")) || woken != 1 {
		t.Errorf("signatures = %q, woken %d times; want the challenge signed with the recovery key and the sign-in woken", remote.signatures, woken)
	}
}

func TestJoin_CompletesTheRestoreWithNoChainWhenTheServerHasNoAccount(t *testing.T) {
	t.Parallel()
	pending := &restore{isPending: true}

	if _, err := join.NewJoin(join.Deps{Identity: pending, Server: &server{chain: []byte("ignored")}}).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if len(pending.completed) != 1 || pending.completed[0] != nil {
		t.Errorf("completed = %q, want one restore with no chain: a new account", pending.completed)
	}
}

func TestJoin_AsksTheServerNothingWithoutAPendingRestore(t *testing.T) {
	t.Parallel()
	remote := &server{}

	isJoined, err := join.NewJoin(join.Deps{Identity: &restore{}, Server: remote}).Execute(t.Context())

	if err != nil || isJoined || remote.challenges != 0 {
		t.Errorf("Execute = %v, %v with %d challenges; want nothing done", isJoined, err, remote.challenges)
	}
}

func TestJoin_KeepsTheRestorePendingWhileTheServerIsAway(t *testing.T) {
	t.Parallel()
	pending := &restore{isPending: true}

	isJoined, err := join.NewJoin(join.Deps{Identity: pending, Server: &server{err: session.ErrUnreachable}}).Execute(t.Context())

	if !errors.Is(err, session.ErrUnreachable) || isJoined || pending.isCompleted {
		t.Errorf("Execute = %v, %v, completed %v; want ErrUnreachable and the restore kept", isJoined, err, pending.isCompleted)
	}
}

func TestJoin_EndsWithoutAnErrorWhenTheRestoreWasCanceled(t *testing.T) {
	t.Parallel()
	pending := &restore{isPending: true, completeErr: session.ErrNoPendingRestore}

	isJoined, err := join.NewJoin(join.Deps{Identity: pending, Server: &server{isFound: true}}).Execute(t.Context())

	if err != nil || isJoined {
		t.Errorf("Execute = %v, %v; want no join and no error", isJoined, err)
	}
}

type shownHealth struct{ items map[string]health.Item }

func (h *shownHealth) Report(_ context.Context, item health.Item) error {
	if h.items == nil {
		h.items = map[string]health.Item{}
	}
	h.items[item.Key] = item
	return nil
}

func (h *shownHealth) Clear(_ context.Context, key string) error {
	delete(h.items, key)
	return nil
}

func TestJoin_ShowsAWarningWhileTheHostRefusesTheChainAndClearsItAfterAJoin(t *testing.T) {
	pending := &restore{isPending: true, completeErr: session.ErrInvalidChain}
	shown := &shownHealth{}
	use := join.NewJoin(join.Deps{Identity: pending, Server: &server{chain: []byte("older chain"), isFound: true}, Health: shown})

	if isJoined, err := use.Execute(t.Context()); isJoined || !errors.Is(err, session.ErrInvalidChain) {
		t.Fatalf("isJoined = %v, error = %v, want no join and ErrInvalidChain", isJoined, err)
	}
	if len(shown.items) != 1 {
		t.Fatalf("health shows %v, want one warning about the refused join", shown.items)
	}
	for _, item := range shown.items {
		if item.Severity != health.Warning || item.Text == "" {
			t.Errorf("item = %+v, want a warning with a text", item)
		}
	}

	pending.completeErr = nil
	if isJoined, err := use.Execute(t.Context()); !isJoined || err != nil {
		t.Fatalf("isJoined = %v, error = %v, want the join", isJoined, err)
	}
	if len(shown.items) != 0 {
		t.Errorf("health shows %v after the join, want nothing", shown.items)
	}
}

// kitRestore is a restore from a kit that names a chain mark: the host refuses to complete it without a chain until it hears of the
// deletion of the account.
type kitRestore struct{ restore }

func (r *kitRestore) CompleteRestore(ctx context.Context, chain []byte) error {
	if len(chain) == 0 && len(r.deleted) == 0 {
		return session.ErrInvalidChain
	}
	return r.restore.CompleteRestore(ctx, chain)
}

func TestJoin_CompletesARestoreFromTheKitOfADeletedAccountAndLeavesNoWarning(t *testing.T) {
	t.Parallel()
	pending, remote, shown := &kitRestore{restore: restore{isPending: true}}, &server{}, &shownHealth{}
	use := join.NewJoin(join.Deps{Identity: pending, Server: remote, Health: shown})

	if isJoined, err := use.Execute(t.Context()); isJoined || !errors.Is(err, session.ErrInvalidChain) || len(shown.items) != 1 {
		t.Fatalf("Execute = %v, %v with the warnings %v; want ErrInvalidChain and one warning while no deletion is known", isJoined, err, shown.items)
	}
	remote.isDeleted = true

	isJoined, err := use.Execute(t.Context())

	if err != nil || !isJoined || !pending.isCompleted || !slices.Equal(pending.deleted, []string{"acct-1"}) {
		t.Errorf("Execute = %v, %v, completed %v, deleted %v; want the restore completed after the deletion was put", isJoined, err, pending.isCompleted, pending.deleted)
	}
	if len(shown.items) != 0 {
		t.Errorf("health shows %v after the join, want nothing", shown.items)
	}
}

func TestJoin_ShowsNothingWhileTheServerIsAway(t *testing.T) {
	shown := &shownHealth{}
	use := join.NewJoin(join.Deps{Identity: &restore{isPending: true}, Server: &server{err: session.ErrUnreachable}, Health: shown})

	if _, err := use.Execute(t.Context()); !errors.Is(err, session.ErrUnreachable) {
		t.Fatalf("error = %v, want ErrUnreachable", err)
	}
	if len(shown.items) != 0 {
		t.Errorf("health shows %v, want nothing while the server is away", shown.items)
	}
}

// chooser counts the choices of the account server.
type chooser struct {
	count int
	err   error
}

func (c *chooser) Execute(context.Context) error {
	c.count++
	return c.err
}

// brokenHealth shows nothing: each call fails.
type brokenHealth struct{ err error }

func (h brokenHealth) Report(context.Context, health.Item) error { return h.err }

func (h brokenHealth) Clear(context.Context, string) error { return h.err }

func TestJoin_KeepsTheChoiceWhenTheWarningCannotBeCleared(t *testing.T) {
	t.Parallel()
	unreachable, chosen := errors.New("the host does not answer"), &chooser{}
	pending := &restore{isPending: true}
	use := join.NewJoin(join.Deps{Identity: pending, Server: &server{chain: []byte("chain"), isFound: true}, Choose: chosen, Health: brokenHealth{err: unreachable}})

	isJoined, err := use.Execute(t.Context())

	if !errors.Is(err, unreachable) || !isJoined || !pending.isCompleted || chosen.count != 1 {
		t.Errorf("Execute = %v, %v, completed %v, chosen %d times; want the join done and the server chosen", isJoined, err, pending.isCompleted, chosen.count)
	}
}

func TestJoin_KeepsTheRestorePendingUntilTheChoiceIsRecorded(t *testing.T) {
	t.Parallel()
	unwritable, woken := errors.New("the data file cannot be written"), 0
	pending, chosen := &restore{isPending: true}, &chooser{err: unwritable}
	use := join.NewJoin(join.Deps{Identity: pending, Server: &server{chain: []byte("chain"), isFound: true}, Choose: chosen, Wake: func() { woken++ }})

	if isJoined, err := use.Execute(t.Context()); !errors.Is(err, unwritable) || isJoined || pending.isCompleted || woken != 0 {
		t.Fatalf("Execute = %v, %v, completed %v, woken %d times; want the restore kept for the next join", isJoined, err, pending.isCompleted, woken)
	}
	chosen.err = nil
	if isJoined, err := use.Execute(t.Context()); err != nil || !isJoined || !pending.isCompleted || woken != 1 {
		t.Errorf("Execute = %v, %v, completed %v, woken %d times; want the restore completed", isJoined, err, pending.isCompleted, woken)
	}
}

func TestJoin_ChoosesTheServerOnlyForAKnownAccount(t *testing.T) {
	t.Parallel()
	held, unknown := &chooser{}, &chooser{}

	isHeldJoined, heldErr := join.NewJoin(join.Deps{Identity: &restore{isPending: true}, Server: &server{chain: []byte("chain"), isFound: true}, Choose: held}).Execute(t.Context())
	isUnknownJoined, unknownErr := join.NewJoin(join.Deps{Identity: &restore{isPending: true}, Server: &server{}, Choose: unknown}).Execute(t.Context())

	if heldErr != nil || unknownErr != nil || held.count != 1 || unknown.count != 0 {
		t.Errorf("choices %d for a held account and %d for an unknown one (%v, %v); want 1 and 0", held.count, unknown.count, heldErr, unknownErr)
	}
	if !isHeldJoined || !isUnknownJoined {
		t.Errorf("joined = %v for a held account and %v for an unknown one, want both joined", isHeldJoined, isUnknownJoined)
	}
}
