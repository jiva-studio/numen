package hoststore_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
)

func TestProgress_WritesTheSightingsAndTheShareStatesAsJSONFiles(t *testing.T) {
	vault := hosttest.CreateOnDisk(t, vaultName, nil)
	host := synctest.Host{Root: vault}
	id := vault.Vault().ID
	progress := hoststore.NewProgress(hoststore.New(host))

	seen := map[string]note.FileSnapshot{"a.md": {Hash: "h", Size: 1, ModifiedAt: 2, SourceID: 3, SeenAt: 4}}
	if err := progress.WriteSightings(t.Context(), id, seen); err != nil {
		t.Fatal(err)
	}
	if err := progress.WriteShareStates(t.Context(), id, []share.Progress{{ShareRootID: "aa", Phase: share.PhaseActive}}); err != nil {
		t.Fatal(err)
	}

	for file, want := range map[string]string{
		"notes.json":  `{"notes":{"a.md":{"hash":"h","size":1,"mtime":2,"sourceId":3,"seenAt":4}}}`,
		"shares.json": `{"shares":[{"shareRootId":"aa","phase":"active"}]}`,
	} {
		got, err := host.Store(id).Read(t.Context(), file)
		if err != nil || string(got) != want {
			t.Errorf("%s = %s, %v, want %s", file, got, err, want)
		}
	}
	read, err := progress.ReadSightings(t.Context(), id)
	if err != nil || read["a.md"] != seen["a.md"] {
		t.Errorf("sightings = %+v, %v, want %+v", read, err, seen)
	}
}

func TestAccount_WritesTheOwnedSharesAsAJSONFile(t *testing.T) {
	vault := hosttest.CreateOnDisk(t, vaultName, nil)
	host := synctest.Host{Root: vault}
	id := vault.Vault().ID
	account := hoststore.NewAccount(hoststore.New(host))
	row := share.OwnedShare{ShareRootID: "aa", Version: 3, HeadID: []byte{1}, ChainHash: []byte{2}, Key: []byte{3}, Sealed: []byte{4}}

	if err := account.WriteOwnedShares(t.Context(), []share.OwnedShare{row}); err != nil {
		t.Fatal(err)
	}

	got, err := host.Store(id).Read(t.Context(), "owned-shares.json")
	want := `{"shares":[{"shareRootId":"aa","version":3,"headId":"AQ==","chainHash":"Ag==","key":"Aw==","sealed":"BA=="}]}`
	if err != nil || string(got) != want {
		t.Errorf("owned-shares.json = %s, %v, want %s", got, err, want)
	}
	read, err := account.ReadOwnedShares(t.Context())
	if err != nil || len(read) != 1 || read[0].Version != 3 || read[0].ShareRootID != "aa" {
		t.Errorf("owned shares = %+v, %v, want the row written", read, err)
	}
}
