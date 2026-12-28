package syncvault_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault"
)

const formerServer = "http://127.0.0.1:8791"

func moveLinkToFormerServer(t *testing.T, c *synctest.Computer, id domain.VaultID) {
	t.Helper()
	if err := hoststore.NewLinks(hoststore.New(c.Host).WithServer(formerServer)).WriteLink(t.Context(), id, c.Link(t, id)); err != nil {
		t.Fatal(err)
	}
}

func TestSyncVault_AVaultSyncedWithTheFormerSyncServerIsNotSyncedWithTheNewOne(t *testing.T) {
	p := newPair(t)
	p.a.WriteNote(source, "Shopping list.md", "milk")
	sync(t, p.a, source)
	moveLinkToFormerServer(t, p.a, source)
	p.a.WriteNote(source, "Shopping list.md", "bread")

	err := p.a.Sync(t.Context(), source)

	if !errors.Is(err, syncvault.ErrNotConnected) {
		t.Errorf("pass over the vault = %v, want ErrNotConnected", err)
	}
	if p.a.HasItem(textEpochUntrusted) || p.a.HasItem(textEpochMismatch) {
		t.Errorf("health items = %+v, want no item about a restore of the sync server", p.a.Health.List())
	}
	if got := p.a.Link(t, source).Server; got != formerServer {
		t.Errorf("server of the link = %s, want the link of the former sync server kept", got)
	}
}

func TestConnectVault_SyncThisVaultLinksAVaultOfTheFormerSyncServerToTheNewOneAndUploads(t *testing.T) {
	p := newPair(t)
	p.a.WriteNote(source, "Shopping list.md", "milk")
	sync(t, p.a, source)
	former := p.a.Link(t, source).RemoteVaultID
	moveLinkToFormerServer(t, p.a, source)

	p.a.Connect(t, source)
	sync(t, p.a, source)

	link := p.a.Link(t, source)
	if address, err := accountprotocol.NormalizeAddress(p.server.URL); err != nil || link.Server != address {
		t.Errorf("server of the link = %s, want %s", link.Server, p.server.URL)
	}
	if link.RemoteVaultID == former {
		t.Error("the vault kept the synced vault of the former sync server")
	}
	if got := len(p.a.ReadChanges(t, p.a.GetRemoteID(t, source))); got != 1 {
		t.Errorf("the new synced vault holds %d notes, want Shopping list.md", got)
	}
}
