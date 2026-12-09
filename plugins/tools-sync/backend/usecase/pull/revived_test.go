package pull_test

import (
	"encoding/json"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/commit"
)

func (p *pair) removeThenRestoreDuringPull(t *testing.T, first ports.CommitOutcome, text string) <-chan ports.CommitOutcome {
	t.Helper()
	removed := p.remove(t, first.Record)
	p.commitMany(t, 250)
	restored := make(chan ports.CommitOutcome, 1)
	file := transfer.File{Path: first.Path, Content: []byte(text), FileID: first.FileID, ParentRev: removed[0].RevID, ParentVersion: first.Record.Version + 1}
	p.server.RunAfterNext("/GetChanges", func() {
		outcomes, err := commit.NewCommitRevisions(p.a.CommitDeps()).Execute(t.Context(), ports.CommitInput{Vault: p.vault, Files: []transfer.File{file}})
		if err != nil || len(outcomes) != 1 || outcomes[0].Status != transfer.Committed {
			t.Errorf("restore = %+v, %v, want committed", outcomes, err)
			restored <- ports.CommitOutcome{}
			return
		}
		restored <- outcomes[0]
	})
	return restored
}

func TestPullChanges_KeepsANoteRemovedAndRestoredWithTheSameTextWithinOnePull(t *testing.T) {
	p := newPair(t)
	first := p.push(t, "Shopping list.md", "milk", nil)
	p.pull(t, trustAll)
	restored := p.removeThenRestoreDuringPull(t, first, "milk")

	p.pull(t, trustAll)
	head := <-restored
	p.pull(t, trustAll)

	if text, ok := p.b.ReadNote(target, "Shopping list.md"); !ok || text != "milk" {
		t.Errorf("note = %q (there: %v), want the restored note kept", text, ok)
	}
	row, ok := p.b.GetFileRow(t, target, "Shopping list.md")
	if !ok || row.BaseHash != note.Hash([]byte("milk")) || string(row.HeadRev) != string(mustJSON(t, head.RevID)) {
		t.Errorf("row = %+v (there: %v), want the record of the restored note at its head", row, ok)
	}
}

func TestPullChanges_KeepsANoteRemovedAndRestoredWithOtherTextWithinOnePull(t *testing.T) {
	p := newPair(t)
	first := p.push(t, "Shopping list.md", "milk", nil)
	p.pull(t, trustAll)
	restored := p.removeThenRestoreDuringPull(t, first, "bread")

	p.pull(t, trustAll)
	head := <-restored
	p.pull(t, trustAll)

	if text, ok := p.b.ReadNote(target, "Shopping list.md"); !ok || text != "bread" {
		t.Errorf("note = %q (there: %v), want the restored note", text, ok)
	}
	row, ok := p.b.GetFileRow(t, target, "Shopping list.md")
	if !ok || row.BaseHash != note.Hash([]byte("bread")) || string(row.HeadRev) != string(mustJSON(t, head.RevID)) {
		t.Errorf("row = %+v (there: %v), want the record of the restored note at its head", row, ok)
	}
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
