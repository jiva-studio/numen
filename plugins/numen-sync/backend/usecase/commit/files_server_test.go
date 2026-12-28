package commit_test

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/ownstacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/commit"
)

const (
	vaultID  = "Test"
	bigSize  = 65 << 20
	pdfBytes = "%PDF-1.7 the bytes of a report"
)

func (s *setup) move(t *testing.T, moves ...transfer.Move) []ports.CommitOutcome {
	t.Helper()
	outcomes, err := commit.NewCommitMoves(s.getDeps()).Execute(t.Context(), ports.MoveInput{Vault: s.vault, Moves: moves})
	if err != nil {
		t.Fatal(err)
	}
	return outcomes
}

func (s *setup) remove(t *testing.T, records ...transfer.FileRecord) []ports.CommitOutcome {
	t.Helper()
	outcomes, err := commit.NewCommitRemovals(s.getDeps()).Execute(t.Context(), transfer.RemoveInput{Vault: s.vault, Records: records})
	if err != nil {
		t.Fatal(err)
	}
	return outcomes
}

func (s *setup) countCalls(procedure string) int { return s.c.Server.CountCalls(procedure) }

func TestCommitMoves_CommitsAMetadataOnlyRevisionThatNamesTheBlobOfTheHead(t *testing.T) {
	s := newSetup(t)
	first := s.run(t, transfer.File{Path: "Papers/Report.pdf", Content: []byte(pdfBytes), ModifiedAt: 1_700_000_005_000_000_000})[0]
	before := s.read(t)[0].GetRevision()
	reserved := s.countCalls(syncv1connect.BlobServiceReserveBlobsProcedure)
	held := len(s.c.ReadStoredBlobs(t))

	outcomes := s.move(t, transfer.Move{Record: first.Record, To: "Papers/Old report.pdf"})

	if len(outcomes) != 1 || outcomes[0].Status != transfer.Committed || outcomes[0].Path != "Papers/Old report.pdf" {
		t.Fatalf("outcomes = %+v, want one committed at the new path", outcomes)
	}
	stored := s.read(t)
	if len(stored) != 1 || !bytes.Equal(stored[0].GetRevId(), outcomes[0].RevID) {
		t.Fatalf("the server holds %d heads, want the one of the move", len(stored))
	}
	revision := stored[0].GetRevision()
	if !bytes.Equal(revision.GetBlobId(), before.GetBlobId()) || !bytes.Equal(revision.GetBlobHash(), before.GetBlobHash()) || revision.GetBlobSize() != before.GetBlobSize() {
		t.Error("the revision of the move does not name the blob of the head, with its hash and size")
	}
	if !bytes.Equal(revision.GetParentRev(), first.RevID) || revision.GetDeleted() {
		t.Errorf("revision parent %x, deleted %v; want the first revision as parent and no removal", revision.GetParentRev(), revision.GetDeleted())
	}
	if !bytes.Equal(revision.GetPathHash(), note.HashPath(s.vault.Key, "Papers/Old report.pdf")) {
		t.Error("the path hash is not the hash of the new path")
	}
	if !identity.VerifyForPlugin(revision.GetAuthorDeviceSignKey(), accountprotocol.SignInPluginID, syncprotocol.GetRevisionMessage(revision), [64]byte(revision.GetSignature())) {
		t.Error("the signature of the revision of the move does not verify")
	}
	oldMeta, newMeta := stacktest.OpenMeta(t, s.vault.Key, before), stacktest.OpenMeta(t, s.vault.Key, revision)
	if newMeta.Path != "Papers/Old report.pdf" || newMeta.Hash != oldMeta.Hash || newMeta.Size != oldMeta.Size || !bytes.Equal(newMeta.Key, oldMeta.Key) || newMeta.Kind != "binary" {
		t.Errorf("meta = %+v, want the new path with the hash, the size, the kind and the key of the head", newMeta)
	}
	if got := s.countCalls(syncv1connect.BlobServiceReserveBlobsProcedure); got != reserved {
		t.Errorf("reservations grew from %d to %d, want none for a move", reserved, got)
	}
	if got := len(s.c.ReadStoredBlobs(t)); got != held {
		t.Errorf("the server holds %d bytes of blobs after the move, want the %d it held", got, held)
	}
	if plain := s.c.OpenBlob(t, s.vault.Key, revision); string(plain) != pdfBytes {
		t.Errorf("the blob of the moved file opens to %q, want the file", plain)
	}
	if outcomes[0].Record.Path != "Papers/Old report.pdf" || !bytes.Equal(outcomes[0].Record.HeadRev, outcomes[0].RevID) || outcomes[0].Record.BaseHash != first.Record.BaseHash {
		t.Errorf("record = %+v, want the new path and head with the base unchanged", outcomes[0].Record)
	}
}

