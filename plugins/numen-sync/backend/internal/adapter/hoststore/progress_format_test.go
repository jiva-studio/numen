package hoststore_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/storetest"
)

func TestProgress_WritesTheSightingsAndTheShareStatesAsJSONFiles(t *testing.T) {
	host := storetest.NewHost(vaultID)
	progress := hoststore.NewProgress(hoststore.New(host))

	seen := map[string]note.FileSnapshot{"a.md": {Hash: "h", Size: 1, ModifiedAt: 2, SourceID: 3, SeenAt: 4}}
	if err := progress.WriteSightings(t.Context(), vaultID, seen); err != nil {
		t.Fatal(err)
	}
	if err := progress.WriteShareStates(t.Context(), vaultID, []share.Progress{{ShareRootID: "aa", Phase: share.PhaseActive}}); err != nil {
		t.Fatal(err)
	}

	for file, want := range map[string]string{
		"notes.json":  `{"notes":{"a.md":{"hash":"h","size":1,"mtime":2,"sourceId":3,"seenAt":4}}}`,
		"shares.json": `{"shares":[{"shareRootId":"aa","phase":"active"}]}`,
	} {
		if got := string(host.Stores[vaultID].Files[file]); got != want {
			t.Errorf("%s = %s, want %s", file, got, want)
		}
	}
	read, err := progress.ReadSightings(t.Context(), vaultID)
	if err != nil || read["a.md"] != seen["a.md"] {
		t.Errorf("sightings = %+v, %v, want %+v", read, err, seen)
	}
}

func TestAccount_WritesTheOwnedSharesAsAJSONFile(t *testing.T) {
	host := storetest.NewHost(vaultID)
	account := hoststore.NewAccount(hoststore.New(host))
	row := share.OwnedShare{ShareRootID: "aa", Version: 3, HeadID: []byte{1}, ChainHash: []byte{2}, Key: []byte{3}, Sealed: []byte{4}}

	if err := account.WriteOwnedShares(t.Context(), []share.OwnedShare{row}); err != nil {
		t.Fatal(err)
	}

	want := `{"shares":[{"shareRootId":"aa","version":3,"headId":"AQ==","chainHash":"Ag==","key":"Aw==","sealed":"BA=="}]}`
	if got := string(host.Stores[vaultID].Files["owned-shares.json"]); got != want {
		t.Errorf("owned-shares.json = %s, want %s", got, want)
	}
	read, err := account.ReadOwnedShares(t.Context())
	if err != nil || len(read) != 1 || read[0].Version != 3 || read[0].ShareRootID != "aa" {
		t.Errorf("owned shares = %+v, %v, want the row written", read, err)
	}
}
