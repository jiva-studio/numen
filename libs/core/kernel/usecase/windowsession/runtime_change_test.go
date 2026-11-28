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
