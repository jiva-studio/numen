package commit_test

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/wiretest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/commit"
)

type setup struct {
	c      *synctest.Computer
	server *stacktest.Server
	vault  transfer.Vault
}

func newSetup(t *testing.T) *setup {
	t.Helper()
	return newSetupOnPlan(t, synctest.DefaultPlan)
}

func newSetupOnPlan(t *testing.T, plan string) *setup {
	t.Helper()
	clock := stacktest.NewClock(stacktest.GetStart())
	server := stacktest.NewServer(t, clock)
	c := synctest.NewFirstComputerOnPlan(t, server, clock, "Test", stacktest.NewWords(t), plan)
	c.Connect(t, "Test")
	return &setup{c: c, server: server, vault: c.GetVault(t, "Test")}
}

func (s *setup) run(t *testing.T, files ...transfer.File) []ports.CommitOutcome {
	t.Helper()
	outcomes, err := commit.NewCommitRevisions(s.c.CommitDeps()).Execute(t.Context(), ports.CommitInput{Vault: s.vault, Files: files})
	if err != nil {
		t.Fatal(err)
	}
	return outcomes
}

func (s *setup) read(t *testing.T) []*syncv1.StoredRevision {
	t.Helper()
	return s.c.ReadChanges(t, s.vault.ID)
}

func TestCommitRevisions_CommitsANewNoteAndThenItsChangeAsSignedRevisions(t *testing.T) {
	s := newSetup(t)

	outcomes := s.run(t, transfer.File{Path: "Shopping list.md", Content: []byte("milk"), ModifiedAt: 1_700_000_005_000_000_000})

	if len(outcomes) != 1 || outcomes[0].Status != transfer.Committed || len(outcomes[0].FileID) != 16 {
		t.Fatalf("outcomes = %+v, want one committed with a new file id of 16 bytes", outcomes)
	}
	stored := s.read(t)
	if len(stored) != 1 {
		t.Fatalf("server holds %d revisions, want 1", len(stored))
	}
	revision := stored[0].GetRevision()
	if !bytes.Equal(revision.GetVaultId(), s.vault.ID) || !bytes.Equal(revision.GetFileId(), outcomes[0].FileID) || len(revision.GetParentRev()) != 0 {
		t.Errorf("revision = vault %x, file %x, parent %x; want this vault, the new file and no parent",
			revision.GetVaultId(), revision.GetFileId(), revision.GetParentRev())
	}
	if revision.GetDeleted() || revision.GetEpoch() != 0 || len(revision.GetShareRootId()) != 0 {
		t.Errorf("revision deleted %v, epoch %d, share root %x; want a live, epoch 0, unshared revision",
			revision.GetDeleted(), revision.GetEpoch(), revision.GetShareRootId())
	}
	id := syncprotocol.GetRevisionID(revision)
	if !bytes.Equal(outcomes[0].RevID, id[:]) || !bytes.Equal(stored[0].GetRevId(), id[:]) {
		t.Error("the id of the outcome is not the id of the revision")
	}
	if !identity.VerifyForPlugin(revision.GetAuthorDeviceSignKey(), accountprotocol.SignInPluginID, syncprotocol.GetRevisionMessage(revision), [64]byte(revision.GetSignature())) {
		t.Error("the signature of the revision does not verify under the plugin id")
	}
	if !bytes.Equal(revision.GetPathHash(), note.HashPath(s.vault.Key, "Shopping list.md")) {
		t.Error("the path hash is not the keyed hash of the path")
	}
	meta := stacktest.OpenMeta(t, s.vault.Key, revision)
	if meta.Path != "Shopping list.md" || meta.Size != 4 || meta.MTime != 1_700_000_005_000_000_000 || meta.Hash != note.Hash([]byte("milk")) ||
		meta.Kind != "markdown" || len(meta.Key) != 32 {
		t.Errorf("meta = %+v, want the path, the plain size 4, the time, the hash, the kind markdown and a key of 32 bytes", meta)
	}
	if got := s.c.OpenBlob(t, s.vault.Key, revision); string(got) != "milk" {
		t.Errorf("blob opens to %q, want milk", got)
	}

	child := s.run(t, transfer.File{FileID: outcomes[0].FileID, ParentRev: outcomes[0].RevID, ParentVersion: 1, Path: "Shopping list.md", Content: []byte("bread")})[0]

	if child.Status != transfer.Committed || !bytes.Equal(child.FileID, outcomes[0].FileID) {
		t.Fatalf("outcome of the change = %+v, want committed as the same file", child)
	}
	stored = s.read(t)
	if len(stored) != 1 || !bytes.Equal(stored[0].GetRevision().GetParentRev(), outcomes[0].RevID) || !bytes.Equal(stored[0].GetRevId(), child.RevID) {
		t.Fatalf("head = %v, want the change with the first revision as its parent", stored)
	}
	if got := s.c.OpenBlob(t, s.vault.Key, stored[0].GetRevision()); string(got) != "bread" {
		t.Errorf("head blob opens to %q, want bread", got)
	}
}

