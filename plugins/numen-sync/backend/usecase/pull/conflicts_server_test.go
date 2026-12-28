package pull_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
)

const list = "Shopping list.md"

func getListCopy() string { return stacktest.GetConflictCopy("Shopping list", 1) }

func (p *pair) conflictOn(t *testing.T, path, there, here string) {
	t.Helper()
	first := p.push(t, path, "milk", nil)
	p.pull(t, trustAll)
	p.b.WriteNote(target, path, here)
	p.push(t, path, there, &first)
}

func TestPullChanges_MovesTheRecordOfASettledNoteToTheHeadAndDoesNotHoldThePosition(t *testing.T) {
	p := newPair(t)
	p.conflictOn(t, list, "bread", "eggs")

	p.pull(t, trustAll)

	row, ok := p.b.GetFileRow(t, target, list)
	if !ok || row.BaseHash != note.Hash([]byte("bread")) || len(row.HeadRev) == 0 {
		t.Errorf("row = %+v (there: %v), want the hash of bread as base and the head recorded", row, ok)
	}
	changes := p.b.ReadChanges(t, p.b.GetRemoteID(t, target))
	if got, want := p.b.Link(t, target).ServerSeq, changes[len(changes)-1].GetSeq(); got != want {
		t.Errorf("position = %d, want %d: the settled note does not hold it", got, want)
	}
}

func TestPullChanges_KeepsNoRecordOfTheCopySoThePassSendsItAsANewFile(t *testing.T) {
	p := newPair(t)
	p.conflictOn(t, list, "bread", "eggs")

	p.pull(t, trustAll)

	if _, ok := p.b.GetFileRow(t, target, getListCopy()); ok {
		t.Error("the copy has a record, want a new local file with none")
	}
}

func TestPullChanges_SettlesANoteOnceAndMakesNoSecondCopyOnTheNextPull(t *testing.T) {
	p := newPair(t)
	p.conflictOn(t, list, "bread", "eggs")
	p.pull(t, trustAll)

	again := p.pull(t, trustAll)

	if len(again.Resolved) != 0 || len(again.Conflicts) != 0 {
		t.Errorf("second pull = %+v, want nothing to settle", again)
	}
	if _, ok := p.b.ReadNote(target, stacktest.GetConflictCopy("Shopping list", 2)); ok {
		t.Error("a second copy of the same text was made")
	}
}

func TestPullChanges_MovesANoteChangedHereToTheNewPathWithItsChangeAndMakesNoCopy(t *testing.T) {
	p := newPair(t)
	first := p.push(t, list, "milk", nil)
	p.pull(t, trustAll)
	p.b.WriteNote(target, list, "eggs")
	p.move(t, transfer.Move{Record: first.Record, To: "Groceries.md"})

	result := p.pull(t, trustAll)

	if text, ok := p.b.ReadNote(target, "Groceries.md"); !ok || text != "eggs" {
		t.Errorf("note at the new path = %q (there: %v), want the local change eggs", text, ok)
	}
	if _, ok := p.b.ReadNote(target, list); ok {
		t.Error("the note is still at its old path")
	}
	if len(result.Resolved) != 0 || len(result.Conflicts) != 0 {
		t.Errorf("result = %+v, want no copy and no hold", result)
	}
	if _, ok := p.b.ReadNote(target, stacktest.GetConflictCopy("Groceries", 1)); ok {
		t.Error("a conflict copy of a note renamed on one computer was made")
	}
}
