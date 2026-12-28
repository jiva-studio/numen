package pull_test

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/ownstacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/commit"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/pull"
)

const (
	source = "Test"
	target = "Copy"
)

type pair struct {
	own    *ownstacktest.Stack
	server *stacktest.Server
	a, b   *synctest.Computer
	vault  transfer.Vault
}

func newPair(t *testing.T) *pair {
	t.Helper()
	clock := stacktest.NewClock(stacktest.GetStart())
	server := stacktest.NewServer(t, clock)
	words := stacktest.NewWords(t)
	a := synctest.NewFirstComputer(t, server, clock, source, words)
	a.Connect(t, source)
	b := synctest.NewSecondComputer(t, server, clock, target, words, a)
	a.RotateVaultKeys(t)
	b.ConnectExisting(t, target, a.Link(t, source).RemoteVaultID)
	return &pair{server: server, a: a, b: b, vault: a.GetVault(t, source)}
}

func newOwnPair(t *testing.T) *pair {
	t.Helper()
	own := ownstacktest.Get(t)
	p := newPair(t)
	p.own = own
	return p
}

func (p *pair) push(t *testing.T, path, text string, previous *ports.CommitOutcome) ports.CommitOutcome {
	t.Helper()
	file := transfer.File{Path: path, Content: []byte(text)}
	if previous != nil {
		file.FileID, file.ParentRev, file.ParentVersion = previous.FileID, previous.RevID, previous.Record.Version
	}
	outcomes, err := commit.NewCommitRevisions(p.a.CommitDeps()).Execute(t.Context(), ports.CommitInput{Vault: p.vault, Files: []transfer.File{file}})
	if err != nil {
		t.Fatal(err)
	}
	if outcomes[0].Status != transfer.Committed {
		t.Fatalf("push of %s = %+v, want committed", path, outcomes[0])
	}
	return outcomes[0]
}

func trustAll([]byte) bool { return true }