func TestCommitRevisions_UploadsNoPlainText(t *testing.T) {
	s := newSetup(t)

	s.run(t, transfer.File{Path: "Shopping list.md", Content: []byte("milk and bread and eggs")})

	revision := s.read(t)[0].GetRevision()
	wire, err := wiretest.EncodeMessage(revision)
	if err != nil {
		t.Fatal(err)
	}
	stored := s.c.ReadStoredBlobs(t)
	for _, plain := range []string{"milk", "Shopping list", note.Hash([]byte("milk and bread and eggs"))} {
		if bytes.Contains(wire, []byte(plain)) || bytes.Contains(stored, []byte(plain)) {
			t.Errorf("the server holds %q as plain text", plain)
		}
	}
	if revision.GetBlobSize() != 56+4096+16 {
		t.Errorf("blob size = %d, want the padded size 4168 and not the size of the note", revision.GetBlobSize())
	}
}

func TestCommitRevisions_CommitsManyNotesInBatchesOfOneHundred(t *testing.T) {
	s := newSetup(t)
	files := make([]transfer.File, 205)
	for i := range files {
		files[i] = transfer.File{Path: fmt.Sprintf("n%03d.md", i), Content: []byte(fmt.Sprintf("note %d", i))}
	}

	outcomes := s.run(t, files...)

	for i, outcome := range outcomes {
		if outcome.Status != transfer.Committed || outcome.Path != files[i].Path {
			t.Fatalf("outcome %d = %+v, want committed for %s, in the order of the input", i, outcome, files[i].Path)
		}
	}
	if len(outcomes) != 205 || len(s.read(t)) != 205 {
		t.Errorf("%d outcomes and %d revisions on the server, want 205 of each", len(outcomes), len(s.read(t)))
	}
	if reserved := s.server.CountCalls(syncv1connect.BlobServiceReserveBlobsProcedure); reserved != 3 {
		t.Errorf("reservations = %d, want 3 for 205 files", reserved)
	}
}

func TestCommitRevisions_ReturnsTheQuotaTheServerRefusesOn(t *testing.T) {
	s := newSetupOnPlan(t, "prod_tiny")

	_, err := commit.NewCommitRevisions(s.c.CommitDeps()).Execute(t.Context(),
		ports.CommitInput{Vault: s.vault, Files: []transfer.File{{Path: "Shopping list.md", Content: []byte(stacktest.NewRandomText(t, 2<<20))}}})

	var quota syncprotocol.QuotaExceededError
	if !errors.As(err, &quota) || quota.Limit != 1<<20 {
		t.Errorf("error = %v, want QuotaExceededError with the limit of 1 MiB", err)
	}
	if stored := s.read(t); len(stored) != 0 {
		t.Errorf("server holds %d revisions, want none", len(stored))
	}
}

func TestCommitRevisions_SendsABodyAgainToItsURLAfterAFaultOfTheStorage(t *testing.T) {
	s := newSetup(t)
	s.server.AnswerBlobPuts(http.StatusServiceUnavailable)
	reserved := s.server.CountCalls(syncv1connect.BlobServiceReserveBlobsProcedure)

	outcomes := s.run(t, transfer.File{Path: "Groceries.md", Content: []byte("milk")})

	if outcomes[0].Status != transfer.Committed {
		t.Fatalf("outcome = %+v, want committed after the second upload", outcomes[0])
	}
	if got := s.server.CountCalls(syncv1connect.BlobServiceReserveBlobsProcedure) - reserved; got != 1 {
		t.Errorf("reservations = %d, want the one of the batch: the same URL takes the body again", got)
	}
}
