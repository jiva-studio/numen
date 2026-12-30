package open_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/receivetest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/open"
)

const recipes domain.VaultID = "Recipes"

var errStep = errors.New("the step failed")

// stepLog records the steps in their order and fails the step named by failing.
type stepLog struct {
	steps   []string
	failing string
}

func (l *stepLog) run(step string, id domain.VaultID) error {
	if id != recipes {
		return errors.New("another vault: " + string(id))
	}
	l.steps = append(l.steps, step)
	if step == l.failing {
		return errStep
	}
	return nil
}

type stubRename struct{ log *stepLog }

func (s stubRename) Execute(_ context.Context, id domain.VaultID) (bool, error) {
	return false, s.log.run("rename", id)
}

type stubRegister struct{ log *stepLog }

func (s stubRegister) Execute(_ context.Context, id domain.VaultID) error {
	return s.log.run("register", id)
}

type stubForget struct{ log *stepLog }

func (s stubForget) ForgetVault(_ context.Context, id domain.VaultID) error {
	return s.log.run("forget", id)
}

type stubWarnings struct{ log *stepLog }

func (s stubWarnings) RaiseOtherIdentity(_ context.Context, id domain.VaultID) error {
	return s.log.run("warn", id)
}

type stubShares struct {
	log    *stepLog
	shares []share.Root
}

func (s stubShares) Execute(_ context.Context, id domain.VaultID) ([]share.Root, error) {
	return s.shares, s.log.run("shares", id)
}

type stubNotes struct {
	ports.Notes
	log *stepLog
	id  domain.VaultID
}

func (s stubNotes) GetNotes(id domain.VaultID) ports.Notes {
	return stubNotes{log: s.log, id: id}
}

func (s stubNotes) EnsureIndexed(context.Context) (host.IndexState, error) {
	return host.IndexState{}, s.log.run("index", s.id)
}

type openFixture struct {
	log      *stepLog
	person   receivetest.Person
	crypto   *receivetest.Crypto
	identity *receivetest.Identity
	chain    *receivetest.Chain
	onChain  func()
}

// joiningChain runs onRead when the chain of the server is read, as the sign-in for the read waits for the join.
type joiningChain struct {
	*receivetest.Chain
	onRead func()
}

func (c joiningChain) GetAccountChain(ctx context.Context) ([]byte, error) {
	c.onRead()
	return c.Chain.GetAccountChain(ctx)
}

func newOpenFixture(t *testing.T) *openFixture {
	t.Helper()
	person := receivetest.NewPerson(t)
	return &openFixture{
		log: &stepLog{}, person: person, crypto: &receivetest.Crypto{},
		identity: &receivetest.Identity{Pub: session.Identity{Chain: person.Chain.Bytes()}},
		chain:    &receivetest.Chain{Bytes: person.Chain.Bytes()},
		onChain:  func() {},
	}
}

func (f *openFixture) execute(t *testing.T) (ports.OpenedVault, bool, error) {
	t.Helper()
	return open.NewOpenVault(open.Deps{
		Crypto: f.crypto, Forget: stubForget{f.log}, Register: stubRegister{f.log}, Rename: stubRename{f.log},
		Identity: f.identity, Chain: joiningChain{Chain: f.chain, onRead: f.onChain}, Notes: stubNotes{log: f.log},
		Shares: stubShares{log: f.log, shares: []share.Root{{Folder: "Soups"}}}, Warnings: stubWarnings{f.log},
	}).Execute(t.Context(), recipes, vaultlink.Link{RemoteVaultID: "0d0d", SealedKey: []byte("sealed key")})
}

func TestOpenVault_ReturnsTheAuthorsAndTheSharesOfTheIndexedVault(t *testing.T) {
	t.Parallel()
	f := newOpenFixture(t)

	opened, isOpen, err := f.execute(t)

	if err != nil || !isOpen {
		t.Fatalf("OpenVault = (%t, %v), want an open vault", isOpen, err)
	}
	if len(opened.Shares) != 1 || opened.Shares[0].Folder != "Soups" {
		t.Errorf("shares = %+v, want Soups", opened.Shares)
	}
	if !opened.Authors.IsTrusted(f.person.Device.Public().Sign) {
		t.Error("the device of the account is not trusted")
	}
	if want := []string{"rename", "index", "shares"}; !slices.Equal(f.log.steps, want) {
		t.Errorf("steps = %v, want %v", f.log.steps, want)
	}
}

