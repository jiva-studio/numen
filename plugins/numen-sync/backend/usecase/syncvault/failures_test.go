package syncvault

import (
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// keyRejected is the key of the warning of the files whose body the storage rejected.
const keyRejected = "storage-rejected"

var errBadRequest = transfer.StorageError{
	Status: 400, Code: "InvalidRequest", Cause: errors.New("upload a blob: the storage answered 400 InvalidRequest: Missing required header"),
}

func rejectScans(_ int, in ports.CommitInput) ([]ports.CommitOutcome, error) {
	outcomes := make([]ports.CommitOutcome, len(in.Files))
	for i, file := range in.Files {
		if file.Path == "Scan.pdf" {
			outcomes[i] = ports.CommitOutcome{Path: file.Path, Status: transfer.StorageRejected, Record: transfer.NewEmptyRecord(), Failure: errBadRequest}
			continue
		}
		outcomes[i] = ports.CommitOutcome{
			Path: file.Path, Status: transfer.Committed, FileID: []byte(file.Path), RevID: []byte("rev"),
			Record: transfer.FileRecord{FileID: []byte(file.Path), Path: file.Path, HeadRev: []byte("rev")},
		}
	}
	return outcomes, nil
}

func (f *passFixture) runAgain(t *testing.T) {
	t.Helper()
	f.p = f.newPass()
	if err := f.use.run(t.Context(), f.p); err != nil {
		t.Fatalf("run() err = %v, want nil", err)
	}
}

func (f *passFixture) countUploads(path string) int {
	count := 0
	for _, in := range f.commit.Calls() {
		for _, file := range in.Files {
			if file.Path == path {
				count++
			}
		}
	}
	return count
}

func TestPassCommitsTheRestOfABatchAndSkipsAFileTheStorageRejected(t *testing.T) {
	f := newPassFixture(t)
	f.commit.Answer = rejectScans
	f.addSmallFile("Scan.pdf", []byte("%PDF-1.7"))
	f.addSmallFile("Groceries.md", []byte("milk"))
	f.scan.Changes = []transfer.Change{{Path: "Scan.pdf", Hash: "scan-v1", Size: 8}, {Path: "Groceries.md", Hash: "milk", Size: 4}}

	f.runAgain(t)

	if len(f.state.Records) != 1 || f.state.Records[0].Path != "Groceries.md" {
		t.Errorf("records = %+v, want Groceries.md committed", f.state.Records)
	}
	failures := f.state.Link.UploadFailures
	if len(failures) != 1 || failures[0].Path != "Scan.pdf" || failures[0].Hash != "scan-v1" || failures[0].FailedAt != f.clock.Time.Unix() {
		t.Fatalf("upload failures = %+v, want Scan.pdf with its hash and the time", failures)
	}
	item, isRaised := f.health.Reported[healthkey.Create(keyRejected, "vault-1")]
	if !isRaised || item.Text != "health.rejected" || item.Params["count"] != "1" || item.Detail != "Scan.pdf" {
		t.Errorf("health item = %+v, want the rejected file named", item)
	}
	if len(f.warned) != 1 || !errors.Is(f.warned[0], errBadRequest) {
		t.Errorf("logged %v, want the answer of the storage once", f.warned)
	}

	f.scan.Changes = f.scan.Changes[:1]
	f.clock.Time = f.clock.Time.Add(vaultlink.UploadRetryAfter - time.Minute)
	f.runAgain(t)

	if got := f.countUploads("Scan.pdf"); got != 1 {
		t.Errorf("uploads of Scan.pdf = %d, want 1: the same content waits for %v", got, vaultlink.UploadRetryAfter)
	}
	if _, isRaised := f.health.Reported[healthkey.Create(keyRejected, "vault-1")]; !isRaised {
		t.Error("the health item was cleared while the file waits")
	}

	f.clock.Time = f.clock.Time.Add(time.Minute)
	f.runAgain(t)

	if got := f.countUploads("Scan.pdf"); got != 2 {
		t.Errorf("uploads of Scan.pdf = %d, want 2: the wait has ended", got)
	}
}

func TestPassSendsARejectedFileAgainOnceItsContentChanges(t *testing.T) {
	f := newPassFixture(t)
	f.commit.Answer = rejectScans
	f.addSmallFile("Scan.pdf", []byte("%PDF-1.7"))
	f.scan.Changes = []transfer.Change{{Path: "Scan.pdf", Hash: "scan-v1", Size: 8}}
	f.runAgain(t)
	f.commit.Answer = nil
	f.commit.Outcomes = []ports.CommitOutcome{{
		Path: "Scan.pdf", Status: transfer.Committed, FileID: []byte("scan"), RevID: []byte("rev"),
		Record: transfer.FileRecord{FileID: []byte("scan"), Path: "Scan.pdf", HeadRev: []byte("rev")},
	}}

	f.scan.Changes = []transfer.Change{{Path: "Scan.pdf", Hash: "scan-v2", Size: 8}}
	f.runAgain(t)

	if got := f.countUploads("Scan.pdf"); got != 2 {
		t.Fatalf("uploads of Scan.pdf = %d, want 2: the new content is sent at once", got)
	}
	if len(f.state.Link.UploadFailures) != 0 {
		t.Errorf("upload failures = %+v, want none after the file was committed", f.state.Link.UploadFailures)
	}
	if _, isRaised := f.health.Reported[healthkey.Create(keyRejected, "vault-1")]; isRaised {
		t.Error("the health item stays after the file was committed")
	}
}
