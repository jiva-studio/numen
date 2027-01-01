package archive

import (
	"context"
	"crypto/sha256"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

func requireReadFailure(t *testing.T, v *Vaults, locator ports.Locator, want error) {
	t.Helper()
	got, err := v.ReadSource(t.Context(), "writing", locator)
	if !errors.Is(err, want) || got != (ports.SourceText{}) {
		t.Fatalf("read %s = %+v, %v, want no content and %v", locator.SourceID, got, err, want)
	}
}

func TestReadSourceReturnsTheTitleAndChecksTheIdentityOfTheMessage(t *testing.T) {
	v, worker, index := createPolicyWorker(t)
	job := sendPublication(t, worker.queue)
	title := getPublicationLocator(job, job.Sources[0])
	got, err := v.ReadSource(t.Context(), job.VaultID, title)
	if err != nil || got.Title != "Wolves" || got.Ordinal != -1 || got.Text != "" || got.At.IsZero() {
		t.Fatalf("title = %+v, %v", got, err)
	}
	question := getPublicationLocator(job, job.Sources[1])
	for _, invalid := range []ports.Locator{
		{ChatID: "bad", SourceID: question.SourceID},
		{ChatID: job.ChatID, SourceID: "bad"},
		{ChatID: job.ChatID, SourceID: question.SourceID, Hash: title.Hash},
	} {
		requireReadFailure(t, v, invalid, conversation.ErrConflict)
	}
	missing := question
	missing.SourceID = publicationRun
	requireReadFailure(t, v, missing, conversation.ErrMissing)
	if index.opens != 0 {
		t.Fatalf("the reader opened the current index %d times", index.opens)
	}
}

func TestReadSourceDoesNotExposeAPendingOrEmptyAnswer(t *testing.T) {
	v, _, _ := createPolicyWorker(t)
	locator := ports.Locator{
		ChatID: publicationChat, SourceID: publicationAnswer, Generation: 1, Hash: sha256.Sum256(nil),
	}
	requireReadFailure(t, v, locator, conversation.ErrConflict)
	a := v.GetArchive(t.Context(), "writing")
	finishPublication(t.Context(), t, a, "", conversation.Interrupted, "")
	requireReadFailure(t, v, locator, conversation.ErrConflict)
}

func TestReadSourceDoesNotReturnTheQuestionAfterDeletion(t *testing.T) {
	v, worker, _ := createPolicyWorker(t)
	job := sendPublication(t, worker.queue)
	a := v.GetArchive(t.Context(), job.VaultID)
	if err := a.Delete(t.Context(), job.ChatID); err != nil {
		t.Fatal(err)
	}
	requireReadFailure(t, v, getPublicationLocator(job, job.Sources[1]), conversation.ErrConflict)
}

func TestReadSourceChecksSearchAndCancellationAfterReadingTheCatalog(t *testing.T) {
	for _, change := range []string{"disable search", "close vaults", "cancel read"} {
		t.Run(change, func(t *testing.T) {
			v, worker, _ := createPolicyWorker(t)
			job := sendPublication(t, worker.queue)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			want := conversation.ErrConflict
			read := worker.queue.source.readCatalog
			worker.queue.source.readCatalog = func(ctx context.Context) (conversation.Catalog, error) {
				catalog, err := read(ctx)
				switch change {
				case "disable search":
					v.Configure(map[string]string{"searchEnabled": "false"})
				case "close vaults":
					if err := v.Close(); err != nil {
						t.Fatal(err)
					}
				case "cancel read":
					cancel()
					want = context.Canceled
				}
				return catalog, err
			}
			got, err := v.ReadSource(ctx, job.VaultID, getPublicationLocator(job, job.Sources[0]))
			if !errors.Is(err, want) || got != (ports.SourceText{}) {
				t.Fatalf("read = %+v, %v, want no content and %v", got, err, want)
			}
		})
	}
}

func TestReadSourceRequiresAnOpenIndexAndAnEnabledQueue(t *testing.T) {
	v, worker, index := createPolicyWorker(t)
	job := sendPublication(t, worker.queue)
	question := getPublicationLocator(job, job.Sources[1])
	v.index = nil
	requireReadFailure(t, v, question, conversation.ErrConflict)
	v.index = index
	worker.queue.isEnabled = false
	requireReadFailure(t, v, question, conversation.ErrConflict)
	worker.queue.isEnabled = true
	worker.queue.clearStatus = clearPending
	requireReadFailure(t, v, question, conversation.ErrConflict)
}

type changingIndex struct {
	*testIndex
	onOpen func() error
}

func (i changingIndex) Open(context.Context, string) (uint64, error) {
	return i.generation, i.onOpen()
}

func TestReadSourceRejectsAnObsoleteIndexWhileOpeningIt(t *testing.T) {
	v, worker, index := createPolicyWorker(t)
	job := sendPublication(t, worker.queue)
	question := getPublicationLocator(job, job.Sources[1])
	worker.queue.setGeneration(0)
	failure := errors.New("index unavailable")
	worker.queue.index = changingIndex{testIndex: index, onOpen: func() error { return failure }}
	requireReadFailure(t, v, question, failure)
	worker.queue.index = changingIndex{testIndex: index, onOpen: func() error {
		worker.queue.setGeneration(2)
		return nil
	}}
	requireReadFailure(t, v, question, conversation.ErrConflict)
	if worker.queue.generation != 2 {
		t.Fatal("an old response changed the current generation")
	}
}
