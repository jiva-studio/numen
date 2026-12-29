package archive

import (
	"context"
	"crypto/sha256"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/retention"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/adapter/records"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

const (
	publicationChat     = "00000000-0000-4000-8000-000000000001"
	publicationQuestion = "00000000-0000-4000-8000-000000000002"
	publicationAnswer   = "00000000-0000-4000-8000-000000000003"
	publicationRun      = "00000000-0000-4000-8000-000000000004"
)

func createPublicationQueue(t *testing.T) (*publicationQueue, *Archive) {
	t.Helper()
	return createPublicationQueueIn(t, testsupport.NewFolder())
}

func createPublicationQueueIn(t *testing.T, folder *testsupport.Folder) (*publicationQueue, *Archive) {
	t.Helper()
	clock := &clocktest.Fake{}
	clock.Set(time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC))
	a := New("writing", records.New(folder), clock)
	start := Start{ChatID: publicationChat, ParentID: "", Text: "Wolves\nDraft outline", Agent: "agent", Model: "",
		Reference: conversation.Reference{QuestionID: publicationQuestion, AnswerID: publicationAnswer, RunID: publicationRun}}
	if _, err := a.BeginTurn(t.Context(), start); err != nil {
		t.Fatal(err)
	}
	q := newPublicationQueue(a)
	q.setGeneration(1)
	return q, a
}

func TestExpiredSourceIsWithdrawnBeforeReading(t *testing.T) {
	q, a := createPublicationQueue(t)
	if err := a.FinishTurn(t.Context(), Output{ChatID: publicationChat, RunID: publicationRun, Sequence: 1, Status: conversation.Completed, Text: "answer"}); err != nil {
		t.Fatal(err)
	}
	policy, err := retention.ReadPolicy("days", 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.records.SavePolicy(t.Context(), policy); err != nil {
		t.Fatal(err)
	}
	clock := &clocktest.Fake{}
	clock.Set(a.clock.Now().Add(24 * time.Hour))
	a.clock = clock
	for _, pause := range []time.Duration{0, 24 * time.Hour, time.Minute, time.Minute} {
		clock.Advance(pause)
		if err := CheckExpiry(t.Context(), a); err != nil {
			t.Fatal(err)
		}
	}
	locator := ports.Locator{ChatID: publicationChat, SourceID: publicationAnswer, Generation: 1, Hash: sha256.Sum256([]byte("answer"))}
	if _, err := q.readSource(t.Context(), locator); !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("expired source: %v", err)
	}
	if job := sendPublication(t, q); !job.IsDeleted || job.ChatID != publicationChat {
		t.Fatalf("missing deletion: %+v", job)
	}
}

func sendPublication(t *testing.T, q *publicationQueue) publication {
	t.Helper()
	var sent publication
	ok, err := q.publishNext(t.Context(), func(_ context.Context, job publication) error {
		sent = job
		return nil
	})
	if !ok || err != nil {
		t.Fatalf("queue: %v, %v", ok, err)
	}
	return sent
}

func finishPublication(ctx context.Context, t *testing.T, a *Archive, text, status, failure string) {
	t.Helper()
	out := Output{ChatID: publicationChat, RunID: publicationRun, Sequence: 1, Text: text, Status: status, Failure: failure, Agent: "", Model: ""}
	if err := a.FinishTurn(ctx, out); err != nil {
		t.Fatal(err)
	}
}

func getPublicationLocator(job publication, source ports.Source) ports.Locator {
	return ports.Locator{ChatID: job.ChatID, Generation: job.Generation, SourceID: source.ID, Hash: source.Hash}
}

func TestPublicationOnlySendsChangedVisibleText(t *testing.T) {
	q, a := createPublicationQueue(t)
	start := sendPublication(t, q)
	if len(start.Sources) != 2 || start.Sources[0].ID != publicationChat || start.Sources[1].ID != publicationQuestion {
		t.Fatalf("initial publication: %+v", start)
	}
	name, question := start.Sources[0], start.Sources[1]
	if name.Ordinal != -1 || name.RunID != "" || name.Name != "Wolves" || name.Hash != sha256.Sum256([]byte("Wolves")) {
		t.Fatalf("title: %+v", name)
	}
	if question.Ordinal != 0 || question.RunID != publicationRun || question.Name != "" ||
		question.Hash != sha256.Sum256([]byte("Wolves\nDraft outline")) {
		t.Fatalf("question: %+v", question)
	}
	finishPublication(t.Context(), t, a, "Visible reply", conversation.Completed, "")
	answer := sendPublication(t, q)
	if len(answer.Sources) != 1 || answer.Sources[0].ID != publicationAnswer || answer.Sources[0].Name != "" {
		t.Fatalf("completed answer: %+v", answer)
	}
	if answer.Sources[0].RunID != publicationRun || answer.Sources[0].Ordinal != 1 {
		t.Fatal("missing answer identity")
	}
	if err := a.Rename(t.Context(), publicationChat, "Atlas"); err != nil {
		t.Fatal(err)
	}
	renamed := sendPublication(t, q)
	if len(renamed.Sources) != 1 || renamed.Sources[0].ID != publicationChat || renamed.Sources[0].Name != "Atlas" {
		t.Fatalf("rename: %+v", renamed)
	}
	got, err := q.readSource(t.Context(), getPublicationLocator(start, question))
	if err != nil || got.Text != "Wolves\nDraft outline" || got.Title != "Atlas" || got.Author != "user" {
		t.Fatalf("unchanged question after answer and rename: %+v, %v", got, err)
	}
}

