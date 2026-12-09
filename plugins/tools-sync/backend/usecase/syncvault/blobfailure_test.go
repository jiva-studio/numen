package syncvault_test

import (
	"testing"
)

func TestSyncVault_SendsTheEditsOfThisComputerWhileOneFileCannotBeDownloaded(t *testing.T) {
	p := newPair(t)
	p.a.WriteNote(source, "Shopping list.md", "milk")
	p.a.WriteNote(source, "Plan.md", "tea")
	sync(t, p.a, source)
	sync(t, p.b, target)
	p.a.WriteNote(source, "Shopping list.md", "bread")
	sync(t, p.a, source)
	p.b.WriteNote(target, "Plan.md", "coffee")
	p.server.SetBlobCorruption(true)

	err := p.b.Sync(t.Context(), target)
	p.server.SetBlobCorruption(false)

	if err != nil {
		t.Errorf("pass with one file that cannot be downloaded = %v, want the pass to go on", err)
	}
	sync(t, p.a, source)
	wantNote(t, p.a, source, "Plan.md", "coffee")
	sync(t, p.b, target)
	wantNote(t, p.b, target, "Shopping list.md", "bread")
}
