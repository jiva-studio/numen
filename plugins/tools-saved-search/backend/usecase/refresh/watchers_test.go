package refresh

import (
	"slices"
	"testing"
	"time"
)

func readWatchChange(t *testing.T, changes <-chan Change) Change {
	t.Helper()
	select {
	case change, ok := <-changes:
		if !ok {
			t.Fatal("watch closed before the expected change")
		}
		return change
	default:
		t.Fatal("watch did not report the change")
		return Change{}
	}
}

func checkWatchClosed(t *testing.T, changes <-chan Change) {
	t.Helper()
	select {
	case change, ok := <-changes:
		if ok {
			t.Fatalf("unexpected change after stop: %+v", change)
		}
	default:
		t.Fatal("stop returned with the watch still open")
	}
}

func TestWatchersAddStopBufferAndCleanup(t *testing.T) {
	w := newWatchers()
	if w.next != 0 {
		t.Fatalf("w.next = %d, want 0", w.next)
	}
	key := watchKey{vault: "v1", path: "Searches/Storms.md"}
	lastCalls := 0
	ch1, stop1 := w.add(key, func() { lastCalls++ })
	ch2, stop2 := w.add(key, func() { lastCalls++ })

	if cap(ch1) != 16 {
		t.Errorf("cap(ch1) = %d, want 16", cap(ch1))
	}
	if w.next != 2 {
		t.Errorf("w.next = %d, want 2", w.next)
	}

	stop1()
	if lastCalls != 0 {
		t.Errorf("lastCalls = %d after stopping first of two, want 0", lastCalls)
	}
	if !w.isWatched(key) {
		t.Error("isWatched = false while second watcher remains")
	}
	checkWatchClosed(t, ch1)

	w.begin(key)
	select {
	case got := <-ch2:
		if !got.IsRunning {
			t.Errorf("ch2 got %+v, want IsRunning true", got)
		}
	default:
		t.Fatal("ch2 received no change after stop1")
	}

	stop2()
	if lastCalls != 1 {
		t.Errorf("lastCalls = %d after stopping last watcher, want 1", lastCalls)
	}
	if _, exists := w.listeners[key]; exists {
		t.Error("listeners still contains key after last watcher stopped")
	}
	checkWatchClosed(t, ch2)
}

func TestWatchersEndUpdatesRunningQueuedAndNotifications(t *testing.T) {
	w := newWatchers()
	key := watchKey{vault: "v1", path: "Searches/Storms.md"}
	ch, stop := w.add(key, func() {})
	defer stop()
	ranAt := time.Date(2026, 11, 14, 10, 0, 0, 0, time.UTC)

	w.begin(key)
	w.begin(key)
	if !readWatchChange(t, ch).IsRunning {
		t.Fatal("initial change should report a running search")
	}

	// One of two ends with zero computedAt: still running, no notification, map entry kept.
	w.end(key, time.Time{})
	if count, exists := w.running[key]; !exists || count != 1 {
		t.Errorf("running[key] = (%d, %v), want (1, true)", count, exists)
	}
	select {
	case got := <-ch:
		t.Errorf("unexpected change %+v while still running with zero computedAt", got)
	default:
	}

	// Second begins again, then ends with non-zero computedAt while still running: sends change.
	w.begin(key)
	w.end(key, ranAt)
	select {
	case got := <-ch:
		if !got.IsRunning || !got.ComputedAt.Equal(ranAt) {
			t.Errorf("change = %+v, want IsRunning true and ComputedAt %v", got, ranAt)
		}
	default:
		t.Fatal("expected change when ending with non-zero computedAt while still running")
	}

	// Final end with zero computedAt: running deleted, sends IsRunning false.
	w.end(key, time.Time{})
	if _, exists := w.running[key]; exists {
		t.Error("running still contains key after count reached 0")
	}
	select {
	case got := <-ch:
		if got.IsRunning || !got.ComputedAt.IsZero() {
			t.Errorf("change = %+v, want IsRunning false and zero ComputedAt", got)
		}
	default:
		t.Fatal("expected IsRunning false change when last run ended")
	}

	// Queued key stays queued when end receives zero computedAt, cleared on non-zero computedAt.
	w.queue(key)
	if !readWatchChange(t, ch).IsRunning {
		t.Fatal("queue should report a running search")
	}
	w.begin(key)
	w.end(key, time.Time{})
	if !w.queued[key] || !w.isRunning(key) {
		t.Error("queued key was cleared by end with zero computedAt")
	}
	w.begin(key)
	w.end(key, ranAt)
	if w.queued[key] || w.isRunning(key) {
		t.Error("queued key was not cleared by end with non-zero computedAt")
	}
}

func TestWatchersQueueAndDequeueNotifications(t *testing.T) {
	w := newWatchers()
	key := watchKey{vault: "v1", path: "Searches/Storms.md"}
	ch, stop := w.add(key, func() {})
	defer stop()

	// Dequeue when not queued sends nothing.
	w.dequeue(key)
	select {
	case got := <-ch:
		t.Errorf("unexpected change %+v on dequeue of non-queued key", got)
	default:
	}

	// Queue when idle sends IsRunning: true.
	w.queue(key)
	select {
	case got := <-ch:
		if !got.IsRunning || !got.ComputedAt.IsZero() {
			t.Errorf("queue change = %+v, want IsRunning true", got)
		}
	default:
		t.Fatal("expected IsRunning true change on queue")
	}

	// Queue again while already queued sends nothing.
	w.queue(key)
	select {
	case got := <-ch:
		t.Errorf("unexpected second change %+v on repeated queue", got)
	default:
	}

	// Dequeue while also running sends nothing.
	w.begin(key)
	w.dequeue(key)
	select {
	case got := <-ch:
		t.Errorf("unexpected change %+v on dequeue while running", got)
	default:
	}
	w.end(key, time.Time{})
	if readWatchChange(t, ch).IsRunning {
		t.Fatal("end should report an idle search")
	}

	// Queue then dequeue while not running sends IsRunning: false.
	w.queue(key)
	if !readWatchChange(t, ch).IsRunning {
		t.Fatal("queue should report a running search")
	}
	w.dequeue(key)
	select {
	case got := <-ch:
		if got.IsRunning || !got.ComputedAt.IsZero() {
			t.Errorf("dequeue change = %+v, want IsRunning false", got)
		}
	default:
		t.Fatal("expected IsRunning false change on dequeue")
	}
}

func TestARunBeforeTheTurnOfAListedSearchIsTheOnlyOneTheWatchReceives(t *testing.T) {
	rig := newFakeRig(t, 0)
	rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
	changes, stop := rig.view.Watch(unitVault, unitPathA)
	vault := rig.batch.open(unitVault)

	due, err := rig.batch.listDueSearches(t.Context(), unitVault, vault)
	if err != nil || len(due) != 1 {
		t.Fatalf("listDueSearches = %+v, %v, want the search without a cache", due, err)
	}
	if _, err := rig.interactive.RunNow(t.Context(), unitVault, unitPathA); err != nil {
		t.Fatal(err)
	}
	if err := rig.batch.runBatch(t.Context(), unitVault, vault, due); err != nil {
		t.Fatal(err)
	}
	stop()

	received := []Change{readWatchChange(t, changes), readWatchChange(t, changes)}
	checkWatchClosed(t, changes)
	if want := []Change{{IsRunning: true}, {ComputedAt: getUnitTime()}}; !slices.Equal(received, want) {
		t.Errorf("changes = %+v, want %+v", received, want)
	}
}