func TestPublicationIncludesSettledPartialAnswersWithoutErrors(t *testing.T) {
	for _, status := range []string{conversation.Stopped, conversation.Failed} {
		t.Run(status, func(t *testing.T) {
			q, a := createPublicationQueue(t)
			failure := ""
			if status == conversation.Failed {
				failure = "internal error"
			}
			finishPublication(t.Context(), t, a, "Visible reply", status, failure)
			job := sendPublication(t, q)
			if len(job.Sources) != 3 || job.Sources[2].Hash != sha256.Sum256([]byte("Visible reply")) {
				t.Fatalf("settled partial answer: %+v", job)
			}
		})
	}
}

func TestPublicationSkipsAnInterruptedAnswerWithoutText(t *testing.T) {
	q, a := createPublicationQueue(t)
	sendPublication(t, q)
	finishPublication(t.Context(), t, a, "", conversation.Interrupted, "")
	worked, err := q.publishNext(t.Context(), func(_ context.Context, job publication) error {
		t.Fatalf("published an empty reply: %+v", job)
		return nil
	})
	if !worked || err != nil {
		t.Fatalf("interrupted reply: worked=%v, error=%v", worked, err)
	}
	if worked, err := q.publishNext(t.Context(), nil); worked || err != nil {
		t.Fatalf("interrupted reply retried: worked=%v, error=%v", worked, err)
	}
}

func TestPublicationRetainsTheQuestionWhenAnAnswerArrivesDuringSend(t *testing.T) {
	q, a := createPublicationQueue(t)
	_, err := q.publishNext(t.Context(), func(ctx context.Context, _ publication) error {
		finishPublication(ctx, t, a, "Visible reply", conversation.Completed, "")
		return nil
	})
	if !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("delayed acknowledgment: %v", err)
	}
	job := sendPublication(t, q)
	if len(job.Sources) != 1 || job.Sources[0].ID != publicationAnswer {
		t.Fatalf("expected only the new answer: %+v", job)
	}
}

func TestPublicationRetainsRunOrderForRepeatedQuestions(t *testing.T) {
	q, a := createPublicationQueue(t)
	finishPublication(t.Context(), t, a, "Visible reply", conversation.Completed, "")
	first := sendPublication(t, q)
	next := Start{ChatID: publicationChat, ParentID: publicationAnswer, Text: "Wolves\nDraft outline", Agent: "agent",
		Reference: conversation.Reference{RunID: "00000000-0000-4000-8000-000000000005",
			QuestionID: "00000000-0000-4000-8000-000000000006", AnswerID: "00000000-0000-4000-8000-000000000007"}}
	if _, err := a.BeginTurn(t.Context(), next); err != nil {
		t.Fatal(err)
	}
	second := sendPublication(t, q)
	if second.Revision <= first.Revision || len(second.Sources) != 1 {
		t.Fatalf("next turn: %+v", second)
	}
	question := second.Sources[0]
	if question.Hash != first.Sources[1].Hash || question.ID != next.Reference.QuestionID ||
		question.RunID != next.Reference.RunID || question.Ordinal != 2 {
		t.Fatalf("repeated question: %+v", question)
	}
}

func TestPublicationRetriesAndRebuildsFromTheCatalog(t *testing.T) {
	q, a := createPublicationQueue(t)
	failure := errors.New("index unavailable")
	var attempted publication
	_, err := q.publishNext(t.Context(), func(_ context.Context, job publication) error {
		attempted = job
		return failure
	})
	if !errors.Is(err, failure) || !reflect.DeepEqual(sendPublication(t, q), attempted) {
		t.Fatalf("retry: %v", err)
	}
	if ok, err := q.publishNext(t.Context(), nil); ok || err != nil {
		t.Fatalf("repeated publication: %v, %v", ok, err)
	}
	restarted := newPublicationQueue(New(a.vaultID, a.records, a.clock))
	restarted.setGeneration(1)
	if job := sendPublication(t, restarted); !reflect.DeepEqual(job, attempted) {
		t.Fatalf("restarted publication: %+v", job)
	}
	q.setGeneration(2)
	if reset := sendPublication(t, q); reset.Generation != 2 || len(reset.Sources) != 2 {
		t.Fatalf("rebuilt publication: %+v", reset)
	}
}

