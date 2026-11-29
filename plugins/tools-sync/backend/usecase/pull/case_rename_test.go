package pull_test

import (
	"bytes"
	"context"
	"path"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

func TestPullChanges_KeepsTheFileWhenItsNewNameAliasesItsOldName(t *testing.T) {
	const firstContent = "---\ntitle: Report\n---\nreport contents"
	t.Run("same plaintext", func(t *testing.T) { checkPullCaseRename(t, firstContent, firstContent) })
	t.Run("changed plaintext", func(t *testing.T) { checkPullCaseRename(t, firstContent, firstContent+" with an edit") })
}

func checkPullCaseRename(t *testing.T, firstContent, content string) {
	t.Helper()
	const oldPath, newPath = "Report.md", "report.md"
	p := newPair(t)
	first := p.push(t, oldPath, firstContent, nil)
	p.pull(t, trustAll)
	useCaseInsensitiveVault(p, oldPath)

	head := p.push(t, newPath, content, &first)
	if bytes.Equal(first.Record.BlobID, head.Record.BlobID) {
		t.Fatal("the renamed file must have a new blob")
	}
	p.pull(t, trustAll)

	if got := p.readNote(t, newPath); got != content {
		t.Errorf("file at %q = %q, want %q", newPath, got, content)
	}
	if _, isPresent := p.b.ReadNote(target, oldPath); isPresent {
		t.Errorf("the file is still spelled %q on disk", oldPath)
	}
	records, err := p.b.State.ReadRecords(t.Context(), target)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].Path != newPath || !bytes.Equal(records[0].HeadRev, head.RevID) {
		t.Errorf("records = %+v, want only %q at head %x", records, newPath, head.RevID)
	}
	checkNextScan(t, p)
}

func checkNextScan(t *testing.T, p *pair) {
	t.Helper()
	p.b.Vaults.With(target).Reindex()
	reserved := p.server.CountCalls(syncv1connect.BlobServiceReserveBlobsProcedure)
	committed := p.server.CountCalls(syncv1connect.RevisionServiceCommitRevisionsProcedure)
	for range 2 {
		if err := p.b.Sync(t.Context(), target); err != nil {
			t.Fatal(err)
		}
		p.b.Clock.Advance(time.Minute)
	}
	if got := p.server.CountCalls(syncv1connect.BlobServiceReserveBlobsProcedure); got != reserved {
		t.Errorf("reservations grew from %d to %d after the rename", reserved, got)
	}
	if got := p.server.CountCalls(syncv1connect.RevisionServiceCommitRevisionsProcedure); got != committed {
		t.Errorf("commits grew from %d to %d after the rename", committed, got)
	}
}

func TestPullChanges_TrashesASeparateUnchangedFileAtTheOldSpelling(t *testing.T) {
	t.Run("same plaintext", func(t *testing.T) { checkSeparateCasePaths(t, "report contents") })
	t.Run("changed plaintext", func(t *testing.T) { checkSeparateCasePaths(t, "edited report") })
}

func checkSeparateCasePaths(t *testing.T, newContent string) {
	t.Helper()
	const oldPath, newPath, content = "Report.md", "report.md", "report contents"
	p := newPair(t)
	first := p.push(t, oldPath, content, nil)
	p.pull(t, trustAll)
	p.b.WriteNote(target, newPath, newContent)
	const thirdPath, thirdContent = "REPORT.md", "the third file"
	p.b.WriteNote(target, thirdPath, thirdContent)
	recordOtherPath(t, p, first, thirdPath)

	p.push(t, newPath, newContent, &first)
	p.pull(t, trustAll)

	if got := p.readNote(t, newPath); got != newContent {
		t.Errorf("file at %q = %q, want %q", newPath, got, newContent)
	}
	if _, isPresent := p.b.ReadNote(target, oldPath); isPresent {
		t.Errorf("the separate old file is still at %q", oldPath)
	}
	if got := p.b.Vaults.With(target).Trashed(); !slices.Equal(got, []string{oldPath}) {
		t.Errorf("trashed paths = %v, want only %q", got, oldPath)
	}
	if got := p.readNote(t, thirdPath); got != thirdContent {
		t.Errorf("file at %q = %q, want %q", thirdPath, got, thirdContent)
	}
}

