package deletedaccount_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/healthkeytest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/deletedaccount"
)

const account = "account-of-ada"

type fakeIdentity struct{ err error }

func (f fakeIdentity) GetPublicIdentity(context.Context) (session.Identity, error) {
	return session.Identity{AccountFingerprint: account}, f.err
}

type fakeVaults struct{ vaults []domain.Vault }

func (f fakeVaults) GetVaults(context.Context) ([]domain.Vault, error) { return f.vaults, nil }

type fakeLinks struct {
	links     map[domain.VaultID]vaultlink.Link
	other     map[domain.VaultID]bool
	forgetErr error
	locked    []domain.VaultID
	forgotten []domain.VaultID
}

func (f *fakeLinks) LockVault(_ context.Context, id domain.VaultID) (func(), error) {
	f.locked = append(f.locked, id)
	return func() {}, nil
}

func (f *fakeLinks) ReadLink(_ context.Context, id domain.VaultID) (vaultlink.Link, error) {
	if f.other[id] {
		return vaultlink.Link{}, vaultlink.ErrOtherServer
	}
	link, ok := f.links[id]
	if !ok {
		return vaultlink.Link{}, vaultlink.ErrNotConnected
	}
	return link, nil
}

func (f *fakeLinks) ForgetVault(_ context.Context, id domain.VaultID) error {
	if f.forgetErr != nil {
		return f.forgetErr
	}
	f.forgotten = append(f.forgotten, id)
	delete(f.links, id)
	return nil
}

type fakeChoice struct{ chosen map[string]bool }

func (f *fakeChoice) IsChosen(_ context.Context, account string) (bool, error) {
	return f.chosen[account], nil
}

func (f *fakeChoice) Choose(_ context.Context, account string) error {
	f.chosen[account] = true
	return nil
}

func (f *fakeChoice) IsNewChoice(context.Context, string) (bool, error) { return false, nil }

func (f *fakeChoice) RecordSignIn(context.Context, string, []byte) error { return nil }

func (f *fakeChoice) ForgetDeleted(_ context.Context, account string, _ []byte) error {
	delete(f.chosen, account)
	return nil
}

type fakeHealth struct {
	items   map[string]health.Item
	cleared []string
}

func (f *fakeHealth) Report(_ context.Context, item health.Item) error {
	f.items[item.Key] = item
	return nil
}

func (f *fakeHealth) Clear(_ context.Context, key string) error {
	f.cleared = append(f.cleared, key)
	delete(f.items, key)
	return nil
}

type fakeVaultErrors struct{ cleared []domain.VaultID }

func (f *fakeVaultErrors) ClearVault(_ context.Context, id domain.VaultID) error {
	f.cleared = append(f.cleared, id)
	return nil
}

type world struct {
	links  *fakeLinks
	errors *fakeVaultErrors
	choice *fakeChoice
	health *fakeHealth
	forget *deletedaccount.Forget
}

func newWorld() *world {
	w := &world{
		links: &fakeLinks{
			links: map[domain.VaultID]vaultlink.Link{"notes": {Server: "https://sync.example"}, "journal": {Server: "https://sync.example"}},
			other: map[domain.VaultID]bool{"elsewhere": true},
		},
		choice: &fakeChoice{chosen: map[string]bool{account: true}},
		health: &fakeHealth{items: map[string]health.Item{}},
		errors: &fakeVaultErrors{},
	}
	w.forget = deletedaccount.NewForget(deletedaccount.Deps{
		Identity: fakeIdentity{},
		Vaults:   fakeVaults{vaults: []domain.Vault{{ID: "notes"}, {ID: "journal"}, {ID: "elsewhere"}, {ID: "local"}}},
		Links:    w.links,
		Choice:   w.choice,
		Health:   w.health,
		Errors:   w.errors,
	})
	return w
}

