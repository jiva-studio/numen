package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/hoststore"
)

func TestCloudCatalogKeepsACompleteListDuringAnOutage(t *testing.T) {
	t.Parallel()
	catalog := newCloudVaults()
	offline := server.NewAPIError(server.CodeUnavailable, "error.unreachable")
	books := []api.RemoteVault{{RemoteID: "books", Name: "Books"}}
	if _, err := catalog.finish(catalog.begin(), books, nil); err != nil {
		t.Fatal(err)
	}
	got, err := catalog.finish(catalog.begin(), nil, offline)
	if err != nil || len(got) != 1 || got[0].Name != "Books" {
		t.Fatalf("the offline catalog is %v, %v", got, err)
	}
	if _, err := catalog.finish(catalog.begin(), []api.RemoteVault{}, nil); err != nil {
		t.Fatal(err)
	}
	got, err = catalog.finish(catalog.begin(), nil, offline)
	if err != nil || len(got) != 0 {
		t.Errorf("the catalog after an empty reply is %v, %v", got, err)
	}
}

func TestCloudCatalogDropsLateRepliesAndRefusedLists(t *testing.T) {
	t.Parallel()
	catalog := newCloudVaults()
	books := []api.RemoteVault{{RemoteID: "books", Name: "Books"}}
	offline := server.NewAPIError(server.CodeUnavailable, "error.unreachable")
	refused := server.NewAPIError(server.CodeFailedPrecondition, "error.accountDeleted")
	if _, err := catalog.finish(catalog.begin(), books, nil); err != nil {
		t.Fatal(err)
	}
	old := catalog.begin()
	catalog.DropAccount()
	if got, err := catalog.finish(old, books, nil); got != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("the old reply returned %v, %v", got, err)
	}
	if got, err := catalog.finish(catalog.begin(), nil, offline); got != nil || !errors.Is(err, offline) {
		t.Errorf("the new account read %v, %v", got, err)
	}
	if _, err := catalog.finish(catalog.begin(), books, nil); err != nil {
		t.Fatal(err)
	}
	if got, err := catalog.finish(catalog.begin(), nil, refused); got != nil || !errors.Is(err, refused) {
		t.Errorf("the refusal returned %v, %v", got, err)
	}
	if got, err := catalog.finish(catalog.begin(), nil, offline); got != nil || !errors.Is(err, offline) {
		t.Errorf("the revoked account read %v, %v", got, err)
	}
}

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

func TestVaultProvider_ConnectKeepsTheKeyOfTheFailure(t *testing.T) {
	t.Parallel()
	provider := newVaultProvider(newRuntime(parts{clock: clock.System{}, getDataDir: cache.GetDataDir, state: hoststore.New(nil)}))

	err := provider.ConnectRemoteVault(t.Context(), "ab12", domain.VaultID("v-1"))
	if err == nil {
		t.Fatal("ConnectRemoteVault succeeded without a server")
	}
	if want := noServerKey; !strings.Contains(err.Error(), want) {
		t.Errorf("ConnectRemoteVault failed with %q, want it to contain %q", err.Error(), want)
	}
}

func TestVaultProvider_DisconnectKeepsTheKeyOfTheFailure(t *testing.T) {
	t.Parallel()
	provider := newVaultProvider(newRuntime(parts{clock: clock.System{}, getDataDir: cache.GetDataDir, state: hoststore.New(nil)}))

	err := provider.DisconnectRemoteVault(t.Context(), domain.VaultID("v-1"))
	if err == nil {
		t.Fatal("DisconnectRemoteVault succeeded without a server")
	}
	if want := noServerKey; !strings.Contains(err.Error(), want) {
		t.Errorf("DisconnectRemoteVault failed with %q, want it to contain %q", err.Error(), want)
	}
}
