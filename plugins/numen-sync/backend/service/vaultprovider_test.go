package service

import (
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/errorwire"
)

func TestVaultProvider_ListsNoVaultsWhileNoServerIsSet(t *testing.T) {
	t.Parallel()
	provider := newVaultProvider(newRuntime(parts{clock: clock.System{}, getDataDir: cache.GetDataDir, state: hoststore.New(nil)}))

	listed, err := provider.ListRemoteVaults(t.Context())
	if err != nil {
		t.Fatalf("ListRemoteVaults failed: %v", err)
	}
	if listed == nil || len(listed) != 0 {
		t.Errorf("ListRemoteVaults = %v, want an empty list", listed)
	}
}

func TestVaultProvider_ConnectKeepsTheProductTextOfTheFailure(t *testing.T) {
	t.Parallel()
	provider := newVaultProvider(newRuntime(parts{clock: clock.System{}, getDataDir: cache.GetDataDir, state: hoststore.New(nil)}))

	err := provider.ConnectRemoteVault(t.Context(), "ab12", domain.VaultID("v-1"))
	if err == nil {
		t.Fatal("ConnectRemoteVault succeeded without a server")
	}
	if want := errorwire.GetText(errNotConfigured); !strings.Contains(err.Error(), want) {
		t.Errorf("ConnectRemoteVault failed with %q, want it to contain %q", err.Error(), want)
	}
}

func TestVaultProvider_DisconnectKeepsTheProductTextOfTheFailure(t *testing.T) {
	t.Parallel()
	provider := newVaultProvider(newRuntime(parts{clock: clock.System{}, getDataDir: cache.GetDataDir, state: hoststore.New(nil)}))

	err := provider.DisconnectRemoteVault(t.Context(), domain.VaultID("v-1"))
	if err == nil {
		t.Fatal("DisconnectRemoteVault succeeded without a server")
	}
	if want := errorwire.GetText(errNotConfigured); !strings.Contains(err.Error(), want) {
		t.Errorf("DisconnectRemoteVault failed with %q, want it to contain %q", err.Error(), want)
	}
}
