package localchanges_test

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
)

func TestDetectMoves_FindsACaseOnlyRename(t *testing.T) {
	c := newComputer(t)
	records := []transfer.FileRecord{newRecord(1, "Notes/Plan.md", "buy milk")}
	c.WriteNote(vault, "Notes/plan.md", "buy milk")
	useCaseInsensitiveVault(c, "Notes/plan.md")

	found := detect(t, c, records)
	c.Clock.Advance(synctest.RemovalDelay)
	waited := detect(t, c, records)

	if len(found.Moves) != 1 || found.Moves[0].Record.Path != "Notes/Plan.md" || found.Moves[0].To != "Notes/plan.md" {
		t.Errorf("moves = %+v, want Notes/Plan.md moved to Notes/plan.md: the stat of the old name found the renamed file", found.Moves)
	}
	if len(waited.Removals) != 0 {
		t.Errorf("removals after the delay = %v, want none for a renamed file", getRemovedPaths(waited))
	}
}

func TestDetectMoves_FindsNoMoveBetweenTwoFilesWhoseNamesDifferOnlyInCase(t *testing.T) {
	c := newComputer(t)
	c.WriteNote(vault, "Notes/Plan.md", "buy milk")
	records := []transfer.FileRecord{newRecord(1, "Notes/Plan.md", "buy milk")}
	c.WriteNote(vault, "Notes/plan.md", "buy milk")

	found := detect(t, c, records)

	if len(found.Moves) != 0 || len(found.Removals) != 0 {
		t.Errorf("moves = %+v, removals = %v, want neither while both files are on disk", found.Moves, getRemovedPaths(found))
	}
}

func useCaseInsensitiveVault(c *synctest.Computer, filePath string) {
	c.Host = &caseInsensitiveVault{Host: c.Host, Files: c.Host.GetFiles(vault), filePath: filePath}
}

// caseInsensitiveVault finds the file under any spelling of its name and, like os.Stat, answers with the asked path.
type caseInsensitiveVault struct {
	ports.Host
	ports.Files
	filePath string
}

func (v *caseInsensitiveVault) GetFiles(domain.VaultID) ports.Files { return v }

func (v *caseInsensitiveVault) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	stored := path
	if note.GetPathKey(path) == note.GetPathKey(v.filePath) {
		stored = v.filePath
	}
	stat, err := v.Files.StatFile(ctx, stored)
	stat.Path = path
	return stat, err
}