func (p *pair) pull(t *testing.T, authors func([]byte) bool) restore.PullResult {
	t.Helper()
	result, err := p.b.PullDeps().NewPullChanges(p.b.NewUploadFile()).Execute(t.Context(), ports.PullInput{VaultID: target, IsAuthor: authors})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestPullChanges_RecordsTheBaseTheHeadAndThePositionOnTheServer(t *testing.T) {
	p := newPair(t)
	p.push(t, "Shopping list.md", "milk", nil)

	p.pull(t, trustAll)

	row, ok := p.b.GetFileRow(t, target, "Shopping list.md")
	if !ok || row.BaseHash != note.Hash([]byte("milk")) || len(row.HeadRev) == 0 || len(row.FileID) == 0 {
		t.Errorf("row = %+v (there: %v), want the hash of milk as base, the head and the file id", row, ok)
	}
	if link := p.b.Link(t, target); link.ServerSeq == 0 {
		t.Errorf("link = %+v, want the position on the server moved on", link)
	}
}

func TestPullChanges_KeepsTheNoteWhenTheHostRefusesTheWrite(t *testing.T) {
	p := newPair(t)
	first := p.push(t, "Shopping list.md", "milk", nil)
	p.pull(t, trustAll)
	p.push(t, "Shopping list.md", "bread", &first)
	p.b.Vaults.With(target).RefuseWriting("Shopping list.md", host.ErrStale)

	result := p.pull(t, trustAll)

	if text, _ := p.b.ReadNote(target, "Shopping list.md"); text != "milk" {
		t.Errorf("note = %q, want milk, unchanged", text)
	}
	if !slices.Equal(result.Conflicts, []string{"Shopping list.md"}) {
		t.Errorf("conflicts = %v, want the note", result.Conflicts)
	}
	if row, _ := p.b.GetFileRow(t, target, "Shopping list.md"); row.BaseHash != note.Hash([]byte("milk")) {
		t.Errorf("base = %s, want the old base of milk back", row.BaseHash)
	}
}

func TestPullChanges_SkipsARevisionOfAnAuthorItDoesNotTrust(t *testing.T) {
	p := newPair(t)
	p.push(t, "Shopping list.md", "milk", nil)

	result := p.pull(t, func([]byte) bool { return false })

	if _, ok := p.b.ReadNote(target, "Shopping list.md"); ok {
		t.Error("a note of an author that is not trusted was written")
	}
	if result.Unverified != 1 || len(result.Applied) != 0 {
		t.Errorf("result = %+v, want one unverified revision and none applied", result)
	}
}

func TestPullChanges_DownloadsNothingWhenNothingChanged(t *testing.T) {
	p := newPair(t)
	p.push(t, "Shopping list.md", "milk", nil)
	p.pull(t, trustAll)
	before := p.server.CountCalls(syncv1connect.BlobServiceGetBlobUrlsProcedure)

	result := p.pull(t, trustAll)

	if after := p.server.CountCalls(syncv1connect.BlobServiceGetBlobUrlsProcedure); after != before {
		t.Errorf("blob URL requests grew from %d to %d, want no download", before, after)
	}
	if len(result.Applied) != 0 {
		t.Errorf("applied = %v, want none", result.Applied)
	}
}

func TestPullChanges_ReportsSameWhenTheServerAnnouncedNoRestore(t *testing.T) {
	p := newPair(t)
	p.push(t, "Shopping list.md", "milk", nil)

	result := p.pull(t, trustAll)

	if result.Verdict != restore.Same || len(result.EpochID) != 0 {
		t.Errorf("result = %+v, want Same and no epoch id", result)
	}
}

type missingBlob struct {
	ports.PageBlobs
	missing []byte
}

func (b missingBlob) GetBlobPart(ctx context.Context, vaultID, blobID []byte, from, size int64) ([]byte, error) {
	if bytes.Equal(blobID, b.missing) {
		return nil, transfer.ErrBlobMissing
	}
	return b.PageBlobs.GetBlobPart(ctx, vaultID, blobID, from, size)
}

type powerLossHost struct{ ports.Host }

func (h powerLossHost) GetFiles(id domain.VaultID) ports.Files {
	return powerLossFiles{Files: h.Host.GetFiles(id)}
}

type powerLossFiles struct{ ports.Files }

func (powerLossFiles) Write(context.Context, string, []byte, domain.FileStat) (domain.FileStat, error) {
	return domain.FileStat{}, errors.New("power loss")
}

type recordsLostAfterOneWrite struct {
	pull.State
	writes int
}

func (s *recordsLostAfterOneWrite) WriteRecords(ctx context.Context, id domain.VaultID, records []transfer.FileRecord) error {
	s.writes++
	if s.writes > 1 {
		return errors.New("power loss")
	}
	return s.State.WriteRecords(ctx, id, records)
}

func TestPullChanges_DownloadsANoteAgainAfterAStopBetweenTheBaseAndTheWrite(t *testing.T) {
	p := newPair(t)
	first := p.push(t, "Shopping list.md", "milk", nil)
	p.pull(t, trustAll)
	p.push(t, "Shopping list.md", "bread", &first)
	deps := p.b.PullDeps()
	deps.Files.Vaults = powerLossHost{Host: p.b.Host}
	deps.State = &recordsLostAfterOneWrite{State: deps.State}
	if _, err := deps.NewPullChanges(p.b.NewUploadFile()).Execute(t.Context(), ports.PullInput{VaultID: target, IsAuthor: trustAll}); err != nil {
		t.Fatalf("pull = %v, want the file the host could not write skipped and no error", err)
	}
	if text, _ := p.b.ReadNote(target, "Shopping list.md"); text != "milk" {
		t.Fatalf("note after the stop = %q, want milk", text)
	}
	p.b.Clock.Advance(time.Hour)

	result := p.pull(t, trustAll)

	if text, _ := p.b.ReadNote(target, "Shopping list.md"); text != "bread" {
		t.Errorf("note = %q, want bread", text)
	}
	if len(result.Conflicts) != 0 {
		t.Errorf("conflicts = %v, want none", result.Conflicts)
	}
}

func TestPullChanges_KeepsPositionOnARevisionWhoseMetadataDoesNotOpenWithTheKeyOfItsEpoch(t *testing.T) {
	p := newPair(t)
	p.vault.Later[0].Key = [32]byte(bytes.Repeat([]byte{0x5a}, 32))
	p.push(t, "Shopping list.md", "milk", nil)

	result := p.pull(t, trustAll)

	if result.Unverified != 1 || len(result.Applied) != 0 {
		t.Errorf("result = %+v, want one unverified revision and none applied", result)
	}
	if link := p.b.Link(t, target); link.ServerSeq != 0 {
		t.Errorf("position on the server = %d, want it held at 0 until the key of the server opens the revision", link.ServerSeq)
	}
}

type countedRecordWrites struct {
	pull.State
	writes int
}

func (s *countedRecordWrites) WriteRecords(ctx context.Context, id domain.VaultID, records []transfer.FileRecord) error {
	s.writes++
	return s.State.WriteRecords(ctx, id, records)
}

func TestPullChanges_WritesNoRecordsWhenTheServerHasNothingNew(t *testing.T) {
	p := newPair(t)
	p.push(t, "Shopping list.md", "milk", nil)
	p.pull(t, trustAll)
	deps := p.b.PullDeps()
	state := &countedRecordWrites{State: deps.State, writes: 0}
	deps.State = state

	if _, err := deps.NewPullChanges(p.b.NewUploadFile()).Execute(t.Context(), ports.PullInput{VaultID: target, IsAuthor: trustAll}); err != nil {
		t.Fatalf("pull = %v", err)
	}

	if state.writes != 0 {
		t.Errorf("records written %d times, want none for a pull that brought nothing", state.writes)
	}
}
