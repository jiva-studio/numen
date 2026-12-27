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

type releaseFixture struct {
	registry *appstate.VaultRegistry
	runtime  *windowsession.Runtime
	changes  *changeList
	release  windowsession.ReleaseVault
	home     domain.Vault
	food     domain.Vault
}

func newReleaseFixture(t *testing.T) releaseFixture {
	t.Helper()
	f := releaseFixture{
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
	f.release = windowsession.NewReleaseVault(f.registry, f.registry, f.runtime, f.changes)
	return f
}

func (f releaseFixture) checkList(t *testing.T, want ...domain.Vault) {
	t.Helper()
	listed, err := f.registry.List()
	if err != nil || !slices.Equal(listed, want) {
		t.Errorf("list = %+v, error = %v, want %+v", listed, err, want)
	}
}

func TestThePluginThatManagesTheShownVaultMakesItOneAnyoneMayWrite(t *testing.T) {
	f := newReleaseFixture(t)
	f.runtime.SetVault(f.food)

	released, isReleased, err := f.release.Execute(vaultdomain.WithCaller(t.Context(), syncPlugin), f.food.Path)

	ordinary := domain.Vault{ID: "food", Name: "Food", Path: "/vaults/Food"}
	if err != nil || !isReleased || released != ordinary {
		t.Errorf("released = %+v, %v, %v, want %+v", released, isReleased, err, ordinary)
	}
	f.checkList(t, f.home, ordinary)
	if err := vaultdomain.CheckWrite(t.Context(), f.runtime.GetCurrentVault()); err != nil {
		t.Errorf("a write of the person in the shown vault = %v, want it allowed", err)
	}
	if len(f.changes.changes) != 1 || !f.changes.changes[0].ShouldReload {
		t.Errorf("the views were told %+v, want one reload", f.changes.changes)
	}
}

func TestReleasingAVaultThatIsNotShownLeavesTheWindowAsItIs(t *testing.T) {
	f := newReleaseFixture(t)
	f.runtime.SetVault(f.home)

	if _, isReleased, err := f.release.Execute(vaultdomain.WithCaller(t.Context(), syncPlugin), f.food.Path); err != nil || !isReleased {
		t.Fatalf("released = %v, error = %v, want it released", isReleased, err)
	}

	if shown := f.runtime.GetCurrentVault(); shown != f.home || len(f.changes.changes) != 0 {
		t.Errorf("the window shows %+v and the views were told %+v, want %+v and nothing", shown, f.changes.changes, f.home)
	}
}

func TestOnlyThePluginThatManagesAVaultReleasesIt(t *testing.T) {
	for name, one := range map[string]struct{ caller, root string }{
		"another plugin":                      {caller: "md.numen.tools.link", root: "/vaults/Food"},
		"the window":                          {caller: "", root: "/vaults/Food"},
		"a vault of the person":               {caller: syncPlugin, root: "/vaults/Home"},
		"the window at a vault of the person": {caller: "", root: "/vaults/Home"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newReleaseFixture(t)

			if _, isReleased, err := f.release.Execute(vaultdomain.WithCaller(t.Context(), one.caller), one.root); err != nil || isReleased {
				t.Errorf("released = %v, error = %v, want nothing released", isReleased, err)
			}

			f.checkList(t, f.home, f.food)
		})
	}
}