func TestPullChanges_KeepsTheFileAndItsNeighborWhenTheParentNameIsAnAlias(t *testing.T) {
	const oldPath, newPath, neighbor = "Folder/Report.md", "folder/Report.md", "Folder/Notes.md"
	const content = "report contents"
	p := newPair(t)
	first := p.push(t, oldPath, content, nil)
	p.push(t, neighbor, "notes", nil)
	p.pull(t, trustAll)
	useCaseInsensitiveVault(p, oldPath)

	head := p.push(t, newPath, content, &first)
	p.pull(t, trustAll)

	stat, err := p.b.Host.GetFiles(target).StatFile(t.Context(), newPath)
	if err != nil || stat.Hash != note.Hash([]byte(content)) {
		t.Errorf("file at %q has stat %+v and error %v, want the report", newPath, stat, err)
	}
	if got := p.readNote(t, neighbor); got != "notes" {
		t.Errorf("neighbor at %q = %q, want notes", neighbor, got)
	}
	if got := p.b.Vaults.With(target).Trashed(); len(got) != 0 {
		t.Errorf("trashed paths = %v, want none", got)
	}
	checkNextScan(t, p)
	p.push(t, newPath, content+" edited", &head)
	p.pull(t, trustAll)
	if got := p.readNote(t, oldPath); got != content+" edited" {
		t.Errorf("file at %q = %q, want the remote edit", oldPath, got)
	}
	checkNextScan(t, p)
}

func TestPullChanges_KeepsAnAliasedFileClaimedByAnotherRecord(t *testing.T) {
	t.Run("equivalent target", func(t *testing.T) { checkAliasedPathClaim(t, "report.md") })
	t.Run("different folder", func(t *testing.T) { checkAliasedPathClaim(t, "Archive/Report.md") })
}

func checkAliasedPathClaim(t *testing.T, newPath string) {
	t.Helper()
	const oldPath, content = "Report.md", "report contents"
	p := newPair(t)
	first := p.push(t, oldPath, content, nil)
	p.pull(t, trustAll)
	useCaseInsensitiveVault(p, oldPath)
	recordOtherPath(t, p, first, "REPORT.md")

	p.push(t, newPath, content, &first)
	p.pull(t, trustAll)

	if got := p.readNote(t, oldPath); got != content {
		t.Errorf("file at %q = %q, want the claimed contents %q", oldPath, got, content)
	}
	if got := p.b.Vaults.With(target).Trashed(); len(got) != 0 {
		t.Errorf("trashed paths = %v, want none", got)
	}
}

func recordOtherPath(t *testing.T, p *pair, first ports.CommitOutcome, otherPath string) {
	t.Helper()
	claim := first.Record
	claim.FileID = bytes.Repeat([]byte{0xca}, len(claim.FileID))
	claim.Path = otherPath
	if err := p.b.State.WriteRecords(t.Context(), target, []transfer.FileRecord{first.Record, claim}); err != nil {
		t.Fatal(err)
	}
}

func TestPullChanges_KeepsAnEditMadeAfterItWritesAFileThroughAnAlias(t *testing.T) {
	const oldPath, newPath = "Report.md", "report.md"
	p := newPair(t)
	first := p.push(t, oldPath, "previous text", nil)
	p.pull(t, trustAll)
	vault := useCaseInsensitiveVault(p, oldPath)
	vault.beforeMove = func() { p.b.WriteNote(target, oldPath, "local edit") }

	head := p.push(t, newPath, "new remote text", &first)
	p.pull(t, trustAll)

	records, err := p.b.State.ReadRecords(t.Context(), target)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || !bytes.Equal(records[0].HeadRev, head.RevID) {
		t.Errorf("records = %+v, want head %x", records, head.RevID)
	}
	if got := p.readNote(t, oldPath); got != "local edit" {
		t.Errorf("file at %q = %q, want the local edit", oldPath, got)
	}
	p.b.Vaults.With(target).Reindex()
	for range 2 {
		if err := p.b.Sync(t.Context(), target); err != nil {
			t.Fatal(err)
		}
		p.b.Clock.Advance(time.Minute)
	}
	records, err = p.b.State.ReadRecords(t.Context(), target)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || !bytes.Equal(records[0].FileID, head.FileID) || records[0].BaseHash != note.Hash([]byte("local edit")) {
		t.Errorf("records = %+v, want the original file ID %x with the local edit", records, head.FileID)
	}
}

