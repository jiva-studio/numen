package hoststore_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	sdkhost "github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
)

const (
	localServer  = "http://127.0.0.1:8791"
	publicServer = "https://sync.numen.md"
)

func newVault(t *testing.T) (*hoststore.State, synctest.Host, domain.VaultID) {
	t.Helper()
	vault := hosttest.CreateOnDisk(t, vaultName, nil)
	host := synctest.Host{Root: vault}
	return hoststore.New(host), host, vault.Vault().ID
}

func TestWriteLink_StoresTheAddressOfTheSyncServer(t *testing.T) {
	state, host, id := newVault(t)

	if err := hoststore.NewLinks(state.WithServer("HTTPS://Sync.Numen.md:443/")).WriteLink(t.Context(), id, vaultlink.Link{RemoteVaultID: "00"}); err != nil {
		t.Fatal(err)
	}

	var stored map[string]any
	raw, err := host.Store(id).Read(t.Context(), synctest.LinkFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	if stored["server"] != publicServer {
		t.Errorf("server of link.json = %v, want %s", stored["server"], publicServer)
	}
}

func TestReadLink_AVaultLinkedWithAnotherSyncServerIsNotConnected(t *testing.T) {
	state, _, id := newVault(t)
	if err := hoststore.NewLinks(state.WithServer(localServer)).WriteLink(t.Context(), id, vaultlink.Link{RemoteVaultID: "00", ServerSeq: 12}); err != nil {
		t.Fatal(err)
	}

	_, err := hoststore.NewLinks(state.WithServer(publicServer)).ReadLink(t.Context(), id)

	if !errors.Is(err, vaultlink.ErrOtherServer) || !errors.Is(err, vaultlink.ErrNotConnected) {
		t.Errorf("ReadLink = %v, want ErrOtherServer, which is ErrNotConnected", err)
	}
	link, err := hoststore.NewLinks(state.WithServer(localServer)).ReadLink(t.Context(), id)
	if err != nil || link.ServerSeq != 12 {
		t.Errorf("ReadLink on the first server = %+v, %v, want the kept link at seq 12", link, err)
	}
}

func TestReadLink_ALinkWithNoSyncServerIsNotConnected(t *testing.T) {
	state, _, id := newVault(t)
	if err := hoststore.NewLinks(state).WriteLink(t.Context(), id, vaultlink.Link{RemoteVaultID: "00"}); err != nil {
		t.Fatal(err)
	}

	_, err := hoststore.NewLinks(state.WithServer(publicServer)).ReadLink(t.Context(), id)

	if !errors.Is(err, vaultlink.ErrOtherServer) {
		t.Errorf("ReadLink = %v, want ErrOtherServer", err)
	}
}

func TestUpdateLink_DoesNotChangeTheLinkOfAnotherSyncServer(t *testing.T) {
	state, _, id := newVault(t)
	if err := hoststore.NewLinks(state.WithServer(localServer)).WriteLink(t.Context(), id, vaultlink.Link{RemoteVaultID: "00", ServerSeq: 12}); err != nil {
		t.Fatal(err)
	}

	err := hoststore.NewLinks(state.WithServer(publicServer)).UpdateLink(t.Context(), id, func(link *vaultlink.Link) error {
		link.ServerSeq = 0
		return nil
	})

	if !errors.Is(err, vaultlink.ErrOtherServer) {
		t.Errorf("UpdateLink = %v, want ErrOtherServer", err)
	}
	if link, err := hoststore.NewLinks(state.WithServer(localServer)).ReadLink(t.Context(), id); err != nil || link.ServerSeq != 12 {
		t.Errorf("link = %+v, %v, want seq 12 unchanged", link, err)
	}
}

func TestReadJournal_SkipsTheJournalOfAnotherSyncServer(t *testing.T) {
	state, _, _ := newVault(t)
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

func TestForgetVault_RemovesTheAbsentFileEntriesOfTheVault(t *testing.T) {
	state, host, id := newVault(t)
	host.Root.WriteFile("Shopping list.md", "milk")
	listed := []sdkhost.AbsentFile{
		{Path: "Lecture.mp3", Size: 4, ModTime: time.Unix(1, 0), Hash: domain.HashContent([]byte("song"))},
		{Path: "Trips/Map.pdf", Size: 3, ModTime: time.Unix(1, 0), Hash: domain.HashContent([]byte("map"))},
	}
	if err := host.GetAbsent(id).PutAbsentFiles(t.Context(), listed); err != nil {
		t.Fatal(err)
	}
	if err := hoststore.NewLinks(state.WithServer(localServer)).WriteLink(t.Context(), id, vaultlink.Link{RemoteVaultID: "00"}); err != nil {
		t.Fatal(err)
	}

	if err := hoststore.NewLinks(state.WithServer(localServer)).ForgetVault(t.Context(), id); err != nil {
		t.Fatal(err)
	}

	if left, err := host.GetAbsent(id).ListAbsentFiles(t.Context()); err != nil || len(left) != 0 {
		t.Errorf("listed files = %+v, %v, want none after the vault is forgotten", left, err)
	}
	if content, _, err := host.GetFiles(id).Read(t.Context(), "Shopping list.md"); err != nil || string(content) != "milk" {
		t.Errorf("Shopping list.md = %q, %v, want milk kept", content, err)
	}
}