func TestCommitRemovals_CommitsATombstoneWithNoBlobAndNoMetadata(t *testing.T) {
	s := newSetup(t)
	first := s.run(t, transfer.File{Path: "Papers/Report.pdf", Content: []byte(pdfBytes)})[0]

	outcomes := s.remove(t, first.Record)

	if len(outcomes) != 1 || outcomes[0].Status != transfer.Committed || outcomes[0].Path != "Papers/Report.pdf" {
		t.Fatalf("outcomes = %+v, want one committed removal", outcomes)
	}
	stored := s.read(t)
	if len(stored) != 1 || !stored[0].GetRevision().GetDeleted() || !bytes.Equal(stored[0].GetRevId(), outcomes[0].RevID) {
		t.Fatalf("heads = %v, want one tombstone", stored)
	}
	revision := stored[0].GetRevision()
	if len(revision.GetBlobId()) != 0 || len(revision.GetBlobHash()) != 0 || revision.GetBlobSize() != 0 || len(revision.GetEncMeta()) != 0 {
		t.Errorf("tombstone has a blob %x or metadata of %d bytes, want neither", revision.GetBlobId(), len(revision.GetEncMeta()))
	}
	if !bytes.Equal(revision.GetParentRev(), first.RevID) || !bytes.Equal(revision.GetFileId(), first.FileID) {
		t.Error("the tombstone is not a child of the head of the file it removes")
	}
	if !bytes.Equal(revision.GetPathHash(), note.HashPath(s.vault.Key, "Papers/Report.pdf")) {
		t.Error("the path hash of the tombstone is not the hash of the removed path")
	}
	if !identity.VerifyForPlugin(revision.GetAuthorDeviceSignKey(), accountprotocol.SignInPluginID, syncprotocol.GetRevisionMessage(revision), [64]byte(revision.GetSignature())) {
		t.Error("the signature of the tombstone does not verify")
	}
	if outcomes[0].Record.Path != "Papers/Report.pdf" || !bytes.Equal(outcomes[0].Record.FileID, first.FileID) {
		t.Errorf("record = %+v, want the record of the removed file", outcomes[0].Record)
	}
}

func TestCommitRevisions_CommitsAnEditOverTheRemovalOfItsFile(t *testing.T) {
	s := newSetup(t)
	first := s.run(t, transfer.File{Path: "Plan.md", Content: []byte("tea")})[0]
	removal := s.remove(t, first.Record)[0]
	edit := transfer.File{FileID: first.FileID, ParentRev: first.RevID, ParentVersion: first.Record.Version, Path: "Plan.md", Content: []byte("coffee")}

	outcome := s.run(t, edit)[0]

	if outcome.Status != transfer.ParentMismatch || outcome.Head == nil {
		t.Fatalf("outcome of the edit over the old head = %+v, want ParentMismatch with a head", outcome)
	}
	if !bytes.Equal(outcome.Head.ID, removal.RevID) || !outcome.Head.Revision.IsDeleted {
		t.Fatalf("head = %x, deleted %v; want the removal %x", outcome.Head.ID, outcome.Head.Revision.IsDeleted, removal.RevID)
	}

	edit.ParentRev, edit.ParentVersion = outcome.Head.ID, outcome.Head.Revision.FileVersion
	accepted := s.run(t, edit)[0]

	if accepted.Status != transfer.Committed || !bytes.Equal(accepted.FileID, first.FileID) {
		t.Fatalf("outcome of the edit over the removal = %+v, want committed as the same file", accepted)
	}
	stored := s.read(t)
	if len(stored) != 1 || stored[0].GetRevision().GetDeleted() || !bytes.Equal(stored[0].GetRevId(), accepted.RevID) {
		t.Fatalf("heads = %v, want the edit as the one live head", stored)
	}
	if revision := stored[0].GetRevision(); !bytes.Equal(revision.GetParentRev(), removal.RevID) {
		t.Errorf("parent = %x, want the removal %x", revision.GetParentRev(), removal.RevID)
	}
}

func TestCommitRevisions_RefusesANameThatDiffersOnlyInCaseFromAnotherFile(t *testing.T) {
	s := newSetup(t)
	first := s.run(t, transfer.File{Path: "Papers/Report.md", Content: []byte("tea")})[0]

	outcome := s.run(t, transfer.File{Path: "Papers/report.md", Content: []byte("coffee")})[0]

	if outcome.Status != transfer.CaseClash || !bytes.Equal(outcome.ExistingFileID, first.FileID) {
		t.Errorf("outcome = %+v, want CaseClash with the file %x that has the path", outcome, first.FileID)
	}
	if stored := s.read(t); len(stored) != 1 || !bytes.Equal(stored[0].GetRevId(), first.RevID) {
		t.Errorf("heads = %v, want only the first file", stored)
	}
}

