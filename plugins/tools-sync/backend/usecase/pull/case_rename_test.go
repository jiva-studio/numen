package pull_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

func TestPullChanges_KeepsTheFileWhenItsNewNameAliasesItsOldName(t *testing.T) {
	const oldPath, newPath, content = "Report.md", "report.md", "report contents"
	p := newPair(t)
	first := p.push(t, oldPath, content, nil)
	p.pull(t, trustAll)
	p.b.Host = &caseInsensitiveVault{
		Host: p.b.Host, Files: p.b.Host.GetFiles(target), Transfers: p.b.Host.GetTransfers(target), filePath: oldPath,
	}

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
	record, isPresent := p.b.GetFileRow(t, target, newPath)
	if !isPresent || !bytes.Equal(record.HeadRev, head.RevID) {
		t.Errorf("head at %q = %x, want %x", newPath, record.HeadRev, head.RevID)
	}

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
	const oldPath, newPath, content = "Report.md", "report.md", "report contents"
	p := newPair(t)
	first := p.push(t, oldPath, content, nil)
	p.pull(t, trustAll)
	p.b.WriteNote(target, newPath, content)

	p.push(t, newPath, content, &first)
	p.pull(t, trustAll)

	if got := p.readNote(t, newPath); got != content {
		t.Errorf("file at %q = %q, want %q", newPath, got, content)
	}
	if _, isPresent := p.b.ReadNote(target, oldPath); isPresent {
		t.Errorf("the separate old file is still at %q", oldPath)
	}
}

// caseInsensitiveVault resolves either spelling to the same file and keeps its stored spelling in the change feed.
type caseInsensitiveVault struct {
	ports.Host
	ports.Files
	ports.Transfers
	filePath string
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

func (v *caseInsensitiveVault) MoveFile(ctx context.Context, from, to string, baseline *domain.FileStat) (host.MoveFileResult, error) {
	source := v.getPath(from)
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
