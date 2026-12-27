package windowsession

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type publishVaultChange func(change window.Change)

func (p publishVaultChange) Publish(change window.Change) { p(change) }

func TestPublishVaultChange_LocksVault(t *testing.T) {
	var runtime Runtime
	first := domain.Vault{ID: "first", Path: "/vaults/first"}
	runtime.SetVault(first)

	published := false
	publisher := publishVaultChange(func(window.Change) {
		published = true
		if runtime.vaultMu.TryLock() {
			runtime.vaultMu.Unlock()
			t.Error("the vault can switch during publication")
		}
	})
	runtime.PublishVaultChange(first.ID, window.Change{Paths: []string{"Books/Guide.pdf"}}, publisher)

	if !published {
		t.Error("the change of the shown vault was not published")
	}
}

func TestPublishVaultChange_ChecksVaultID(t *testing.T) {
	var runtime Runtime
	publisher := publishVaultChange(func(change window.Change) { t.Errorf("published unexpected change %+v", change) })
	notice := window.Change{Paths: []string{"Books/Guide.pdf"}}

	runtime.SetVault(domain.Vault{Path: "/vaults/unregistered"})
	runtime.PublishVaultChange("", notice, publisher)
	runtime.SetVault(domain.Vault{ID: "second", Path: "/vaults/second"})
	runtime.PublishVaultChange("first", notice, publisher)
}

func TestUpdateVault_PublishesAReloadOfTheShownVaultOnly(t *testing.T) {
	var runtime Runtime
	managed := domain.Vault{ID: "food", Path: "/vaults/Food", ManagedBy: "md.numen.sync"}
	runtime.SetVault(managed)
	var published []window.Change
	publisher := publishVaultChange(func(change window.Change) { published = append(published, change) })

	updates := NewVaultUpdates(&runtime, publisher)

	updates.UpdateVault(domain.Vault{ID: "home", Path: "/vaults/Home"})
	if shown := runtime.GetCurrentVault(); shown != managed || len(published) != 0 {
		t.Errorf("after an update of another vault the window shows %+v and published %+v, want %+v and nothing", shown, published, managed)
	}

	ordinary := domain.Vault{ID: "food", Path: "/vaults/Food"}
	updates.UpdateVault(ordinary)
	if shown := runtime.GetCurrentVault(); shown != ordinary || len(published) != 1 || !published[0].ShouldReload {
		t.Errorf("the window shows %+v and published %+v, want %+v and one reload", shown, published, ordinary)
	}
}