func TestPublicationRejectsAnAcknowledgmentAfterDeletion(t *testing.T) {
	q, a := createPublicationQueue(t)
	_, err := q.publishNext(t.Context(), func(ctx context.Context, job publication) error {
		return a.Delete(ctx, job.ChatID)
	})
	if !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("delayed confirmation: %v", err)
	}
	restarted := newPublicationQueue(New(a.vaultID, a.records, a.clock))
	restarted.setGeneration(1)
	job := sendPublication(t, restarted)
	if !job.IsDeleted || job.Revision != 2 || len(job.Sources) != 0 {
		t.Fatalf("deletion: %+v", job)
	}
}

func TestPublicationResendsAFullSnapshotAfterARevisionConflict(t *testing.T) {
	q, a := createPublicationQueue(t)
	sendPublication(t, q)
	if err := a.Rename(t.Context(), publicationChat, "Atlas"); err != nil {
		t.Fatal(err)
	}
	_, err := q.publishNext(t.Context(), func(_ context.Context, _ publication) error {
		return conversation.ErrConflict
	})
	if !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("conflicting publication: %v", err)
	}
	snapshot := sendPublication(t, q)
	if len(snapshot.Sources) != 2 || snapshot.Sources[0].Name != "Atlas" {
		t.Fatalf("snapshot: %+v", snapshot)
	}
}

func TestPublicationDisableCancelsAnOutstandingCall(t *testing.T) {
	q, _ := createPublicationQueue(t)
	ctx, stop := q.start(t.Context())
	defer stop()
	_, err := q.publishNext(ctx, func(_ context.Context, _ publication) error {
		q.setGeneration(0)
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled publication: %v", err)
	}
	if ok, err := q.publishNext(t.Context(), nil); ok || err != nil {
		t.Fatalf("disabled queue: %v, %v", ok, err)
	}
	q.setGeneration(2)
	if job := sendPublication(t, q); len(job.Sources) != 2 || job.Generation != 2 {
		t.Fatalf("enabled queue: %+v", job)
	}
}

func TestPublicationReadsLongRepliesByStableSource(t *testing.T) {
	q, a := createPublicationQueue(t)
	text := strings.Repeat("волки 🐺", 7000)
	finishPublication(t.Context(), t, a, text, conversation.Completed, "")
	job := sendPublication(t, q)
	if len(job.Sources) != 3 || job.Sources[2].ID != publicationAnswer {
		t.Fatalf("reply publication: %+v", job)
	}
	got, err := q.readSource(t.Context(), getPublicationLocator(job, job.Sources[2]))
	if err != nil || got.Text != text || got.Author != "agent" || got.RunID != publicationRun || got.Ordinal != 1 {
		t.Fatalf("reply metadata or text mismatch: %v", err)
	}
}

func TestPublicationReaderRejectsChangedAndDisabledSources(t *testing.T) {
	q, a := createPublicationQueue(t)
	job := sendPublication(t, q)
	title := job.Sources[0]
	locator := getPublicationLocator(job, title)
	locator.Hash[0]++
	if _, err := q.readSource(t.Context(), locator); !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("wrong hash: %v", err)
	}
	locator.Hash = title.Hash
	if err := a.Rename(t.Context(), publicationChat, "Atlas"); err != nil {
		t.Fatal(err)
	}
	if _, err := q.readSource(t.Context(), locator); !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("obsolete title: %v", err)
	}
	question := getPublicationLocator(job, job.Sources[1])
	q.setGeneration(0)
	if _, err := q.readSource(t.Context(), question); !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("disabled reader: %v", err)
	}
	q.setGeneration(2)
	if _, err := q.readSource(t.Context(), question); !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("obsolete generation: %v", err)
	}
}

