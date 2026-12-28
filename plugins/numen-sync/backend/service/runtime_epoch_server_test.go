package service

import (
	"crypto/rand"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account/accounttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health/healthtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
	accountadapter "github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/account"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/storetest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/rotatevaultkeys"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/settingswire"
)

const (
	listVaultsPath    = "/numen.v1.VaultsService/ListVaults"
	readStoreFilePath = "/numen.v1.HostStoreService/ReadStoreFile"
	errorCodeNotFound = 1
)

func encodeBytesField(number uint64, value []byte) []byte {
	encoded := binary.AppendUvarint(nil, number<<3|2)
	encoded = binary.AppendUvarint(encoded, checkedint.ClampUint64(len(value)))
	return append(encoded, value...)
}

func newHostOfOneVault(t *testing.T) hostcall.Endpoint {
	t.Helper()
	// The plugin cannot import the types of the host protocol, so the answers are protobuf encoded here.
	vault := slices.Concat(encodeBytesField(1, []byte("Laptop")), encodeBytesField(2, []byte("Laptop")), encodeBytesField(3, []byte("/Laptop")))
	answers := map[string][]byte{listVaultsPath: encodeBytesField(1, vault), readStoreFilePath: {1 << 3, errorCodeNotFound}}
	served := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/proto")
		w.WriteHeader(http.StatusOK)
		if _, err := w.Write(answers[r.URL.Path]); err != nil {
			t.Errorf("the host did not answer %s: %v", r.URL.Path, err)
		}
	}))
	t.Cleanup(served.Close)
	return hostcall.Endpoint{BaseURL: served.URL, Token: "token"}
}

// signer is the identity of a device: the host signs for Numen Sync, and the fake signs for another plugin.
type signer struct {
	*accountadapter.Account
	*accounttest.Fake
}

func startSessionOf(t *testing.T, server *stacktest.Server, clock *stacktest.Clock, fake *accounttest.Fake) *stacktest.Session {
	t.Helper()
	endpoint, err := hostcall.ReadVars(fake.BuildVars("token"))
	if err != nil {
		t.Fatal(err)
	}
	c := stacktest.NewSession(server, clock, signer{Account: accountadapter.New(account.NewClient(endpoint)), Fake: fake})
	if err := c.SignIn(t.Context()); err != nil {
		t.Fatal(err)
	}
	return c
}

// newSyncedVaultOfANewEpoch returns the identity of a device that made the synced vault "Test". Another device then restored the
// identity, which moved the account to a new epoch of keys, and gave the vault a key of it. The first device was not told.
func newSyncedVaultOfANewEpoch(t *testing.T) (*stacktest.Server, *accounttest.Fake) {
	t.Helper()
	clock := stacktest.NewClock(stacktest.GetStart())
	server := stacktest.NewServer(t, clock)
	words := stacktest.NewWords(t)
	first := accounttest.NewFake(t, accountprotocol.SignInPluginID)
	first.SetClock(clock)
	first.StartRestore(words)
	owner := startSessionOf(t, server, clock, first)
	owner.Subscribe(t, server.Stack, stacktest.DefaultPlan)
	healthEndpoint, err := hostcall.ReadVars(healthtest.NewHost(t).BuildVars("token"))
	if err != nil {
		t.Fatal(err)
	}
	host := storetest.NewHost("Test")
	connecting := catalog.NewConnectVault(owner.NewCatalogs(host, owner.NewState(host), health.NewClient(healthEndpoint)).NewCatalogDeps())
	if err := connecting.Execute(t.Context(), catalog.ConnectInput{VaultID: "Test", Mode: catalog.ModeNew, RemoteID: ""}); err != nil {
		t.Fatal(err)
	}

	second := accounttest.NewFake(t, accountprotocol.SignInPluginID)
	second.SetClock(clock)
	second.StartRestoreAsCore(words)
	endpoint, err := hostcall.ReadVars(second.BuildVars("token"))
	if err != nil {
		t.Fatal(err)
	}
	if err := account.NewClient(endpoint).CompleteRestore(t.Context(), first.Public().Chain); err != nil {
		t.Fatal(err)
	}
	restored := startSessionOf(t, server, clock, second)
	empty := storetest.NewHost()
	log := restored.NewCatalogs(empty, restored.NewState(empty), nil).Log
	keys, err := rotatevaultkeys.NewRotateVaultKeys(rotatevaultkeys.Deps{
		Catalog: log.Catalog, Format: log.Format, Bodies: log.Bodies, Chain: log.Chain, Crypto: log.Crypto, Identity: log.Identity,
		Host: empty, State: restored.NewState(empty), Random: rand.Reader, Core: nil,
	}).RotateRemote(t.Context(), restored.ReadCatalog(t)[0].GetVaultId())
	if err != nil || len(keys) != 2 {
		t.Fatalf("keys = %d, error = %v, want the synced vault given a key of the new epoch", len(keys), err)
	}
	return server, first
}

func TestRuntime_GetAVaultFromTheCloudListsTheVaultsAfterAnotherComputerMovedTheKeysToANewEpoch(t *testing.T) {
	server, first := newSyncedVaultOfANewEpoch(t)
	_, backend := newComputerOf(t, first, newHostOfOneVault(t)).startWith(t, map[string]string{
		settingswire.SettingServer: server.URL, settingswire.SettingSignInServer: server.AccountURL, settingswire.SettingEpochRoot: os.Getenv(stacktest.EnvRootKey),
	})
	var listed api.ListRemoteVaultsResponse
	var err error
	waitUntil(t, "a list of the cloud vaults", func() bool {
		listed, err = backend.Vaults.ListRemoteVaults(t.Context(), api.ListRemoteVaultsRequest{})
		return err == nil
	})

	if err != nil {
		t.Fatalf("Get a vault from the cloud listed no vault: %v", err)
	}
	if len(listed.Vaults) != 1 || listed.Vaults[0].Name != "Test" {
		t.Errorf("cloud vaults = %+v, want the synced vault \"Test\"", listed.Vaults)
	}
}
