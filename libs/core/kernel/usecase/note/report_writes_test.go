package note_test

import (
	"errors"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

type reportedWrites struct {
	mu    sync.Mutex
	calls [][]error
}

func (r *reportedWrites) ReportWrites(_ domain.VaultID, outcomes ...error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, outcomes)
}

func (r *reportedWrites) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.calls)
}

func TestAMoveThatLandedIsReportedAsAWrite(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{"Work.md": "# Work\n"})
	reports := &reportedWrites{}
	move := note.NewReportedMove(c.move(), reports.ReportWrites)

	if _, err := move.Execute(t.Context(), c.vault, "Work.md", "Work.md"); err != nil {
		t.Fatal(err)
	}
	if reports.count() != 0 {
		t.Errorf("a move to the same path reported %d writes", reports.count())
	}
	if _, err := move.Execute(t.Context(), c.vault, "Missing.md", "Other.md"); err == nil {
		t.Fatal("a move of a missing note went ahead")
	}
	if reports.count() != 0 {
		t.Errorf("a move that did not land reported %d writes", reports.count())
	}
	if _, err := move.Execute(t.Context(), c.vault, "Work.md", "Done.md"); err != nil {
		t.Fatal(err)
	}
	if reports.count() != 1 {
		t.Errorf("a move that landed reported %d writes, want 1", reports.count())
	}
}

func TestARemovalThatTrashedIsReportedAsAWrite(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{"dir/Heat.md": "# Heat\n", "Work.md": "# Work\n"})
	reports := &reportedWrites{}
	remove := note.NewReportedRemoveNote(note.NewRemoveNote(c.remove(), vaultreader.Readers{}), reports.ReportWrites)

	if _, err := remove.Execute(t.Context(), c.vault, "dir", false); !errors.Is(err, edit.ErrNotANote) || !errors.Is(err, note.ErrFolder) {
		t.Errorf("a folder removal returned %v, want a not-a-note error over ErrFolder", err)
	}
	if reports.count() != 0 {
		t.Errorf("a refused folder reported %d writes", reports.count())
	}
	if _, err := remove.Execute(t.Context(), c.vault, "Work.md", false); err != nil {
		t.Fatal(err)
	}
	if reports.count() != 1 {
		t.Errorf("a trashed note reported %d writes, want 1", reports.count())
	}
}

func TestAFailedRenameReportsItsOutcome(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{"Work.md": "# Work\n"})
	reports := &reportedWrites{}
	rename := note.NewReportedRename(note.NewRename(c.moveDeps(), c.move(), nil), reports.ReportWrites)

	if _, err := rename.Execute(t.Context(), c.vault, "Missing.md", "Other"); err == nil {
		t.Fatal("a rename of a missing note went ahead")
	}
	if reports.count() != 1 || reports.calls[0][0] == nil {
		t.Errorf("a failed rename reported %v, want its error", reports.calls)
	}
}