func TestCommitRevisions_NamesNoHeadForAFileWhoseRemovalTheServerForgot(t *testing.T) {
	own := ownstacktest.Get(t)
	s := newSetup(t)
	first := s.run(t, transfer.File{Path: "Plan.md", Content: []byte("tea")})[0]
	s.remove(t, first.Record)
	own.ForgetRemovals(t)

	outcome := s.run(t, transfer.File{
		FileID: first.FileID, ParentRev: first.RevID, ParentVersion: first.Record.Version, Path: "Plan.md", Content: []byte("coffee"),
	})[0]
	accepted := s.run(t, transfer.File{Path: "Plan.md", Content: []byte("coffee")})[0]

	if outcome.Status != transfer.ParentMismatch || outcome.Head != nil {
		t.Errorf("outcome of the edit = %+v, want ParentMismatch with no head", outcome)
	}
	if accepted.Status != transfer.Committed || bytes.Equal(accepted.FileID, first.FileID) {
		t.Errorf("outcome of the new file = %+v, want committed with another file id", accepted)
	}
	if stored := s.read(t); len(stored) != 1 || !bytes.Equal(stored[0].GetRevId(), accepted.RevID) {
		t.Errorf("heads = %v, want only the new file", stored)
	}
}

func TestCommitRevisions_SendsAFullBatchInOneReservationAndOneCommit(t *testing.T) {
	s := newSetup(t)
	files := make([]transfer.File, note.BatchFiles)
	for i := range files {
		files[i] = transfer.File{Path: fmt.Sprintf("Recipes/Recipe %03d.md", i), Content: []byte("salt")}
	}

	outcomes := s.run(t, files...)

	for _, one := range outcomes {
		if one.Status != transfer.Committed {
			t.Fatalf("outcome of %s = %+v, want committed", one.Path, one)
		}
	}
	reserved, committed := s.countCalls(syncv1connect.BlobServiceReserveBlobsProcedure), s.countCalls(syncv1connect.RevisionServiceCommitRevisionsProcedure)
	if reserved != 1 || committed != 1 {
		t.Errorf("reservations = %d, commits = %d, want one of each for %d notes", reserved, committed, len(files))
	}
	if stored := s.read(t); len(stored) != len(files) {
		t.Errorf("the server holds %d notes, want %d", len(stored), len(files))
	}
}

func (s *setup) runBig(t *testing.T, file transfer.File) []ports.CommitOutcome {
	t.Helper()
	outcomes, err := commit.NewCommitRevisions(s.getDeps()).Execute(t.Context(), ports.CommitInput{VaultID: vaultID, Vault: s.vault, Files: []transfer.File{file}})
	if err != nil {
		t.Fatal(err)
	}
	return outcomes
}

func TestCommitRevisions_SendsABigFileInPartsAndForgetsItsUploadOnceCommitted(t *testing.T) {
	s := newSetup(t)
	source := stacktest.NewSource("Videos/Trip.bin", bigSize, 1, stacktest.GetStart().Add(-time.Hour))
	s.host.Serve(source)
	stat := source.GetStat()

	outcomes := s.runBig(t, transfer.File{Path: source.GetPath(), ModifiedAt: stat.ModTime.UnixNano(), Stat: &stat})

	if len(outcomes) != 1 || outcomes[0].Status != transfer.Committed {
		t.Fatalf("outcomes = %+v, want one committed", outcomes)
	}
	if got := s.countCalls(syncv1connect.BlobServiceReserveMultipartBlobProcedure); got != 1 {
		t.Errorf("multipart reservations = %d, want 1", got)
	}
	revision := s.read(t)[0].GetRevision()
	meta := stacktest.OpenMeta(t, s.vault.Key, revision)
	if meta.Hash != stat.Hash || meta.Size != bigSize || revision.GetBlobSize() != outcomes[0].Record.BlobSize || revision.GetBlobSize() <= 64<<20 {
		t.Errorf("meta = %+v, blob size %d; want the hash and the size of the file and a stored size above 64 MiB", meta, revision.GetBlobSize())
	}
	if uploads, err := s.state.ReadUploads(t.Context(), vaultID); err != nil || len(uploads) != 0 {
		t.Errorf("uploads = %+v, %v after the commit, want none", uploads, err)
	}
}

func TestCommitRevisions_KeepsTheUploadOfABigFileWhenTheServerRefusesItsParent(t *testing.T) {
	s := newSetup(t)
	first := s.run(t, transfer.File{Path: "Videos/Trip.bin", Content: []byte("small")})[0]
	source := stacktest.NewSource("Videos/Trip.bin", bigSize, 2, stacktest.GetStart().Add(-time.Hour))
	s.host.Serve(source)
	stat := source.GetStat()
	wrong := make([]byte, 32)
	if _, err := rand.Read(wrong); err != nil {
		t.Fatal(err)
	}

	outcomes := s.runBig(t, transfer.File{FileID: first.FileID, ParentRev: wrong, Path: source.GetPath(), ModifiedAt: stat.ModTime.UnixNano(), Stat: &stat})

	if outcomes[0].Status != transfer.ParentMismatch || outcomes[0].Head == nil || !bytes.Equal(outcomes[0].Head.ID, first.RevID) {
		t.Fatalf("outcome = %+v, want ParentMismatch with the first revision as head", outcomes[0])
	}
	uploads, err := s.state.ReadUploads(t.Context(), vaultID)
	if err != nil || len(uploads) != 1 || uploads[0].PartsDone != uploads[0].PartCount {
		t.Errorf("uploads = %+v, %v, want the finished upload kept until the pass decides", uploads, err)
	}
}
