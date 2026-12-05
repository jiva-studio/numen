package hoststore_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
)

func newRemovals() []transfer.Removal {
	return []transfer.Removal{{FileID: []byte{1}, Path: "a.pdf", BaseHash: "bh", RevID: []byte{2}}}
}

func getGivenAt() time.Time { return time.Date(2026, time.November, 23, 12, 0, 0, 0, time.UTC) }

const removalsJSON = `[{"fileId":"AQ==","path":"a.pdf","baseHash":"bh","revId":"Ag=="}]`

func newFiles() (records []transfer.FileRecord, uploads []transfer.UploadEntry, downloads []transfer.DownloadEntry) {
	records = []transfer.FileRecord{
		{
			FileID: []byte{1}, Path: "a.md", BaseHash: "bh", HeadRev: []byte{2}, Size: 3, ModifiedAt: 4, Kind: "markdown", BlobID: []byte{5},
			BlobHash: []byte{6}, BlobSize: 7, SealedKey: []byte{8}, Version: 9,
		},
		transfer.NewEmptyRecord(),
	}
	uploads = []transfer.UploadEntry{
		{
			Version: 1, FileID: []byte{1}, Path: "big.bin", PlainSize: 2, PlainHash: "ph", MTime: 3, ParentRev: []byte{4}, BlobID: []byte{5}, PartSize: 6,
			PartCount: 7, StoredSize: 8, Salt: []byte{9}, SealedKey: []byte{10}, PartsDone: 11, StoredHashState: []byte{12},
		},
		{},
	}
	downloads = []transfer.DownloadEntry{{
		FileID: []byte{1}, Path: "d.bin", BlobID: []byte{2}, Header: []byte{3}, NextChunk: 4, StoredHashState: []byte{5}, StagedName: "s", MetaHash: "mh",
		HeadRev: []byte{6},
	}}
	return records, uploads, downloads
}

const (
	recordsJSON = `{"files":[` +
		`{"fileId":"AQ==","path":"a.md","baseHash":"bh","headRev":"Ag==","size":3,"mtime":4,"kind":"markdown","blobId":"BQ==","blobHash":"Bg==","blobSize":7,"revKey":"CA==","version":9},` +
		`{"fileId":null,"path":"","baseHash":"","headRev":null,"size":0,"mtime":0,"kind":"","blobId":null,"blobHash":null,"blobSize":0,"revKey":null,"version":0}]}`
	uploadsJSON = `{"uploads":[` +
		`{"version":1,"fileId":"AQ==","path":"big.bin","plainSize":2,"plainHash":"ph","mtime":3,"parentRev":"BA==","blobId":"BQ==","partSize":6,"partCount":7,` +
		`"storedSize":8,"salt":"CQ==","sealedKey":"Cg==","partsDone":11,"storedHashState":"DA=="},` +
		`{"fileId":null,"path":"","plainSize":0,"plainHash":"","mtime":0,"parentRev":null,"blobId":null,"partSize":0,"partCount":0,"storedSize":0,"salt":null,` +
		`"sealedKey":null,"partsDone":0,"storedHashState":null}]}`
	downloadsJSON = `{"downloads":[{"fileId":"AQ==","path":"d.bin","blobId":"Ag==","header":"Aw==","nextChunk":4,"storedHashState":"BQ==",` +
		`"stagedName":"s","metaHash":"mh","headRev":"Bg=="}]}`
	pendingJSON  = `{"direction":"send","files":` + removalsJSON + `,"tracked":5,"createdAt":"2026-11-23T12:00:00Z"}`
	approvalJSON = `{"direction":"apply","choice":"remove","files":` + removalsJSON + `,"givenAt":"2026-11-23T12:00:00Z"}`
)

func TestLinks_WritesTheRecordsAndTheUnfinishedTransfersAsJSONFiles(t *testing.T) {
	vault := hosttest.CreateOnDisk(t, vaultName, nil)
	host := synctest.Host{Root: vault}
	id := vault.Vault().ID
	links := hoststore.NewLinks(hoststore.New(host))
	records, uploads, downloads := newFiles()

	for _, err := range []error{
		links.WriteRecords(t.Context(), id, records), links.WriteUploads(t.Context(), id, uploads), links.WriteDownloads(t.Context(), id, downloads),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}

	for file, want := range map[string]string{"files.json": recordsJSON, "uploads.json": uploadsJSON, "downloads.json": downloadsJSON} {
		got, err := host.Store(id).Read(t.Context(), file)
		if err != nil || string(got) != want {
			t.Errorf("%s = %s, %v, want %s", file, got, err, want)
		}
	}
}

func TestLinks_ReadsTheRecordsAndTheUnfinishedTransfersFromJSONFiles(t *testing.T) {
	vault := hosttest.CreateOnDisk(t, vaultName, nil)
	host := synctest.Host{Root: vault}
	id := vault.Vault().ID
	links := hoststore.NewLinks(hoststore.New(host))
	for file, content := range map[string]string{"files.json": recordsJSON, "uploads.json": uploadsJSON, "downloads.json": downloadsJSON} {
		if err := host.Store(id).Write(t.Context(), file, []byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	wantRecords, wantUploads, wantDownloads := newFiles()

	records, recordsErr := links.ReadRecords(t.Context(), id)
	uploads, uploadsErr := links.ReadUploads(t.Context(), id)
	downloads, downloadsErr := links.ReadDownloads(t.Context(), id)

	if recordsErr != nil || uploadsErr != nil || downloadsErr != nil {
		t.Fatalf("read errors = %v, %v, %v", recordsErr, uploadsErr, downloadsErr)
	}
	if !reflect.DeepEqual(records, wantRecords) || !reflect.DeepEqual(uploads, wantUploads) || !reflect.DeepEqual(downloads, wantDownloads) {
		t.Errorf("read = %+v, %+v, %+v, want %+v, %+v, %+v", records, uploads, downloads, wantRecords, wantUploads, wantDownloads)
	}
}

func TestRemovals_WritesThePausedRemovalsAndTheAnswerAsJSONFiles(t *testing.T) {
	vault := hosttest.CreateOnDisk(t, vaultName, nil)
	host := synctest.Host{Root: vault}
	id := vault.Vault().ID
	store := hoststore.NewRemovals(hoststore.New(host))
	paused := transfer.PausedRemovals{Direction: transfer.DirectionSend, Files: newRemovals(), Tracked: 5, CreatedAt: getGivenAt()}
	approval := transfer.Approval{Direction: transfer.DirectionApply, Choice: transfer.ChoiceRemove, Files: newRemovals(), GivenAt: getGivenAt()}

	if err := store.WritePending(t.Context(), id, paused); err != nil {
		t.Fatal(err)
	}
	if err := store.WriteApproval(t.Context(), id, approval); err != nil {
		t.Fatal(err)
	}

	for file, want := range map[string]string{"pending-deletions.json": pendingJSON, "answer-deletions.json": approvalJSON} {
		got, err := host.Store(id).Read(t.Context(), file)
		if err != nil || string(got) != want {
			t.Errorf("%s = %s, %v, want %s", file, got, err, want)
		}
	}
	readPaused, pausedErr := store.ReadPending(t.Context(), id)
	readApproval, approvalErr := store.ReadApproval(t.Context(), id)
	if pausedErr != nil || approvalErr != nil || !reflect.DeepEqual(*readPaused, paused) || !reflect.DeepEqual(*readApproval, approval) {
		t.Errorf("read = %+v, %+v, %v, %v, want the values written", readPaused, readApproval, pausedErr, approvalErr)
	}
}