func TestPublicationWorkerWakesForChangesDuringAFailedSend(t *testing.T) {
	q, a := createPublicationQueue(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var jobs []publication
	q.index = &testIndex{generation: 1, publish: func(ctx context.Context, update ports.Publication) error {
		job := publication(update)
		jobs = append(jobs, job)
		if len(jobs) == 1 {
			if err := a.Rename(ctx, job.ChatID, "Atlas"); err != nil {
				t.Fatal(err)
			}
			return errors.New("index unavailable")
		}
		cancel()
		return nil
	}}
	q.isEnabled = true
	worker := publicationWorker{queue: q}
	worker.run(ctx, a)
	if len(jobs) != 2 || jobs[1].Revision <= jobs[0].Revision ||
		jobs[1].Sources[0].Name != "Atlas" {
		t.Fatalf("worker: %+v", jobs)
	}
}

func TestPublicationAcknowledgesOneTurnAtATime(t *testing.T) {
	q, a := createPublicationQueue(t)
	finishPublication(t.Context(), t, a, "Visible reply", conversation.Completed, "")
	next := Start{ChatID: publicationChat, ParentID: publicationAnswer, Text: "Ravens", Agent: "agent",
		Reference: conversation.Reference{RunID: "00000000-0000-4000-8000-000000000005",
			QuestionID: "00000000-0000-4000-8000-000000000006", AnswerID: "00000000-0000-4000-8000-000000000007"}}
	if _, err := a.BeginTurn(t.Context(), next); err != nil {
		t.Fatal(err)
	}
	first := sendPublication(t, q)
	if len(first.Sources) != 3 || first.Sources[2].ID != publicationAnswer {
		t.Fatalf("first turn: %+v", first)
	}
	_, err := q.publishNext(t.Context(), func(context.Context, publication) error { return context.DeadlineExceeded })
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("second turn: %v", err)
	}
	second := sendPublication(t, q)
	if len(second.Sources) != 1 || second.Sources[0].ID != next.Reference.QuestionID {
		t.Fatalf("retry after a timeout: %+v", second)
	}
	if worked, err := q.publishNext(t.Context(), nil); worked || err != nil {
		t.Fatalf("published chat retried: worked=%v, error=%v", worked, err)
	}
}

func dropFinishedTurn(t *testing.T, folder *testsupport.Folder, a *Archive) {
	t.Helper()
	if err := folder.Delete(t.Context(), "chat-"+publicationChat+"-"+publicationRun+".json"); err != nil {
		t.Fatal(err)
	}
	requestMerge(a)
}

func continuePublicationChat(t *testing.T, a *Archive) Start {
	t.Helper()
	next := Start{ChatID: publicationChat, ParentID: publicationAnswer, Text: "Ravens", Agent: "agent", Model: "",
		Reference: conversation.Reference{RunID: "00000000-0000-4000-8000-000000000005",
			QuestionID: "00000000-0000-4000-8000-000000000006", AnswerID: "00000000-0000-4000-8000-000000000007"}}
	if _, err := a.BeginTurn(t.Context(), next); err != nil {
		t.Fatal(err)
	}
	return next
}

func TestPublicationWithdrawsTheTurnsAnotherDeviceDeleted(t *testing.T) {
	folder := testsupport.NewFolder()
	q, a := createPublicationQueueIn(t, folder)
	finishPublication(t.Context(), t, a, "Visible reply", conversation.Completed, "")
	next := continuePublicationChat(t, a)
	sendPublication(t, q)
	published := sendPublication(t, q)
	dropFinishedTurn(t, folder, a)

	withdrawn := sendPublication(t, q)
	if !withdrawn.IsDeleted || withdrawn.Revision < published.Revision {
		t.Fatalf("withdrawal: %+v", withdrawn)
	}
	returned := sendPublication(t, q)
	if returned.IsDeleted || returned.Revision <= withdrawn.Revision || len(returned.Sources) != 2 ||
		returned.Sources[1].ID != next.Reference.QuestionID {
		t.Fatalf("publication after the withdrawal: %+v", returned)
	}
	if worked, err := q.publishNext(t.Context(), nil); worked || err != nil {
		t.Fatalf("published chat retried: worked=%v, error=%v", worked, err)
	}

	restarted := newPublicationQueue(New(a.vaultID, a.records, a.clock))
	restarted.setGeneration(1)
	_, err := restarted.publishNext(t.Context(), func(_ context.Context, job publication) error {
		if !job.IsDeleted {
			t.Fatalf("first publication after a restart: %+v", job)
		}
		return conversation.ErrConflict
	})
	if !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("refused withdrawal: %v", err)
	}
	if job := sendPublication(t, restarted); job.IsDeleted || len(job.Sources) != 2 {
		t.Fatalf("publication after a refused withdrawal: %+v", job)
	}
}

func TestPublicationRemovesAChatThatReturnedAndWasDeletedAgain(t *testing.T) {
	folder := testsupport.NewFolder()
	q, a := createPublicationQueueIn(t, folder)
	finishPublication(t.Context(), t, a, "Visible reply", conversation.Completed, "")
	continuePublicationChat(t, a)
	dropFinishedTurn(t, folder, a)
	sendPublication(t, q)
	sendPublication(t, q)
	if err := a.Delete(t.Context(), publicationChat); err != nil {
		t.Fatal(err)
	}
	if job := sendPublication(t, q); !job.IsDeleted {
		t.Fatalf("deletion: %+v", job)
	}
	if worked, err := q.publishNext(t.Context(), nil); worked || err != nil {
		t.Fatalf("deletion retried: worked=%v, error=%v", worked, err)
	}
}
