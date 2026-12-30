package indexing

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

func TestTheTextsOfAVaultWakeOnlyThePassOverIt(t *testing.T) {
	t.Parallel()
	worker := NewWorker(Config{})
	shown := worker.newPass(newVaultSession(worker, domain.Vault{ID: "shown"}), false)

	worker.WakeVaultSources("other")
	if shown.waits.hasWakes() {
		t.Error("the texts of another vault woke the pass")
	}
	worker.WakeVaultSources("shown")
	if len(shown.waits.getSourcesWake()) != 1 {
		t.Error("the texts of the shown vault left no pass waiting")
	}
}

func TestCommittedWritesWakeOnlyThePassOverTheirVault(t *testing.T) {
	t.Parallel()
	worker := NewWorker(Config{})
	writes := WriteWake(worker.WakeWrittenVault)
	first := domain.Vault{ID: "first"}
	second := domain.Vault{ID: "second"}
	session := newVaultSession(worker, first)
	writes.ReportWrites(first.ID, nil)
	prior := worker.newPass(session, false)
	current := worker.newPass(newVaultSession(worker, second), false)
	writes.ReportWrites(first.ID, nil)
	writes.ReportWrites(second.ID)
	writes.ReportWrites(second.ID, errors.New("stale baseline"))

	if !prior.waits.hasWakes() || current.waits.hasWakes() {
		t.Fatal("the new vault inherited a write from the previous vault or a rejected write")
	}
	writes.ReportWrites(second.ID, errors.New("refused"), fmt.Errorf("refresh: %w", edit.ErrIndexOutdated))
	if !current.waits.hasWakes() {
		t.Fatal("a partial batch with an outdated main index left no pending vector pass")
	}
}
