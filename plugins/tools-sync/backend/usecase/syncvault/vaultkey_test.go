package syncvault_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/chaintest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
)

func publishEpoch(t *testing.T, c *synctest.Computer) {
	t.Helper()
	if _, err := chaintest.AdoptChain(t.Context(), c); err != nil {
		t.Fatal(err)
	}
	if err := c.Fake.AdvanceEpoch(); err != nil {
		t.Fatal(err)
	}
	if published, err := chaintest.PublishChain(t.Context(), c); err != nil || !published {
		t.Fatalf("published = %v, error = %v, want the chain of the epoch published", published, err)
	}
}

func countRevisionsOf(t *testing.T, c *synctest.Computer, text string) (all, newEpoch int) {
	t.Helper()
	keys := readKeys(t, c, c.Link(t, target))
	for _, stored := range c.ReadChanges(t, c.GetRemoteID(t, target)) {
		revision := stored.GetRevision()
		for _, key := range keys {
			if key.Epoch == revision.GetEpoch() && string(c.OpenBlob(t, [32]byte(key.Key), revision)) == text {
				all++
				if revision.GetEpoch() == 1 {
					newEpoch++
				}
			}
		}
	}
	return all, newEpoch
}

func TestSyncVault_ANoteWaitsForTheKeyOfTheEpochOfARevokeAndThenGoesUnderIt(t *testing.T) {
	p := newPair(t)
	sync(t, p.a, source)
	sync(t, p.b, target)
	publishEpoch(t, p.a)
	p.b.WriteNote(target, "Milk.md", "milk")

	sync(t, p.b, target)

	status, err := p.b.State.ReadStatus(t.Context(), target)
	if err != nil {
		t.Fatal(err)
	}
	if !status.IsKeyPending {
		t.Errorf("status = %+v, want the key pending while this computer holds no keys of the new epoch", status)
	}
	if all, _ := countRevisionsOf(t, p.b, "milk"); all != 0 {
		t.Fatalf("revisions of the note = %d, want none sent under the old key", all)
	}

	if _, err := chaintest.AdoptChain(t.Context(), p.b); err != nil {
		t.Fatal(err)
	}
	sync(t, p.b, target)

	if status, err = p.b.State.ReadStatus(t.Context(), target); err != nil || status.IsKeyPending {
		t.Errorf("status = %+v, error = %v, want the key current", status, err)
	}
	if all, newEpoch := countRevisionsOf(t, p.b, "milk"); all != 1 || newEpoch != 1 {
		t.Errorf("revisions of the note = %d, under epoch 1 = %d, want one under the key of the new epoch", all, newEpoch)
	}
}
