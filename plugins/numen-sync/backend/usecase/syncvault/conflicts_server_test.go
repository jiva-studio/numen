package syncvault_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
)

const list = "Shopping list.md"

func getListCopy() string { return stacktest.GetConflictCopy("Shopping list", 1) }

func (p *pair) conflict(t *testing.T, path, first, second string) {
	t.Helper()
	p.a.WriteNote(source, path, "milk")
	sync(t, p.a, source)
	sync(t, p.b, target)
	p.a.WriteNote(source, path, first)
	p.b.WriteNote(target, path, second)
	sync(t, p.a, source)
}

func TestSyncVault_ANoteChangedOnTwoComputersKeepsTheHeadAndTheOtherTextInACopyOnBoth(t *testing.T) {
	p := newPair(t)
	p.conflict(t, list, "bread", "eggs")

	sync(t, p.b, target)
	sync(t, p.a, source)

	wantNote(t, p.b, target, list, "bread")
	wantNote(t, p.b, target, getListCopy(), "eggs")
	wantNote(t, p.a, source, list, "bread")
	wantNote(t, p.a, source, getListCopy(), "eggs")
}

func TestSyncVault_TheConflictCopyIsPushedOnceAndNothingElseIs(t *testing.T) {
	p := newPair(t)
	p.conflict(t, list, "bread", "eggs")

	sync(t, p.b, target)
	sync(t, p.b, target)
	sync(t, p.a, source)

	if got := len(p.heads(t)); got != 2 {
		t.Errorf("server holds %d files, want the note and its copy", got)
	}
}
