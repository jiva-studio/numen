package hoststore_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
)

func TestLinks_WritesTheUnrestoredFilesAsAJSONFile(t *testing.T) {
	vault := hosttest.CreateOnDisk(t, vaultName, nil)
	host := synctest.Host{Root: vault}
	id := vault.Vault().ID
	links := hoststore.NewLinks(hoststore.New(host))
	files := []restore.UnrestoredFile{
		{FileID: []byte{1}, Path: "a.pdf", HeadRev: []byte{2}, RecordedAt: 5, ServerRev: []byte{3}, ServerVersion: 7},
		{FileID: []byte{4}, Path: "b.pdf", HeadRev: []byte{5}, RecordedAt: 6},
	}

	if err := links.WriteUnrestoredFiles(t.Context(), id, files); err != nil {
		t.Fatal(err)
	}

	got, err := host.Store(id).Read(t.Context(), "unrestored.json")
	want := `{"files":[` +
		`{"fileId":"AQ==","path":"a.pdf","headRev":"Ag==","recordedAt":5,"serverRev":"Aw==","serverVersion":7},` +
		`{"fileId":"BA==","path":"b.pdf","headRev":"BQ==","recordedAt":6,"serverRev":null,"serverVersion":0}]}`
	if err != nil || string(got) != want {
		t.Errorf("unrestored.json = %s, %v, want %s", got, err, want)
	}
	read, err := links.ReadUnrestoredFiles(t.Context(), id)
	if err != nil || len(read) != 2 || string(read[0].ServerRev) != "\x03" || read[1].Path != "b.pdf" || read[1].ServerRev != nil {
		t.Errorf("unrestored files = %+v, %v, want the files written", read, err)
	}
}

func TestLinks_ReadsNoUnrestoredFilesFromAVaultThatKeepsNone(t *testing.T) {
	vault := hosttest.CreateOnDisk(t, vaultName, nil)
	links := hoststore.NewLinks(hoststore.New(synctest.Host{Root: vault}))

	read, err := links.ReadUnrestoredFiles(t.Context(), vault.Vault().ID)

	if err != nil || len(read) != 0 {
		t.Errorf("unrestored files = %+v, %v, want none", read, err)
	}
}
