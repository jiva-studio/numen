package hoststore_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/hoststore"
)

const (
	localServer  = "http://127.0.0.1:8791"
	publicServer = "https://sync.numen.md"
)

func TestWriteLink_StoresTheAddressOfTheSyncServer(t *testing.T) {
	state, host := newVault()

	if err := hoststore.NewLinks(state.WithServer("HTTPS://Sync.Numen.md:443/")).WriteLink(t.Context(), vaultID, vaultlink.Link{RemoteVaultID: "00"}); err != nil {
		t.Fatal(err)
	}

	var stored map[string]any
	if err := json.Unmarshal(host.Stores[vaultID].Files["link.json"], &stored); err != nil {
		t.Fatal(err)
	}
	if stored["server"] != publicServer {
		t.Errorf("server of link.json = %v, want %s", stored["server"], publicServer)
	}
}

func TestReadLink_AVaultLinkedWithAnotherSyncServerIsNotConnected(t *testing.T) {
	state, _ := newVault()
	if err := hoststore.NewLinks(state.WithServer(localServer)).WriteLink(t.Context(), vaultID, vaultlink.Link{RemoteVaultID: "00", ServerSeq: 12}); err != nil {
		t.Fatal(err)
	}

	_, err := hoststore.NewLinks(state.WithServer(publicServer)).ReadLink(t.Context(), vaultID)

	if !errors.Is(err, vaultlink.ErrOtherServer) || !errors.Is(err, vaultlink.ErrNotConnected) {
		t.Errorf("ReadLink = %v, want ErrOtherServer, which is ErrNotConnected", err)
	}
	link, err := hoststore.NewLinks(state.WithServer(localServer)).ReadLink(t.Context(), vaultID)
	if err != nil || link.ServerSeq != 12 {
		t.Errorf("ReadLink on the first server = %+v, %v, want the kept link at seq 12", link, err)
	}
}

func TestReadLink_ALinkWithNoSyncServerIsNotConnected(t *testing.T) {
	state, _ := newVault()
	if err := hoststore.NewLinks(state).WriteLink(t.Context(), vaultID, vaultlink.Link{RemoteVaultID: "00"}); err != nil {
		t.Fatal(err)
	}

	_, err := hoststore.NewLinks(state.WithServer(publicServer)).ReadLink(t.Context(), vaultID)

	if !errors.Is(err, vaultlink.ErrOtherServer) {
		t.Errorf("ReadLink = %v, want ErrOtherServer", err)
	}
}

func TestUpdateLink_DoesNotChangeTheLinkOfAnotherSyncServer(t *testing.T) {
	state, _ := newVault()
	if err := hoststore.NewLinks(state.WithServer(localServer)).WriteLink(t.Context(), vaultID, vaultlink.Link{RemoteVaultID: "00", ServerSeq: 12}); err != nil {
		t.Fatal(err)
	}

	err := hoststore.NewLinks(state.WithServer(publicServer)).UpdateLink(t.Context(), vaultID, func(link *vaultlink.Link) error {
		link.ServerSeq = 0
		return nil
	})

	if !errors.Is(err, vaultlink.ErrOtherServer) {
		t.Errorf("UpdateLink = %v, want ErrOtherServer", err)
	}
	if link, err := hoststore.NewLinks(state.WithServer(localServer)).ReadLink(t.Context(), vaultID); err != nil || link.ServerSeq != 12 {
		t.Errorf("link = %+v, %v, want seq 12 unchanged", link, err)
	}
}

func TestReadJournal_SkipsTheJournalOfAnotherSyncServer(t *testing.T) {
	state, _ := newVault()
	journal := restore.Journal{Kind: restore.KindCatalog, Entries: [][]byte{[]byte("entry")}}
	if err := hoststore.NewAccount(state.WithServer(localServer)).WriteJournal(t.Context(), journal); err != nil {
		t.Fatal(err)
	}

	other, err := hoststore.NewAccount(state.WithServer(publicServer)).ReadJournal(t.Context(), restore.KindCatalog)
	if err != nil || len(other.Entries) != 0 {
		t.Errorf("journal of the new server = %d entries, %v, want none", len(other.Entries), err)
	}
	same, err := hoststore.NewAccount(state.WithServer(localServer)).ReadJournal(t.Context(), restore.KindCatalog)
	if err != nil || len(same.Entries) != 1 {
		t.Errorf("journal of the first server = %d entries, %v, want 1", len(same.Entries), err)
	}
}