func TestOpenVault_RegistersAgainAVaultWhoseKeyAnotherIdentitySealed(t *testing.T) {
	t.Parallel()
	f := newOpenFixture(t)
	f.crypto.OpenErr = session.ErrCannotOpen

	opened, isOpen, err := f.execute(t)

	if err != nil || isOpen || opened.Shares != nil {
		t.Errorf("OpenVault = (%+v, %t, %v), want the pass to end here", opened, isOpen, err)
	}
	if want := []string{"forget", "register", "warn"}; !slices.Equal(f.log.steps, want) {
		t.Errorf("steps = %v, want %v", f.log.steps, want)
	}
}

func TestOpenVault_KeepsAVaultWhoseKeyOpensAfterTheJoin(t *testing.T) {
	t.Parallel()
	f := newOpenFixture(t)
	f.crypto.OpenErr = session.ErrCannotOpen
	f.onChain = func() { f.crypto.OpenErr = nil }

	_, isOpen, err := f.execute(t)

	if err != nil || !isOpen {
		t.Errorf("OpenVault = (%t, %v), want an open vault", isOpen, err)
	}
	if want := []string{"rename", "index", "shares"}; !slices.Equal(f.log.steps, want) {
		t.Errorf("steps = %v, want %v", f.log.steps, want)
	}
}

func TestOpenVault_StopsAtTheStepThatFails(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		change func(f *openFixture)
		want   []string
	}{
		{"the key", func(f *openFixture) { f.crypto.OpenErr = errStep }, nil},
		{"the name", func(f *openFixture) { f.log.failing = "rename" }, []string{"rename"}},
		{"the identity", func(f *openFixture) { f.identity.Err = errStep }, []string{"rename"}},
		{"the chain of the server", func(f *openFixture) { f.chain.Err = errStep }, []string{"rename"}},
		{"the index", func(f *openFixture) { f.log.failing = "index" }, []string{"rename", "index"}},
		{"the shares", func(f *openFixture) { f.log.failing = "shares" }, []string{"rename", "index", "shares"}},
		{"the server is away for a key that does not open", func(f *openFixture) {
			f.crypto.OpenErr, f.chain.Err = session.ErrCannotOpen, errStep
		}, nil},
		{"the vault of another identity is not forgotten", func(f *openFixture) {
			f.crypto.OpenErr, f.log.failing = session.ErrCannotOpen, "forget"
		}, []string{"forget"}},
		{"the vault of another identity is not registered", func(f *openFixture) {
			f.crypto.OpenErr, f.log.failing = session.ErrCannotOpen, "register"
		}, []string{"forget", "register"}},
		{"the warning is not raised", func(f *openFixture) {
			f.crypto.OpenErr, f.log.failing = session.ErrCannotOpen, "warn"
		}, []string{"forget", "register", "warn"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newOpenFixture(t)
			tc.change(f)

			_, isOpen, err := f.execute(t)

			if isOpen || !errors.Is(err, errStep) {
				t.Errorf("OpenVault = (%t, %v), want %v", isOpen, err, errStep)
			}
			if !slices.Equal(f.log.steps, tc.want) {
				t.Errorf("steps = %v, want %v", f.log.steps, tc.want)
			}
		})
	}
}

func TestOpenVault_RefusesAChainOfAnotherAccount(t *testing.T) {
	t.Parallel()
	f := newOpenFixture(t)
	f.chain.Bytes = receivetest.NewPerson(t).Chain.Bytes()

	if _, isOpen, err := f.execute(t); isOpen || err == nil {
		t.Errorf("OpenVault = (%t, %v), want an error", isOpen, err)
	}
}
