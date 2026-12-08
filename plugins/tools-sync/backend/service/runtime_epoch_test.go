package service

import (
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/rotatevaultkeys"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/settingswire"
)

const (
	listVaultsPath    = "/numen.v1.VaultsService/ListVaults"
	readStoreFilePath = "/numen.v1.HostStoreService/ReadStoreFile"
	// errorCodeNotFound is ERROR_CODE_NOT_FOUND of numen.v1.ErrorCode.
	errorCodeNotFound = 1
)

// encodeBytesField encodes a protobuf field of the number that holds bytes, a string or a message.
func encodeBytesField(number uint64, value []byte) []byte {
	encoded := binary.AppendUvarint(nil, number<<3|2)
	encoded = binary.AppendUvarint(encoded, checkedint.ClampUint64(len(value)))
	return append(encoded, value...)
}

// newHostOfOneVault serves the host of an installation with the vault "Laptop", whose store holds no file and takes every
// write. The plugin cannot import the types of the host protocol, so the answers are encoded here.
func newHostOfOneVault(t *testing.T) hostcall.Endpoint {
	t.Helper()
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

// newSyncedVaultOfANewEpoch makes the vault "Test" of a first computer synced, then a second computer restores the identity
// from the recovery words, which moves the keys of the account to a new epoch, connects its vault "Copy" to the synced vault
// "Test" and gives it a key of that epoch. The first computer has not seen the new epoch.
func newSyncedVaultOfANewEpoch(t *testing.T) (*synctest.Server, *synctest.Computer) {
	t.Helper()
	clock := synctest.NewClock(synctest.GetStart())
	server := synctest.NewServer(t, clock)
	words := synctest.NewWords(t)
	first := synctest.NewFirstComputer(t, server, clock, "Test", words)
	first.Connect(t, "Test")
	first.WriteNote("Test", "Shopping list.md", "milk")
	if err := first.Sync(t.Context(), "Test"); err != nil {
		t.Fatal(err)
	}
	restored := synctest.NewRestoredComputer(t, server, clock, "Copy", words)
	restored.ConnectExisting(t, "Copy", first.Link(t, "Test").RemoteVaultID)
	if rotated, err := rotatevaultkeys.NewRotateVaultKeys(restored.RotateDeps()).Execute(t.Context()); err != nil || rotated != 1 {
		t.Fatalf("rotated = %d, error = %v, want the synced vault given a key of the new epoch", rotated, err)
	}
	return server, first
}

func TestRuntime_GetAVaultFromTheCloudListsTheVaultsAfterAnotherComputerMovedTheKeysToANewEpoch(t *testing.T) {
	server, first := newSyncedVaultOfANewEpoch(t)
	_, backend := newComputerOf(t, first.Fake, newHostOfOneVault(t)).startWith(t, map[string]string{
		settingswire.SettingServer: server.URL, settingswire.SettingEpochRoot: os.Getenv(synctest.EnvRootKey),
	})
	time.Sleep(quietPeriod)

	listed, err := backend.Vaults.ListRemoteVaults(t.Context(), api.ListRemoteVaultsRequest{})

	if err != nil {
		t.Fatalf("Get a vault from the cloud listed no vault: %v", err)
	}
	if len(listed.Vaults) != 1 || listed.Vaults[0].Name != "Test" {
		t.Errorf("cloud vaults = %+v, want the synced vault \"Test\"", listed.Vaults)
	}
}