func TestPullChanges_CleansUpWhenASeparateDestinationDisappears(t *testing.T) {
	t.Run("unchanged old file", func(t *testing.T) { checkDisappearingDestination(t, "previous text", false) })
	t.Run("edited old file", func(t *testing.T) { checkDisappearingDestination(t, "local edit", true) })
}

func checkDisappearingDestination(t *testing.T, local string, isKept bool) {
	t.Helper()
	const oldPath, newPath = "Report.md", "report.md"
	p := newPair(t)
	first := p.push(t, oldPath, "previous text", nil)
	p.pull(t, trustAll)
	p.b.WriteNote(target, oldPath, local)
	p.b.WriteNote(target, newPath, "new remote text")
	p.b.Host = &vaultWithMoveHook{
		Host: p.b.Host, Transfers: p.b.Host.GetTransfers(target),
		beforeMove: func() { p.b.Vaults.With(target).Remove(newPath) },
	}

	p.push(t, newPath, "new remote text", &first)
	p.pull(t, trustAll)

	if _, isPresent := p.b.ReadNote(target, newPath); isPresent {
		t.Errorf("a file reappeared at %q", newPath)
	}
	got, isPresent := p.b.ReadNote(target, oldPath)
	if isPresent != isKept || isKept && got != local {
		t.Errorf("file at %q = %q (exists %v), want existence %v and any local edit", oldPath, got, isPresent, isKept)
	}
}

type vaultWithMoveHook struct {
	ports.Host
	ports.Transfers
	beforeMove func()
}

func (v *vaultWithMoveHook) GetTransfers(domain.VaultID) ports.Transfers { return v }

func (v *vaultWithMoveHook) MoveFile(ctx context.Context, from, to string, baseline *domain.FileStat) (host.MoveFileResult, error) {
	v.beforeMove()
	return v.Transfers.MoveFile(ctx, from, to, baseline)
}

func useCaseInsensitiveVault(p *pair, filePath string) *caseInsensitiveVault {
	vault := &caseInsensitiveVault{
		Host: p.b.Host, Files: p.b.Host.GetFiles(target), Transfers: p.b.Host.GetTransfers(target), filePath: filePath,
	}
	p.b.Host = vault
	return vault
}

// caseInsensitiveVault resolves either spelling to the same file and keeps its stored spelling in the change feed.
type caseInsensitiveVault struct {
	ports.Host
	ports.Files
	ports.Transfers
	filePath   string
	beforeMove func()
}

func (v *caseInsensitiveVault) GetFiles(domain.VaultID) ports.Files         { return v }
func (v *caseInsensitiveVault) GetTransfers(domain.VaultID) ports.Transfers { return v }

func (v *caseInsensitiveVault) getPath(path string) string {
	if note.GetPathKey(path) == note.GetPathKey(v.filePath) {
		return v.filePath
	}
	return path
}

func (v *caseInsensitiveVault) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	stat, err := v.Files.StatFile(ctx, v.getPath(path))
	stat.Path = path
	return stat, err
}

func (v *caseInsensitiveVault) Write(ctx context.Context, path string, content []byte, baseline domain.FileStat) (domain.FileStat, error) {
	return v.Files.Write(ctx, v.getPath(path), content, baseline)
}

func (v *caseInsensitiveVault) MoveFile(ctx context.Context, from, to string, baseline *domain.FileStat) (host.MoveFileResult, error) {
	if v.beforeMove != nil {
		v.beforeMove()
	}
	source := v.getPath(from)
	if baseline != nil && baseline.Path == to && source == v.getPath(to) {
		observed := *baseline
		observed.Path = source
		baseline = &observed
	}
	if note.GetPathKey(path.Dir(source)) == note.GetPathKey(path.Dir(to)) {
		to = path.Join(path.Dir(source), path.Base(to))
	}
	if source == to {
		return host.MoveFileResult{Count: 1}, nil
	}
	result, err := v.Transfers.MoveFile(ctx, source, to, baseline)
	if err == nil && source == v.filePath {
		v.filePath = to
	}
	return result, err
}

func (v *caseInsensitiveVault) RemoveFile(ctx context.Context, path string, baseline *domain.FileStat) (host.RemoveFileResult, error) {
	return v.Transfers.RemoveFile(ctx, v.getPath(path), baseline)
}
