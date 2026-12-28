package catalog_test

import (
	"bytes"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/catalog"
)

type world struct {
	server *stacktest.Server
	clock  *stacktest.Clock
	words  []string
	first  *synctest.Computer
}

func newWorld(t *testing.T) *world {
	t.Helper()
	clock := stacktest.NewClock(stacktest.GetStart())
	server := stacktest.NewServer(t, clock)
	words := stacktest.NewWords(t)
	return &world{server: server, clock: clock, words: words, first: synctest.NewFirstComputer(t, server, clock, "Test", words)}
}

func (w *world) newSecond(t *testing.T) *synctest.Computer {
	t.Helper()
	return synctest.NewSecondComputer(t, w.server, w.clock, "Copy", w.words, w.first)
}

func listRemote(t *testing.T, c *synctest.Computer) []vaultlink.RemoteVault {
	t.Helper()
	vaults, err := catalog.NewListRemoteVaults(c.CatalogDeps()).Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return vaults
}

func TestConnectVault_AppendsTheCreatingEntryOfANewVault(t *testing.T) {
	w := newWorld(t)

	w.first.Connect(t, "Test")

	entries := w.first.ReadCatalog(t)
	if len(entries) != 1 {
		t.Fatalf("catalog has %d entries, want 1", len(entries))
	}
	entry := entries[0]
	public := w.first.Fake.Public()
	if entry.GetVersion() != 1 || len(entry.GetPrevHash()) != 0 || !entry.GetCreatesVault() || len(entry.GetVaultId()) != 16 {
		t.Errorf("entry = version %d, prev %x, creates %v, vault %x; want version 1, no prev, creating, 16 bytes",
			entry.GetVersion(), entry.GetPrevHash(), entry.GetCreatesVault(), entry.GetVaultId())
	}
	if !bytes.Equal(entry.GetAuthorDeviceSignKey(), public.DeviceSignKey) {
		t.Error("the author of the entry is not the device of this computer")
	}
	if !identity.VerifyForPlugin(entry.GetAuthorDeviceSignKey(), accountprotocol.SignInPluginID, syncprotocol.GetCatalogEntryMessage(entry), [64]byte(entry.GetSignature())) {
		t.Error("the signature of the entry does not verify under the plugin id")
	}
}

func TestConnectVault_SealsTheNameAndTheKeyInTheBody(t *testing.T) {
	w := newWorld(t)

	w.first.Connect(t, "Test")

	entry := w.first.ReadCatalog(t)[0]
	body := w.first.OpenCatalogBody(t, entry)
	if body.Name != "Test" || body.LocalID != "Test" || len(body.Key) != 32 {
		t.Errorf("body = %+v, want the name and the local id Test and a key of 32 bytes", body)
	}
	if bytes.Contains(entry.GetEncBody(), []byte("Test")) || bytes.Contains(entry.GetEncBody(), body.Key) {
		t.Error("the body on the server holds the name or the key as plain bytes")
	}
}

func TestConnectVault_SealsTheBodyForTheKeysOfTheAccountOnly(t *testing.T) {
	w := newWorld(t)
	w.first.Connect(t, "Test")
	entry := w.first.ReadCatalog(t)[0]
	stranger := synctest.NewFirstComputer(t, w.server, w.clock, "Other", stacktest.NewWords(t))

	_, err := stranger.Client.OpenData(t.Context(), synctest.GetCatalogContext(entry), entry.GetEncBody())

	if !errors.Is(err, account.ErrCannotOpen) {
		t.Errorf("a computer of another account opened the body: error = %v, want ErrCannotOpen", err)
	}
}

func TestConnectVault_StoresTheLinkWithTheVaultKeySealed(t *testing.T) {
	w := newWorld(t)

	w.first.Connect(t, "Test")

	entry := w.first.ReadCatalog(t)[0]
	body := w.first.OpenCatalogBody(t, entry)
	link := w.first.Link(t, "Test")
	if link.RemoteVaultID != hex.EncodeToString(entry.GetVaultId()) || link.CatalogName != "Test" || link.ServerSeq != 0 {
		t.Errorf("link = %+v, want the remote id %x, the name Test and no server position", link, entry.GetVaultId())
	}
	if bytes.Contains(link.SealedKey, body.Key) {
		t.Error("link.json holds the vault key as plain bytes")
	}
	if key := w.first.GetVault(t, "Test").Key; !bytes.Equal(key[:], body.Key) {
		t.Error("the sealed key of link.json opens to another key than the one of the catalog")
	}
}

func TestConnectVault_ConnectsAFolderOfASecondComputerToAnExistingVault(t *testing.T) {
	w := newWorld(t)
	w.first.Connect(t, "Test")
	second := w.newSecond(t)
	listed := listRemote(t, second)
	if len(listed) != 1 || listed[0].Name != "Test" || listed[0].IsConnected {
		t.Fatalf("remote vaults of the second computer = %+v, want Test, not connected", listed)
	}

	second.ConnectExisting(t, "Copy", listed[0].RemoteID)

	if link := second.Link(t, "Copy"); link.RemoteVaultID != w.first.Link(t, "Test").RemoteVaultID {
		t.Errorf("remote id of the copy = %s, want the one of the first computer", link.RemoteVaultID)
	}
	firstKey, secondKey := w.first.GetVault(t, "Test").Key, second.GetVault(t, "Copy").Key
	if firstKey != secondKey {
		t.Error("the second computer opened another vault key than the first one made")
	}
	if got := len(second.ReadCatalog(t)); got != 1 {
		t.Errorf("catalog has %d entries after the join, want 1", got)
	}
	if listed := listRemote(t, second); !listed[0].IsConnected {
		t.Error("the vault is not connected on the second computer after the join")
	}
}

func TestConnectVault_RefusesACopyOfAConnectedVault(t *testing.T) {
	w := newWorld(t)
	w.first.Connect(t, "Test")
	w.first.AddVault(t, "Test copy")
	w.first.Vaults.Store().With("Test copy").WriteFile(synctest.LinkFile, w.first.ReadStoreFile(t, "Test", synctest.LinkFile))

	asNew := catalog.NewConnectVault(w.first.CatalogDeps()).Execute(t.Context(), catalog.ConnectInput{VaultID: "Test copy", Mode: catalog.ModeNew})
	asExisting := catalog.NewConnectVault(w.first.CatalogDeps()).Execute(t.Context(),
		catalog.ConnectInput{VaultID: "Test copy", Mode: catalog.ModeExisting, RemoteID: w.first.Link(t, "Test").RemoteVaultID})

	if !errors.Is(asNew, catalog.ErrCopyOfConnectedVault) || !errors.Is(asExisting, catalog.ErrCopyOfConnectedVault) {
		t.Errorf("errors = %v and %v, want ErrCopyOfConnectedVault for both", asNew, asExisting)
	}
	if got := len(w.first.ReadCatalog(t)); got != 1 {
		t.Errorf("catalog has %d entries after the refusals, want 1", got)
	}
}

func TestListRemoteVaults_TrustsADeviceAddedAfterThisChain(t *testing.T) {
	w := newWorld(t)
	w.first.Connect(t, "Test")
	second := w.newSecond(t)
	second.AddVault(t, "Other")
	second.Connect(t, "Other")

	listed := listRemote(t, w.first)

	if len(listed) != 2 {
		t.Errorf("remote vaults = %+v, want the vault of the second computer as well", listed)
	}
}
