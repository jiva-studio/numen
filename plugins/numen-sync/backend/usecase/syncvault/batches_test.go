package syncvault_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
)

func TestSyncVault_AnEditAfterALostAnswerToTheSecondBatchIsNotAConflict(t *testing.T) {
	p := newPair(t)
	p.a.WriteNote(source, "Plan.md", "tea")
	sync(t, p.a, source)
	sync(t, p.b, target)
	for i := range 150 {
		p.a.WriteNote(source, fmt.Sprintf("Recipes/Recipe %03d.md", i), fmt.Sprintf("recipe %d", i))
	}
	p.server.RunAfterNext("/CommitRevisions", func() { p.server.LoseNextResponse("/CommitRevisions") })
	if err := p.a.Sync(t.Context(), source); !errors.Is(err, accountprotocol.ErrUnreachable) {
		t.Fatalf("pass with the second answer lost = %v, want ErrUnreachable", err)
	}
	p.a.WriteNote(source, "Recipes/Recipe 000.md", "recipe 0 with salt")

	sync(t, p.a, source)
	sync(t, p.b, target)

	wantNote(t, p.a, source, "Recipes/Recipe 000.md", "recipe 0 with salt")
	wantNote(t, p.b, target, "Recipes/Recipe 000.md", "recipe 0 with salt")
	wantNote(t, p.b, target, "Recipes/Recipe 149.md", "recipe 149")
	if p.a.HasItemKey(healthkey.Create("conflicts", string(source))) {
		t.Errorf("health = %+v, want no conflict: the server took the first batch before", p.a.Health.List())
	}
	if heads := p.heads(t); len(heads) != 151 {
		t.Errorf("server holds %d files, want 151", len(heads))
	}
}
