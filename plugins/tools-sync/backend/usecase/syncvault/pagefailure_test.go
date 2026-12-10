package syncvault_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/healthkey"
)

var errDiskFull = errors.New("no space left on device")

func TestSyncVault_AnEditOfANotePulledBeforeAFailedWriteIsNotAConflict(t *testing.T) {
	p := newPair(t)
	p.a.WriteNote(source, "Shopping list.md", "milk")
	sync(t, p.a, source)
	p.a.WriteNote(source, "Plan.md", "tea")
	sync(t, p.a, source)
	p.b.Vaults.With(target).Refuse("Plan.md", errDiskFull)
	if err := p.b.Sync(t.Context(), target); err == nil {
		t.Fatal("a pass that could not write Plan.md succeeded")
	}
	p.b.Vaults.With(target).Refuse("Plan.md", nil)
	p.b.WriteNote(target, "Shopping list.md", "milk and eggs")

	sync(t, p.b, target)
	sync(t, p.a, source)

	wantNote(t, p.a, source, "Shopping list.md", "milk and eggs")
	wantNote(t, p.b, target, "Plan.md", "tea")
	if p.b.HasItemKey(healthkey.Create("conflicts", string(target))) {
		t.Errorf("health = %+v, want no conflict: the second computer had the note before the edit", p.b.Health.List())
	}
}
