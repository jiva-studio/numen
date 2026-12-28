package catalog_test

import (
	"bytes"
	"testing"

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
