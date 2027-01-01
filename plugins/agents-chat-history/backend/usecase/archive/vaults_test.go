package archive

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

func TestSetIndexRejectsInvalidAttachmentsAndKeepsTheFirstIndex(t *testing.T) {
	_, a := createPublicationQueue(t)
	v := NewVaults(func(string) ports.Records { return a.records }, a.clock)
	t.Cleanup(func() {
		if err := v.Close(); err != nil {
			t.Error(err)
		}
	})
	if got := v.GetSearchPreference(); got != (SearchPreference{IsEnabled: true}) {
		t.Fatalf("initial search preference: %+v", got)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	index := &testIndex{generation: 1}
	v.SetIndex(t.Context(), nil)
	v.SetIndex(ctx, index)
	if v.index != nil || v.stop != nil || len(v.queues) != 0 {
		t.Fatal("an invalid attachment started publication")
	}
	v.SetIndex(t.Context(), index)
	v.SetIndex(t.Context(), &testIndex{generation: 2})
	if v.index != index || v.stop == nil || len(v.queues) != 0 {
		t.Fatal("the first index was replaced or an unopened vault started publication")
	}
	closed := NewVaults(func(string) ports.Records { return a.records }, a.clock)
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	closed.SetIndex(t.Context(), index)
	if closed.index != nil || closed.stop != nil {
		t.Fatal("a closed registry accepted an index")
	}
}

func TestCloseCancelsEveryVaultPublicationOnce(t *testing.T) {
	v, worker, _ := createPolicyWorker(t)
	a := v.GetArchive(t.Context(), "writing")
	other := newPublicationQueue(New("other", a.records, a.clock))
	other.setGeneration(2)
	v.queues["other"] = other
	for _, queue := range []*publicationQueue{worker.queue, other} {
		queue.isEnabled = true
		queue.clearStatus = clearPending
	}
	calls := 0
	v.stop = func() bool {
		calls++
		return true
	}
	first, cancelFirst := worker.queue.start(t.Context())
	defer cancelFirst()
	second, cancelSecond := other.start(t.Context())
	defer cancelSecond()
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || !v.isClosed() || first.Err() != context.Canceled || second.Err() != context.Canceled {
		t.Fatalf("close: calls=%d, closed=%t, first=%v, second=%v", calls, v.isClosed(), first.Err(), second.Err())
	}
	for id, q := range v.queues {
		if q.isEnabled || q.clearStatus != clearNone || q.generation != 0 {
			t.Fatalf("publication still active for %s", id)
		}
	}
}

func TestDisabledSearchStartsWithAnIndexClearOnlyForOpenVaults(t *testing.T) {
	_, a := createPublicationQueue(t)
	v := NewVaults(func(string) ports.Records { return a.records }, a.clock)
	t.Cleanup(func() {
		if err := v.Close(); err != nil {
			t.Error(err)
		}
	})
	v.Configure(map[string]string{"searchEnabled": "false"})
	// The worker exits before opening the index.
	a.done = make(chan struct{})
	close(a.done)
	a.isOpen = true
	v.stores[a.vaultID] = a
	v.stores["other"] = New("other", a.records, a.clock)
	index := &testIndex{generation: 1}
	v.SetIndex(t.Context(), index)
	q := v.queues[a.vaultID]
	if len(v.queues) != 1 || q == nil || q.index != index || q.isEnabled || q.clearStatus != clearPending {
		t.Fatal("the open vault did not queue its index clear")
	}
}

func TestCheckFilesWakesReadersOfTheExistingArchive(t *testing.T) {
	v, worker, _ := createPolicyWorker(t)
	a := v.GetArchive(t.Context(), "writing")
	before := a.changed
	CheckFiles(t.Context(), v, a.vaultID)
	select {
	case <-before:
	default:
		t.Fatal("file updates left the archive readers waiting")
	}
	if v.GetArchive(t.Context(), a.vaultID) != a || v.queues[a.vaultID] != worker.queue {
		t.Fatal("file updates detached the existing archive or publication queue")
	}
}