func TestForgetDropsTheLinksOfThisServerAndTheChoiceOfNumenSync(t *testing.T) {
	w := newWorld()

	if err := w.forget.Execute(t.Context()); err != nil {
		t.Fatalf("Execute = %v, want nil", err)
	}

	slices.Sort(w.links.forgotten)
	if want := []domain.VaultID{"journal", "notes"}; !slices.Equal(w.links.forgotten, want) {
		t.Errorf("forgotten = %v, want %v: only the vaults linked to this server", w.links.forgotten, want)
	}
	if w.choice.chosen[account] {
		t.Error("Numen Sync is still chosen for the deleted account")
	}
}

func TestForgetReportsThatTheAccountWasDeleted(t *testing.T) {
	w := newWorld()

	if err := w.forget.Execute(t.Context()); err != nil {
		t.Fatalf("Execute = %v, want nil", err)
	}

	item, ok := w.health.items[deletedaccount.ItemKey]
	if !ok {
		t.Fatalf("health items = %v, want %q", w.health.items, deletedaccount.ItemKey)
	}
	if item.Severity != health.Warning || item.Text != "health.accountDeleted" {
		t.Errorf("item = %+v, want the warning that the account was deleted", item)
	}
	if !healthkeytest.IsValid(item.Key) {
		t.Errorf("the key %q is not valid", item.Key)
	}
}

func TestForgetKeepsTheChoiceAndReturnsTheErrorWhenALinkCannotBeDropped(t *testing.T) {
	w := newWorld()
	w.links.forgetErr = errors.New("disk full")

	if err := w.forget.Execute(t.Context()); err == nil {
		t.Fatal("Execute = nil, want the error of the link")
	}

	if !w.choice.chosen[account] {
		t.Error("the choice was dropped while a link stays: the next sign-in would not try again")
	}
	if _, ok := w.health.items[deletedaccount.ItemKey]; !ok {
		t.Error("no item, want the person told that the account was deleted")
	}
}

func TestClearItemClearsTheItemOnceAfterForget(t *testing.T) {
	w := newWorld()
	w.forget.ClearItem(t.Context())
	if len(w.health.cleared) != 0 {
		t.Fatalf("cleared = %v, want nothing before the account was forgotten", w.health.cleared)
	}
	if err := w.forget.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	w.forget.ClearItem(t.Context())
	w.forget.ClearItem(t.Context())

	if want := []string{deletedaccount.ItemKey}; !slices.Equal(w.health.cleared, want) {
		t.Errorf("cleared = %v, want %v", w.health.cleared, want)
	}
}

func TestForgetReturnsAMissingIdentityAndChangesNothing(t *testing.T) {
	w := newWorld()
	forget := deletedaccount.NewForget(deletedaccount.Deps{
		Identity: fakeIdentity{err: session.ErrNoIdentity},
		Vaults:   fakeVaults{vaults: []domain.Vault{{ID: "notes"}}},
		Links:    w.links,
		Choice:   w.choice,
		Health:   w.health,
	})

	if err := forget.Execute(t.Context()); !errors.Is(err, session.ErrNoIdentity) {
		t.Fatalf("Execute = %v, want session.ErrNoIdentity", err)
	}
	if len(w.links.forgotten) != 0 || !w.choice.chosen[account] {
		t.Error("a device without an identity lost its links or its choice")
	}
}

func TestForgetClearsTheErrorsOfEachVaultItUnlinks(t *testing.T) {
	w := newWorld()

	if err := w.forget.Execute(t.Context()); err != nil {
		t.Fatalf("Execute = %v, want nil", err)
	}

	slices.Sort(w.errors.cleared)
	if want := []domain.VaultID{"journal", "notes"}; !slices.Equal(w.errors.cleared, want) {
		t.Errorf("errors cleared for %v, want %v: a vault that no longer syncs shows no sync error", w.errors.cleared, want)
	}
}

func TestForgetKeepsTheErrorsOfAVaultItCannotUnlink(t *testing.T) {
	w := newWorld()
	w.links.forgetErr = errors.New("the state store is read-only")

	if err := w.forget.Execute(t.Context()); err == nil {
		t.Fatal("Execute = nil, want the error of the link")
	}

	if len(w.errors.cleared) != 0 {
		t.Errorf("errors cleared for %v, want none: those vaults are still linked", w.errors.cleared)
	}
}
