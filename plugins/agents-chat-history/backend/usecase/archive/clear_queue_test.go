package archive

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

func createClearFixture(t *testing.T) (*Vaults, *publicationQueue, *Archive) {
	t.Helper()
	q, a := createPublicationQueue(t)
	vaults := NewVaults(nil, a.clock)
	a.isOpen = true
	vaults.stores[a.vaultID] = a
	vaults.queues[a.vaultID] = q
	a.records.StoreCleanup = guardedCleanup{StoreCleanup: a.records.StoreCleanup, queue: q}
	return vaults, q, a
}

func TestClearInvalidatesLiveTurnsAndWakesBothSubscribers(t *testing.T) {
	vaults, q, a := createClearFixture(t)
	for _, phase := range []struct {
		name    string
		prepare bool
		status  clearStatus
	}{
		{"prepare", true, clearInProgress},
		{"finish", false, clearNone},
	} {
		t.Run(phase.name, func(t *testing.T) {
			q.setGeneration(4)
			q.accepted[publicationChat] = publicationState{seenRevision: 2}
			archiveChanged, queueChanged := a.changed, q.changed
			if err := clearVault(t.Context(), vaults, a.vaultID, phase.prepare); err != nil {
				t.Fatal(err)
			}
			if len(a.active) != 0 || q.clearStatus != phase.status || q.generation != 0 || len(q.accepted) != 0 {
				t.Fatalf("live turns %d, status %d, generation %d, accepted %d", len(a.active), q.clearStatus, q.generation, len(q.accepted))
			}
			for _, changed := range []chan struct{}{archiveChanged, queueChanged} {
				select {
				case <-changed:
				default:
					t.Fatal("subscriber still waiting")
				}
			}
		})
	}
}

func TestFailedPreparationKeepsLiveTurnsAndPublication(t *testing.T) {
	vaults, q, a := createClearFixture(t)
	changed := a.changed
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := vaults.PrepareClear(ctx, a.vaultID); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled preparation: %v", err)
	}
	if len(a.active) != 1 || q.generation != 1 || q.clearStatus != clearNone || a.changed != changed {
		t.Fatal("failed preparation changed the archive or publication queue")
	}
}

type guardedCleanup struct {
	ports.StoreCleanup
	queue *publicationQueue
}

func (g guardedCleanup) PrepareClear(ctx context.Context) error {
	if g.queue.mu.TryLock() {
		g.queue.mu.Unlock()
		return errors.New("publication queue is unlocked")
	}
	return g.StoreCleanup.PrepareClear(ctx)
}
