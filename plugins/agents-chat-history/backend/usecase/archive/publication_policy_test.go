package archive

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

type testIndex struct {
	generation uint64
	opens      int
	clears     int
	clearErr   error
	publish    func(context.Context, ports.Publication) error
}

func (i *testIndex) Open(context.Context, string) (uint64, error) {
	i.opens++
	return i.generation, nil
}

func (i *testIndex) Clear(context.Context, string) error {
	i.clears++
	if i.clearErr != nil {
		return i.clearErr
	}
	i.generation++
	return nil
}

func (i *testIndex) Publish(ctx context.Context, update ports.Publication) error {
	return i.publish(ctx, update)
}

func createPolicyWorker(t *testing.T) (*Vaults, publicationWorker, *testIndex) {
	t.Helper()
	q, a := createPublicationQueue(t)
	v := NewVaults(func(string) ports.Records { return a.records }, a.clock)
	t.Cleanup(func() {
		if err := v.Close(); err != nil {
			t.Error(err)
		}
	})
	a.isOpen = true
	v.stores[a.vaultID] = a
	v.queues[a.vaultID] = q
	q.isEnabled = v.search.IsEnabled
	index := &testIndex{generation: 1}
	q.index = index
	v.index = index
	return v, publicationWorker{queue: q}, index
}

func reconcileOnce(t *testing.T, worker publicationWorker) {
	t.Helper()
	if worked, err := worker.reconcile(t.Context()); !worked || err != nil {
		t.Fatalf("reconcile: worked=%v err=%v", worked, err)
	}
}

func TestAVaultIsPublishedOnlyOnceTheIndexIsSet(t *testing.T) {
	_, a := createPublicationQueue(t)
	// A worker of a closed archive returns before it uses the index.
	a.done = make(chan struct{})
	close(a.done)
	v := NewVaults(func(string) ports.Records { return a.records }, a.clock)
	t.Cleanup(func() {
		if err := v.Close(); err != nil {
			t.Error(err)
		}
	})
	v.stores[a.vaultID] = a
	v.GetArchive(t.Context(), a.vaultID)
	if len(v.queues) != 0 {
		t.Fatal("publication started without an index")
	}
	v.SetIndex(t.Context(), &testIndex{generation: 1})
	if len(v.queues) != 1 {
		t.Fatal("publication did not start with the index")
	}
}

func TestPublicationClearPrecedesRebuildEvenAfterRapidReenable(t *testing.T) {
	v, worker, index := createPolicyWorker(t)
	var updates []ports.Publication
	index.publish = func(_ context.Context, update ports.Publication) error {
		updates = append(updates, update)
		return nil
	}
	reconcileOnce(t, worker)
	v.Configure(map[string]string{"searchEnabled": "false"})
	a := v.GetArchive(t.Context(), "writing")
	if err := a.Rename(t.Context(), publicationChat, "Atlas"); err != nil {
		t.Fatal(err)
	}
	list, err := a.ListChats(t.Context(), Query{})
	if err != nil || len(list.Chats) != 1 || list.Chats[0].Title != "Atlas" {
		t.Fatalf("archive: %+v, %v", list, err)
	}
	v.Configure(map[string]string{"searchEnabled": "true"})
	index.clearErr = errors.New("index unavailable")
	if _, err := worker.reconcile(t.Context()); !errors.Is(err, index.clearErr) || index.opens != 1 {
		t.Fatalf("publish before clear: %v", err)
	}
	index.clearErr = nil
	reconcileOnce(t, worker)
	reconcileOnce(t, worker)
	if len(updates) != 2 || updates[1].Generation != 2 ||
		len(updates[1].Sources) != 2 || updates[1].Sources[0].Name != "Atlas" {
		t.Fatalf("rebuild: %+v", updates)
	}
}

