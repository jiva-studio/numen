package syncvault_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/healthkey"
)

func TestSyncVault_AnEditAfterALostCommitResponseIsNotAConflict(t *testing.T) {
	p := newPair(t)
	p.a.WriteNote(source, list, "milk")
	sync(t, p.a, source)
	sync(t, p.b, target)
	p.a.WriteNote(source, list, "bread")
	p.server.LoseNextResponse("/CommitRevisions")
	if err := p.a.Sync(t.Context(), source); !errors.Is(err, accountprotocol.ErrUnreachable) {
		t.Fatalf("pass with the response lost = %v, want ErrUnreachable", err)
	}
	p.a.WriteNote(source, list, "bread and eggs")

	sync(t, p.a, source)
	sync(t, p.b, target)

	wantNote(t, p.a, source, list, "bread and eggs")
	wantNote(t, p.b, target, list, "bread and eggs")
	if _, ok := p.a.ReadNote(source, getListCopy()); ok || p.a.HasItemKey(healthkey.Create("conflicts", string(source))) {
		t.Errorf("health = %+v, a conflict copy made: %v; want none, the server took the edit before", p.a.Health.List(), ok)
	}
	if heads := p.heads(t); len(heads) != 1 {
		t.Errorf("server holds %d files, want the one note", len(heads))
	}
}
