package windowsession_test

import (
	"path/filepath"
	"slices"
	"testing"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/appstate"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/windowsession"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const syncPlugin = "md.numen.sync"

type changeList struct{ changes []window.Change }

func (c *changeList) Publish(change window.Change) { c.changes = append(c.changes, change) }

// addedFolders records the folders added to the list as "root by manager".
type addedFolders struct{ added []string }

func (a *addedFolders) ExecuteManaged(root, name, managedBy string) (domain.Vault, error) {
	a.added = append(a.added, root+" by "+managedBy)
	return domain.Vault{ID: "added", Name: name, Path: root, ManagedBy: managedBy}, nil
}

type addFixture struct {
	adder    *addedFolders
	registry *appstate.VaultRegistry
	runtime  *windowsession.Runtime
	changes  *changeList
	add      windowsession.AddPluginVault
	home     domain.Vault
	food     domain.Vault
}

func newAddFixture(t *testing.T) addFixture {
	t.Helper()
	f := addFixture{
		adder:    &addedFolders{},
		registry: appstate.OpenAt(filepath.Join(t.TempDir(), "vaults.json")),
		runtime:  &windowsession.Runtime{},
		changes:  &changeList{},
		home:     domain.Vault{ID: "home", Name: "Home", Path: "/vaults/Home"},
		food:     domain.Vault{ID: "food", Name: "Food", Path: "/vaults/Food", ManagedBy: syncPlugin},
	}
	for _, v := range []domain.Vault{f.home, f.food} {
		if err := f.registry.Save(v); err != nil {
			t.Fatal(err)
		}
	}
	f.add = windowsession.NewAddPluginVault(f.adder, f.registry, f.registry, f.runtime, f.changes)
	return f
}

func (f addFixture) checkList(t *testing.T, want ...domain.Vault) {
	t.Helper()
	listed, err := f.registry.List()
	if err != nil || !slices.Equal(listed, want) {
		t.Errorf("list = %+v, error = %v, want %+v", listed, err, want)
	}
}

func TestThePluginThatManagesTheShownVaultMakesItOneAnyoneMayWrite(t *testing.T) {
	f := newAddFixture(t)
	f.runtime.SetVault(f.food)

	released, err := f.add.Execute(vaultdomain.WithCaller(t.Context(), syncPlugin), f.food.Path, "Food", "")

	ordinary := domain.Vault{ID: "food", Name: "Food", Path: "/vaults/Food"}
	if err != nil || released != ordinary || len(f.adder.added) != 0 {
		t.Errorf("released = %+v, error = %v, added = %v, want %+v and nothing added", released, err, f.adder.added, ordinary)
	}
	f.checkList(t, f.home, ordinary)
	if err := vaultdomain.CheckWrite(t.Context(), f.runtime.GetCurrentVault()); err != nil {
		t.Errorf("a write of the person in the shown vault = %v, want it allowed", err)
	}
	if len(f.changes.changes) != 1 || !f.changes.changes[0].ShouldReload {
		t.Errorf("the views were told %+v, want one reload", f.changes.changes)
	}
}

func TestReleaseOfAVaultThatIsNotShownKeepsTheShownVault(t *testing.T) {
	f := newAddFixture(t)
	f.runtime.SetVault(f.home)

	if released, err := f.add.Execute(vaultdomain.WithCaller(t.Context(), syncPlugin), f.food.Path, "Food", ""); err != nil || released.ManagedBy != "" {
		t.Fatalf("released = %+v, error = %v, want no manager", released, err)
	}

	if shown := f.runtime.GetCurrentVault(); shown != f.home || len(f.changes.changes) != 0 {
		t.Errorf("the window shows %+v and the views were told %+v, want %+v and nothing", shown, f.changes.changes, f.home)
	}
}

func TestAnyOtherFolderIsAddedAndNoVaultIsReleased(t *testing.T) {
	for name, one := range map[string]struct{ caller, root, managedBy, want string }{
		"the vault of another plugin": {caller: "md.numen.tools.link", root: "/vaults/Food", managedBy: "", want: "/vaults/Food by "},
		"a call without a plugin":     {caller: "", root: "/vaults/Home", managedBy: "", want: "/vaults/Home by "},
		"a vault of the person":       {caller: syncPlugin, root: "/vaults/Home", managedBy: "", want: "/vaults/Home by "},
		"a folder with a manager":     {caller: syncPlugin, root: "/vaults/Food", managedBy: syncPlugin, want: "/vaults/Food by " + syncPlugin},
	} {
		t.Run(name, func(t *testing.T) {
			f := newAddFixture(t)

			if _, err := f.add.Execute(vaultdomain.WithCaller(t.Context(), one.caller), one.root, "Food", one.managedBy); err != nil {
				t.Fatal(err)
			}

			if want := []string{one.want}; !slices.Equal(f.adder.added, want) {
				t.Errorf("added = %q, want %q", f.adder.added, want)
			}
			f.checkList(t, f.home, f.food)
		})
	}
}