func TestPublicationDisabledDuringSendRevokesReadsAndStopsIndexing(t *testing.T) {
	v, worker, index := createPolicyWorker(t)
	var locator ports.Locator
	index.publish = func(ctx context.Context, update ports.Publication) error {
		source := update.Sources[1]
		locator = getPublicationLocator(publication(update), source)
		if got, err := v.ReadSource(ctx, update.VaultID, locator); err != nil || got.Text != "Wolves\nDraft outline" {
			t.Fatalf("active locator: %+v, %v", got, err)
		}
		v.Configure(map[string]string{"searchEnabled": "false"})
		return nil
	}
	if _, err := worker.reconcile(t.Context()); !errors.Is(err, context.Canceled) {
		t.Fatalf("delayed acknowledgment: %v", err)
	}
	if _, err := v.ReadSource(t.Context(), "writing", locator); !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("disabled read: %v", err)
	}
	reconcileOnce(t, worker)
	if worked, err := worker.reconcile(t.Context()); worked || err != nil || index.opens != 1 || index.clears != 1 {
		t.Fatalf("disabled worker: %v, %v", worked, err)
	}
	v.Configure(map[string]string{"searchEnabled": "true"})
	if _, err := v.ReadSource(t.Context(), "writing", locator); !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("old locator after re-enabling search: %v", err)
	}
	if index.opens != 2 || index.clears != 1 {
		t.Fatalf("index after re-enabling search: opens=%d clears=%d", index.opens, index.clears)
	}
	locator.Generation = index.generation
	if got, err := v.ReadSource(t.Context(), "writing", locator); err != nil || got.Text != "Wolves\nDraft outline" {
		t.Fatalf("new locator after re-enabling search: %+v, %v", got, err)
	}
}

func TestSearchChangesDuringDeletionKeepPublicationBlocked(t *testing.T) {
	v, worker, index := createPolicyWorker(t)
	if err := v.PrepareClear(t.Context(), "writing"); err != nil {
		t.Fatal(err)
	}
	v.Configure(map[string]string{"searchEnabled": "false"})
	v.Configure(map[string]string{"searchEnabled": "true"})
	if _, err := worker.reconcile(t.Context()); !errors.Is(err, context.Canceled) || index.opens != 0 || index.clears != 0 {
		t.Fatalf("publication during deletion: %v", err)
	}
	if err := v.FinishClear(t.Context(), "writing"); err != nil {
		t.Fatal(err)
	}
	index.publish = func(_ context.Context, update ports.Publication) error {
		if !update.IsDeleted || update.ChatID != publicationChat || len(update.Sources) != 0 {
			t.Fatalf("published content after deletion: %+v", update)
		}
		return nil
	}
	reconcileOnce(t, worker)
	if index.opens != 1 || index.clears != 0 {
		t.Fatalf("index after deletion: opens=%d clears=%d", index.opens, index.clears)
	}
}

func TestPublicationRebuildsWhenIndexGenerationChanges(t *testing.T) {
	_, worker, index := createPolicyWorker(t)
	var updates []ports.Publication
	index.publish = func(_ context.Context, update ports.Publication) error {
		updates = append(updates, update)
		return nil
	}
	reconcileOnce(t, worker)
	index.generation++
	reconcileOnce(t, worker)
	if len(updates) != 2 || updates[1].Generation != 2 ||
		len(updates[1].Sources) != 2 {
		t.Fatalf("generation change: %+v", updates)
	}
}

func TestPublicationReadBeforeTheFirstWorkerPass(t *testing.T) {
	v, worker, index := createPolicyWorker(t)
	job := sendPublication(t, worker.queue)
	locator := getPublicationLocator(job, job.Sources[1])
	locator.Generation = 0
	worker.queue.setGeneration(0)
	got, err := v.ReadSource(t.Context(), "writing", locator)
	if err != nil || got.Text != "Wolves\nDraft outline" || index.opens != 1 {
		t.Fatalf("initial read: %+v, %v, opens=%d", got, err, index.opens)
	}
	v.Configure(map[string]string{"searchEnabled": "false"})
	if _, err := v.ReadSource(t.Context(), "writing", locator); !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("disabled read: %v", err)
	}
}
